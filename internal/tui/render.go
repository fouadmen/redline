package tui

import (
	"slices"
	"strconv"
	"strings"

	"redline/internal/mdparse"
)

const (
	minProse          = 72
	maxProse          = 92
	minRoom           = 16
	inlineCodePadding = '\x1f'
	imageMark         = "▣ "
)

func proseWidth(pane int) int { return min(minProse+max(pane-80, 0)/4, maxProse) }

type renderer struct {
	book  *mdparse.Book
	t     *theme
	room  int
	wide  int
	query string
	links *linkTable
	folds folds
	opens bool

	listingAt func(line int) bool
}

type innerRoom struct {
	indent, prose, wide int
}

type blockLook uint8

const (
	lookOther blockLook = iota
	lookText
	lookCode
	lookDrawing
	lookFormula
)

func (r *renderer) lookOf(b *mdparse.Block) blockLook {
	if isFormula(b) && !r.showsAsText(b) {
		return lookFormula
	}
	switch b.Kind {
	case mdparse.KParagraph, mdparse.KListItem:
		return lookText
	case mdparse.KFrontMatter, mdparse.KMath, mdparse.KHTML:
		return lookCode
	case mdparse.KExpr:
		if b.Label == "" {
			return lookCode
		}
	case mdparse.KCode:
		if isDrawing(b) && !r.showsAsText(b) {
			return lookDrawing
		}
		return lookCode
	}
	return lookOther
}

func (r *renderer) roomInside(b *mdparse.Block) innerRoom {
	indent := r.prefix(b, false).w
	return innerRoom{indent, max(r.room-indent, minRoom), max(r.wide-indent, minRoom)}
}

func (r *renderer) draw(u *unit) []line {
	switch {
	case u.prepared != nil:
		return u.prepared.lines
	case u.table != nil:
		return r.drawRow(u)
	case u.block == nil:
		return r.drawSourceLine(u.start)
	}
	b := u.block
	if b.Kind == mdparse.KModule && u.row == moduleBody {
		beside := r.prefix(b, false)
		return behind(beside, beside, r.drawCode(b, r.roomInside(b)))
	}
	return r.drawBlock(b, u.capital)
}

func (r *renderer) drawBlock(b *mdparse.Block, capital bool) []line {
	room := r.roomInside(b)
	lines := r.drawInside(b, room, capital)
	if b.Center {
		lines = centered(lines, room.prose)
	}
	return behind(r.prefix(b, true), r.prefix(b, false), lines)
}

func behind(first, rest line, lines []line) []line {
	if first.w == 0 {
		return lines
	}
	for i, l := range lines {
		start := rest
		if i == 0 {
			start = first
		}
		whole := line{spans: slices.Clone(start.spans), w: start.w}
		whole.append(l)
		lines[i] = whole
	}
	return lines
}

func centered(lines []line, room int) []line {
	for i, l := range lines {
		whole := text(strings.Repeat(" ", max((room-l.w)/2, 0)), style{})
		whole.append(l)
		lines[i] = whole
	}
	return lines
}

func (r *renderer) drawInside(b *mdparse.Block, room innerRoom, capital bool) []line {
	switch r.lookOf(b) {
	case lookDrawing:
		lines, _ := r.drawDrawing(b, room.wide)
		return lines
	case lookFormula:
		return r.drawFormula(b, room)
	case lookCode:
		return r.drawCode(b, room)
	case lookText:
		if spans := r.textSpans(b); !capital {
			return r.wrap(spans, room.prose)
		} else {
			return r.drawWithInitial(spans, room.prose)
		}
	}
	switch b.Kind {
	case mdparse.KHeading:
		return r.drawHeading(b, room.prose)
	case mdparse.KRule:
		return []line{r.drawRule(room.prose)}
	case mdparse.KContents:
		return r.drawContents(room.prose)
	}
	return r.wrap(r.flowingSpans(b), room.prose)
}

func (r *renderer) flowingSpans(b *mdparse.Block) []span {
	t := r.t
	switch b.Kind {
	case mdparse.KHeading:
		return r.headingSpans(b)
	case mdparse.KRefDef:
		return []span{{"[" + b.Label + "]: " + b.URL, style{fg: t.note}}}
	case mdparse.KOpen:
		return r.titleSpans(b)
	case mdparse.KTerm:
		return r.inline(b.Text, style{fg: t.bright, attr: bold})
	case mdparse.KModule:
		return []span{{r.moduleSummary(b), style{fg: t.note}}}
	case mdparse.KExpr:
		return r.componentSpans(b)
	}
	return r.textSpans(b)
}

func hasRuleBelow(b *mdparse.Block) bool { return b.Kind == mdparse.KHeading && b.Level <= 2 }

func (r *renderer) headingSpans(b *mdparse.Block) []span {
	t := r.t
	st := style{fg: t.muted, attr: bold}
	switch b.Level {
	case 1, 2:
		st.fg = t.gold
	case 3:
		st.fg = t.gold.mix(t.leaf, 0.8)
	case 4:
		st.fg = t.bright
	}
	return r.inline(b.Text, st)
}

func (r *renderer) wrap(spans []span, room int) []line {
	return r.wrapper().wrap(spans, fixed(room))
}

func (r *renderer) base() style { return style{fg: r.t.text} }

func (r *renderer) wrapper() *wrapper {
	t := r.t
	return &wrapper{query: r.query, mark: func(s style) style {
		if t.plain {
			return s.with(reverse)
		}
		return s.in(t.ground).on(t.leaf.mix(t.gold, 0.4))
	}}
}

func (r *renderer) textSpans(b *mdparse.Block) []span {
	st := r.base()
	if b.Task == mdparse.TaskDone {
		st.fg = r.t.muted
	}
	return r.inline(b.Text, st)
}

func (r *renderer) inline(s string, base style) []span {
	parsed := mdparse.ParseInline(s, r.book.Refs)
	hasText := hasVisibleSpan(parsed)
	out := make([]span, 0, len(parsed))
	for _, sp := range parsed {
		if isDecoration(sp) && hasText {
			continue
		}
		out = append(out, r.inlineSpan(sp, base))
	}
	return out
}

func hasVisibleSpan(spans []mdparse.Span) bool {
	return slices.ContainsFunc(spans, func(sp mdparse.Span) bool { return strings.TrimSpace(sp.Text) != "" })
}

func isDecoration(sp mdparse.Span) bool { return sp.Style&mdparse.SImage != 0 && sp.Text == "" }

func (r *renderer) inlineSpan(sp mdparse.Span, base style) span {
	t := r.t
	is := func(s mdparse.Style) bool { return sp.Style&s != 0 }
	if is(mdparse.SBreak) {
		return span{"\n", base}
	}
	st, text := base, clean(sp.Text)
	if is(mdparse.SBold) {
		if st = st.with(bold); st.fg == t.text {
			st.fg = t.bright
		}
	}
	if is(mdparse.SItalic) {
		st = st.with(italic)
	}
	if is(mdparse.SUnder) {
		st = st.with(under)
	}
	if is(mdparse.SStrike) {
		st = st.with(strike).in(t.muted)
	}
	if is(mdparse.SSmall) {
		st.fg = t.muted
	}
	if is(mdparse.SMark) {
		st = r.marked(st)
	}
	if is(mdparse.SLink) {
		st = st.in(t.link).with(under)
		st.line = t.link.mix(t.ground, 0.6)
	}
	if sp.URL != "" {
		st.link = r.links.id(sp.URL)
	}
	switch {
	case is(mdparse.SImage):
		return span{imageMark + imageName(text), st.in(t.violet)}
	case is(mdparse.SMath):
		return r.mathSpan(text, st)
	case is(mdparse.SFootnote):
		return span{r.noteMark(sp), st.in(t.link)}
	case is(mdparse.SKey):
		return r.keycap(text, st)
	case is(mdparse.SCode):
		if st.fg = t.code; is(mdparse.SLink) {
			st.fg = t.link
		}
		return r.chip(text, st)
	case is(mdparse.SHTML), is(mdparse.SExpr):
		return span{text, st.in(t.muted)}
	case is(mdparse.SSup):
		return span{raised(text), st}
	case is(mdparse.SSub):
		return span{lowered(text), st}
	}
	return span{text, st}
}

func imageName(alt string) string {
	if alt == "" {
		return "image"
	}
	return alt
}

func (r *renderer) marked(st style) style {
	if r.t.plain {
		return st.with(reverse)
	}
	return st.in(r.t.bright).on(r.t.ground.mix(r.t.gold, 0.3))
}

func (r *renderer) chip(text string, st style) span {
	if r.t.plain {
		return span{text, st}
	}
	st.bg, st.attr = r.t.chip, st.attr&^under
	return span{string(inlineCodePadding) + text + string(inlineCodePadding), st}
}

func (r *renderer) keycap(text string, st style) span {
	if r.t.plain {
		return span{"[" + text + "]", st.with(bold)}
	}
	return r.chip(text, st.in(r.t.bright).with(bold))
}

func (r *renderer) noteMark(sp mdparse.Span) string {
	label := strings.TrimPrefix(sp.URL, mdparse.NoteURL)
	return r.noteNumber(label)
}

func (r *renderer) noteNumber(label string) string {
	if n := r.book.Refs.Notes[label].Num; n > 0 {
		return raised(strconv.Itoa(n))
	}
	return "*"
}

func (r *renderer) drawRule(room int) line {
	t := r.t
	side := max(min(room/2-3, 12), 1)
	half := strings.Repeat("─", side)
	l := text(strings.Repeat(" ", max((room-side*2-5)/2, 0)), style{})
	l.append(blend(half, t.ground, t.gold, style{}))
	l.add("  ◆  ", style{fg: t.gold})
	l.append(blend(half, t.gold, t.ground, style{}))
	return l
}

func (r *renderer) drawWithInitial(spans []span, room int) []line {
	const indent = initialWidth + 2
	whole := spans[0].text
	spans[0].text = whole[1:]
	lines := r.wrapper().wrap(spans, func(row int) int {
		if row < initialHeight {
			return room - indent
		}
		return room
	})
	if len(lines) < initialHeight {
		spans[0].text = whole
		return r.wrap(spans, room)
	}
	for i, l := range initial(whole[0], r.t.leaf, r.t.gold) {
		l.add("  ", style{})
		l.append(lines[i])
		lines[i] = l
	}
	return lines
}

func (r *renderer) drawHeading(b *mdparse.Block, room int) []line {
	t := r.t
	spans := r.headingSpans(b)
	lines := r.wrap(spans, room)
	if !hasRuleBelow(b) {
		return lines
	}
	plain := mdparse.PlainText(b.Text, r.book.Refs)
	hasQuery := r.query != "" && strings.Contains(strings.ToLower(plain), r.query)
	hasLinkOrImage := slices.ContainsFunc(spans, func(s span) bool { return s.st.attr&under != 0 || strings.HasPrefix(s.text, imageMark) })
	if !hasQuery && !hasLinkOrImage {
		end := t.leaf
		if b.Level == 2 {
			end = t.gold.mix(t.leaf, 0.35)
		}
		for i, l := range lines {
			lines[i] = blend(l.String(), t.gold, end, style{attr: bold})
		}
	}
	rule, from := "━", t.gold.mix(t.ground, 0.2)
	if b.Level == 2 {
		rule, from = "─", t.gold.mix(t.ground, 0.55)
	}
	return append(lines, blend(strings.Repeat(rule, room), from, t.ground, style{}))
}

func (r *renderer) componentSpans(b *mdparse.Block) []span {
	source := strings.Join(strings.Fields(strings.Join(b.Code, " ")), " ")
	properties := strings.TrimSuffix(strings.TrimPrefix(source, "<"+b.Label), "/>")
	return []span{
		{"‹" + clean(b.Label) + "›", style{fg: r.t.violet, attr: bold}},
		{" " + strings.TrimSpace(clean(properties)), style{fg: r.t.note}},
	}
}

func (r *renderer) firstHeading() int {
	if sections := r.book.Sections; len(sections) > 0 && sections[0].IsIntro {
		return 1
	}
	return 0
}

func (r *renderer) headingCount() int { return len(r.book.Sections) - r.firstHeading() }

func (r *renderer) contentsLine(row, room int) line {
	i := r.firstHeading() + row
	if i >= len(r.book.Sections) {
		return line{}
	}
	l := text(strings.Repeat("  ", max(int(r.book.Sections[i].Level)-1, 0)), style{})
	l.add(cut(clean(r.book.Title(i)), max(room-l.w, 1)), style{fg: r.t.link, link: r.links.id("#" + r.book.SlugOf(i))})
	return l
}

func (r *renderer) drawContents(room int) []line {
	lines := make([]line, max(r.headingCount(), 1))
	for row := range lines {
		lines[row] = r.contentsLine(row, room)
	}
	return lines
}

func (r *renderer) moduleSummary(b *mdparse.Block) string {
	imports, exports := 0, 0
	for _, l := range b.Code {
		if strings.HasPrefix(l, "import ") {
			imports++
		} else if strings.HasPrefix(l, "export ") {
			exports++
		}
	}
	var parts []string
	if imports > 0 {
		parts = append(parts, count(imports, "import"))
	}
	if exports > 0 {
		parts = append(parts, count(exports, "export"))
	}
	return strings.Join(parts, ", ")
}

const (
	raisedDigits  = "⁰¹²³⁴⁵⁶⁷⁸⁹"
	loweredDigits = "₀₁₂₃₄₅₆₇₈₉"
)

var (
	raisedOthers  = map[rune]rune{'+': '⁺', '-': '⁻', '=': '⁼', '(': '⁽', ')': '⁾', 'n': 'ⁿ', 'i': 'ⁱ', 't': 'ᵗ', 'h': 'ʰ', 's': 'ˢ', 'd': 'ᵈ', 'r': 'ʳ', 'x': 'ˣ', 'y': 'ʸ', 'e': 'ᵉ', 'a': 'ᵃ', 'o': 'ᵒ', 'm': 'ᵐ', 'k': 'ᵏ', 'c': 'ᶜ', 'T': 'ᵀ', 'M': 'ᴹ'}
	loweredOthers = map[rune]rune{'+': '₊', '-': '₋', '=': '₌', '(': '₍', ')': '₎', 'n': 'ₙ', 'i': 'ᵢ', 'x': 'ₓ', 'a': 'ₐ', 'e': 'ₑ', 'o': 'ₒ', 'm': 'ₘ', 'k': 'ₖ', 't': 'ₜ', 's': 'ₛ', 'j': 'ⱼ', 'r': 'ᵣ', 'p': 'ₚ', 'l': 'ₗ', 'h': 'ₕ', 'u': 'ᵤ', 'v': 'ᵥ'}
)

func raised(s string) string  { return shifted(s, raisedDigits, raisedOthers, "^") }
func lowered(s string) string { return shifted(s, loweredDigits, loweredOthers, "_") }

func shifted(s, digits string, others map[rune]rune, mark string) string {
	digitRunes := []rune(digits)
	out := make([]rune, 0, len(s))
	for _, c := range s {
		switch moved, ok := others[c]; {
		case c >= '0' && c <= '9':
			out = append(out, digitRunes[c-'0'])
		case ok:
			out = append(out, moved)
		default:
			if len(s) == 1 {
				return mark + s
			}
			return mark + "(" + s + ")"
		}
	}
	return string(out)
}
