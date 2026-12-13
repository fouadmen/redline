// Package tui is the interactive reviewer.
package tui

import (
	"fmt"
	"hash/maphash"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"redline/internal/diagram"
	"redline/internal/mdparse"
	"redline/internal/review"
)

const (
	minProse = 72
	maxProse = 92
	minRoom  = 16
	pad      = "\x1f" // a space that belongs to the word next to it
)

// proseWidth adds one column of text for every four extra pane columns.
func proseWidth(pane int) int { return min(minProse+max(pane-80, 0)/4, maxProse) }

// unit is the smallest thing that can be selected: a block, a table row, or a
// line of source.
type unit struct {
	start, end int
	block      int // index into doc.Blocks, or -1
	lines      []line
	w          int    // columns it takes
	plain      string // lowercase text, for search
	links      []mdparse.Link
	gap        int    // blank rows above
	diagram    string // the source of a drawing, to open it on its own
	art        bool   // the drawing is ASCII
	centered   bool
}

type renderer struct {
	doc   *mdparse.Doc
	t     *theme
	room  int // columns for prose
	wide  int // columns for tables, code and drawings
	query string
	links *linkTable
	cache *cache
}

// linkTable numbers links, so a style can hold one.
type linkTable struct {
	mu   sync.Mutex
	at   map[string]uint16
	urls []string
}

func (l *linkTable) id(url string) uint16 {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if i, ok := l.at[url]; ok {
		return i
	}
	if l.at == nil {
		l.at, l.urls = map[string]uint16{}, []string{""}
	}
	if len(l.urls) > 60000 {
		return 0
	}
	l.at[url] = uint16(len(l.urls))
	l.urls = append(l.urls, url)
	return l.at[url]
}

func (l *linkTable) url(i uint16) string {
	if l == nil {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if int(i) < len(l.urls) {
		return l.urls[i]
	}
	return ""
}

// cache keeps rendered blocks, by what they say and how they are shown. After
// an edit only the changed blocks are rendered again.
type cache struct {
	seed maphash.Seed
	m    map[uint64][]unit
}

func newCache() *cache { return &cache{seed: maphash.MakeSeed(), m: map[uint64][]unit{}} }

func (r *renderer) key(b mdparse.Block, plain bool, refs uint64) uint64 {
	var h maphash.Hash
	h.SetSeed(r.cache.seed)
	fmt.Fprint(&h, r.t.name, r.room, r.wide, b.Kind, plain, "|")
	for _, c := range b.Path {
		fmt.Fprint(&h, c.Quote, c.Marker, c.Task, c.First)
	}
	for _, l := range r.doc.Source(b) {
		h.WriteString(l)
		h.WriteByte('\n')
	}
	if r.query != "" {
		h.WriteString("?" + r.query)
	}
	if strings.Contains(b.Text, "]") || b.Kind == mdparse.KTable { // may name a reference
		fmt.Fprint(&h, refs)
	}
	return h.Sum64()
}

// units renders the document for reading.
func (r *renderer) units() []unit {
	if r.cache == nil {
		r.cache = newCache()
	}
	bs := r.doc.Blocks
	out := make([][]unit, len(bs))
	capital := r.capital()
	keys := make([]uint64, len(bs))
	var todo []int
	// Reference definitions apply to the entire document. Hash them once per
	// layout, even when hundreds of paragraphs link to the same definition.
	var refs maphash.Hash
	refs.SetSeed(r.cache.seed)
	for _, b := range bs {
		if b.Kind == mdparse.KRefDef {
			refs.WriteString(b.Label)
			refs.WriteByte(0)
			refs.WriteString(b.URL)
			refs.WriteByte(0)
		}
	}
	refKey := refs.Sum64()
	for i, b := range bs {
		keys[i] = r.key(b, i == capital, refKey)
		if us, ok := r.cache.m[keys[i]]; ok {
			out[i] = us
		} else {
			todo = append(todo, i)
		}
	}
	work := func(i int) { out[i] = r.block(bs[i], i == capital) }
	if len(todo) < 12 {
		for _, i := range todo {
			work(i)
		}
	} else { // spread over the processors
		var next atomic.Int64
		var wg sync.WaitGroup
		for range min(runtime.GOMAXPROCS(0), 12) {
			wg.Go(func() {
				for {
					k := int(next.Add(1)) - 1
					if k >= len(todo) {
						return
					}
					work(todo[k])
				}
			})
		}
		wg.Wait()
	}
	fresh := make(map[uint64][]unit, len(bs))
	total := 0
	for i, us := range out {
		fresh[keys[i]] = us
		total += len(us)
	}
	r.cache.m = fresh

	all := make([]unit, 0, total)
	for i, us := range out {
		at := len(all)
		for _, u := range us { // stored relative to the block
			u.start, u.end, u.block = u.start+bs[i].Start, u.end+bs[i].Start, i
			all = append(all, u)
		}
		if i > 0 {
			b, prev := bs[i], bs[i-1]
			g := &all[at].gap
			// Keep tight lists tight. Everything else gets air.
			if b.Start > prev.End+1 || len(b.Path) == 0 || len(prev.Path) == 0 || b.Kind != mdparse.KListItem {
				*g = 1
			}
			if b.Kind == mdparse.KHeading && b.Level <= 2 {
				*g = 2
			}
		}
	}
	return all
}

// capital returns the paragraph that starts with a large letter: the first one
// of some length.
func (r *renderer) capital() int {
	if r.t.plain || r.room < 50 {
		return -1
	}
	for i, b := range r.doc.Blocks {
		if b.Kind != mdparse.KParagraph || len(b.Path) > 0 || len(b.Text) < r.room*5/2 {
			continue
		}
		if c := b.Text[0]; letter(c) {
			return i
		}
		return -1
	}
	return -1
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

func fixed(w int) func(int) int { return func(int) int { return w } }

// inline turns inline Markdown into pieces.
func (r *renderer) inline(s string, base style) []span {
	t := r.t
	var out []span
	for _, sp := range mdparse.ParseInline(s, r.doc.Refs) {
		st, text := base, clean(sp.Text)
		is := func(s mdparse.Style) bool { return sp.Style&s != 0 }
		if is(mdparse.SBold) {
			st = st.with(bold)
			if st.fg == t.text {
				st.fg = t.bright
			}
		}
		if is(mdparse.SItalic) {
			st = st.with(italic)
		}
		if is(mdparse.SStrike) {
			st = st.with(strike).in(t.muted)
		}
		if is(mdparse.SLink) {
			st = st.in(t.link).with(under)
			st.line = t.link.mix(t.ground, 0.6)
		}
		if sp.URL != "" {
			st.link = r.links.id(sp.URL)
		}
		switch {
		case is(mdparse.SBreak):
			out = append(out, span{"\n", base})
			continue
		case is(mdparse.SCode):
			if st.fg = t.code; is(mdparse.SLink) {
				st.fg = t.link
			}
			if !t.plain {
				st.bg, st.attr = t.chip, st.attr&^under
				text = pad + text + pad
			}
		case is(mdparse.SImage):
			st, text = st.in(t.violet), "▣ "+text
		case is(mdparse.SHTML), is(mdparse.SFootnote):
			st = st.in(t.muted)
		}
		out = append(out, span{text, st})
	}
	return out
}

// prefix draws the quote bars and list markers in front of a block's first
// line and of its other lines.
func (r *renderer) prefix(path []mdparse.Cont, bar color) (first, rest line) {
	t := r.t
	depth := 0
	for _, c := range path {
		if c.Quote {
			first.add("▍ ", style{fg: bar})
			rest.add("▍ ", style{fg: bar})
			continue
		}
		m, st := []string{"•", "◦", "▪"}[depth%3], style{fg: t.gold}
		depth++
		switch {
		case c.Task == 2:
			m, st.fg = "✓", t.green
		case c.Task == 1:
			m, st.fg = "○", t.amber
		case len(c.Marker) > 1:
			m = c.Marker
		}
		blank := strings.Repeat(" ", width(m)+1)
		if c.First {
			first.add(m, st)
			first.add(" ", style{})
		} else {
			first.add(blank, style{})
		}
		rest.add(blank, style{})
	}
	return first, rest
}

var reAlert = regexp.MustCompile(`^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*`)

func (r *renderer) alert(kind string) (string, color) {
	t := r.t
	switch kind {
	case "TIP":
		return "✦ Tip", t.green
	case "IMPORTANT":
		return "◆ Important", t.violet
	case "WARNING":
		return "▲ Warning", t.amber
	case "CAUTION":
		return "■ Caution", t.red
	}
	return "● Note", t.link
}

// block renders one block. Its units count lines from 0.
func (r *renderer) block(b mdparse.Block, capital bool) []unit {
	t := r.t
	bar := t.violet.mix(t.ground, 0.25)
	text := b.Text
	title := ""
	if m := reAlert.FindStringSubmatch(text); m != nil && slices.ContainsFunc(b.Path, func(c mdparse.Cont) bool { return c.Quote }) {
		title, bar = r.alert(m[1])
		text = text[len(m[0]):]
	}
	first, rest := r.prefix(b.Path, bar)
	room := max(r.room-rest.w, minRoom)
	wide := max(r.wide-rest.w, minRoom)
	w := r.wrapper()
	u := unit{end: b.End - b.Start}
	var lines []line
	switch b.Kind {
	case mdparse.KTable:
		return r.table(b, first, rest, wide)
	case mdparse.KHeading:
		lines = r.heading(b, text, room, w)
	case mdparse.KCode:
		if ls, src, art, ok := r.drawing(b, wide); ok {
			lines, u.diagram, u.art = ls, src, art
			u.centered = src != "" && boxed(ls, rest.w)
			for _, l := range b.Code {
				w.plain.WriteString(strings.ToLower(l) + "\n")
			}
			break
		}
		lines = r.code(b.Code, b.Lang, room, wide, w)
	case mdparse.KFrontMatter:
		lines = r.code(b.Code, "yaml", room, wide, w)
	case mdparse.KHTML:
		for _, l := range b.Code {
			lines = append(lines, w.wrap([]span{{l, style{fg: t.note}}}, fixed(room))...)
		}
	case mdparse.KRule:
		var l line
		side := min(room/2-3, 12)
		l.add(strings.Repeat(" ", max((room-side*2-5)/2, 0)), style{})
		l.append(blend(strings.Repeat("─", max(side, 1)), t.ground, t.gold, style{}))
		l.add("  ◆  ", style{fg: t.gold})
		l.append(blend(strings.Repeat("─", max(side, 1)), t.gold, t.ground, style{}))
		lines = []line{l}
	case mdparse.KRefDef:
		lines = w.wrap([]span{{"[" + b.Label + "]: " + b.URL, style{fg: t.note}}}, fixed(room))
	default:
		st := r.base()
		if b.Task == 2 {
			st.fg = t.muted
		}
		var ps []span
		if title != "" {
			ps = append(ps, span{title + "\n", style{fg: bar, attr: bold}})
		}
		ps = append(ps, r.inline(text, st)...)
		if capital && len(ps) > 0 && ps[0].text != "" && letter(ps[0].text[0]) {
			lines = r.initialed(ps, room, w)
		} else {
			lines = w.wrap(ps, fixed(room))
		}
	}
	for k, l := range lines {
		head := rest
		if k == 0 {
			head = first
		}
		if head.w > 0 {
			full := line{spans: slices.Clone(head.spans), w: head.w}
			full.append(l)
			lines[k] = full
		}
		u.w = max(u.w, lines[k].w)
	}
	u.lines, u.plain, u.links = lines, w.plain.String(), r.doc.BlockLinks(b)
	return []unit{u}
}

// initialed sets a paragraph around its first letter, three lines tall.
func (r *renderer) initialed(ps []span, room int, w *wrapper) []line {
	c := ps[0].text[0]
	whole := ps[0].text
	ps[0].text = whole[1:]
	const indent = initialWidth + 2
	lines := w.wrap(ps, func(i int) int {
		if i < 3 {
			return room - indent
		}
		return room
	})
	if len(lines) < 3 { // too short to hold it
		ps[0].text = whole
		return w.wrap(ps, fixed(room))
	}
	w.plain.WriteString(strings.ToLower(whole))
	big := initial(c, r.t.leaf, r.t.gold)
	for i := range 3 {
		l := big[i]
		l.add("  ", style{})
		l.append(lines[i])
		lines[i] = l
	}
	return lines
}

func (r *renderer) heading(b mdparse.Block, text string, room int, w *wrapper) []line {
	t := r.t
	switch b.Level {
	case 1, 2:
		// Gold leaf: the color runs along the letters. Inline styles would
		// fight with it, so headings keep only the words, unless one is a link.
		plain := mdparse.PlainText(text, r.doc.Refs)
		ps, linked := []span{{plain, style{fg: t.gold, attr: bold}}}, len(r.doc.BlockLinks(b)) > 0
		if linked {
			ps = r.inline(text, ps[0].st)
		}
		lines := w.wrap(ps, fixed(room))
		if !linked && r.query == "" || !linked && !strings.Contains(strings.ToLower(plain), r.query) {
			for i, l := range lines {
				from, to := t.gold, t.leaf
				if b.Level == 2 {
					to = t.gold.mix(t.leaf, 0.35)
				}
				lines[i] = blend(l.String(), from, to, style{attr: bold})
			}
		}
		rule, n := "━", room
		from := t.gold.mix(t.ground, 0.2)
		if b.Level == 2 {
			rule, from = "─", t.gold.mix(t.ground, 0.55)
		}
		return append(lines, blend(strings.Repeat(rule, n), from, t.ground, style{}))
	case 3:
		return w.wrap(r.inline(text, style{fg: t.gold.mix(t.leaf, 0.8), attr: bold}), fixed(room))
	case 4:
		return w.wrap(r.inline(text, style{fg: t.bright, attr: bold}), fixed(room))
	}
	return w.wrap(r.inline(text, style{fg: t.muted, attr: bold}), fixed(room))
}

// card puts lines on a panel with soft edges. Half rows above and below keep
// the text off the rim.
func (r *renderer) card(body []line, w int, label string) []line {
	t := r.t
	if t.plain {
		out := make([]line, 0, len(body)+1)
		if label != "" {
			out = append(out, text("╭ "+label, style{fg: t.muted}))
		}
		for _, l := range body {
			var full line
			full.add("│ ", style{fg: t.muted})
			full.append(l)
			out = append(out, full)
		}
		return out
	}
	edge := style{fg: t.panel}
	on := style{bg: t.panel}
	var top line
	if label = cut(label, max(w-6, 1)); label != "" && w > 10 {
		top.add(strings.Repeat("▄", w-width(label)-3), edge)
		top.add(" "+label+" ", style{fg: t.muted})
		top.add("▄", edge)
	} else {
		top.add(strings.Repeat("▄", w), edge)
	}
	out := []line{top}
	for _, l := range body {
		full := line{spans: make([]span, 0, len(l.spans)+2)}
		full.add("  ", on)
		for _, s := range l.spans {
			if s.st.bg == 0 {
				s.st.bg = t.panel
			}
			full.add(s.text, s.st)
		}
		full.add(strings.Repeat(" ", max(w-full.w, 0)), on)
		out = append(out, full)
	}
	return append(out, text(strings.Repeat("▀", w), edge))
}

func (r *renderer) code(code []string, lang string, room, wide int, w *wrapper) []line {
	long := 0
	for _, l := range code {
		long = max(long, width(clean(l)))
	}
	total := min(max(room, long+4), max(wide, room))
	var body []line
	for _, ps := range highlight(code, lang, r.t) {
		for i, l := range w.wrap(ps, func(i int) int {
			if i > 0 {
				return total - 6
			}
			return total - 4
		}) {
			if i > 0 {
				full := text("↳ ", style{fg: r.t.faint})
				full.append(l)
				l = full
			}
			body = append(body, l)
		}
	}
	if len(code) == 0 {
		body = []line{{}}
	}
	return r.card(body, total, clean(lang))
}

var drawn = []string{"", "text", "txt", "ascii", "plain", "plaintext", "diagram", "art"}

// drawing shows a code block as a picture, if it is one.
func (r *renderer) drawing(b mdparse.Block, wide int) ([]line, string, bool, bool) {
	src := strings.Join(b.Code, "\n")
	lang := strings.ToLower(b.Lang)
	if r.query != "" && strings.Contains(strings.ToLower(src), r.query) {
		return nil, "", false, false // show the text, with the matches marked
	}
	if lang == "mermaid" {
		c, err := diagram.Mermaid(src, wide)
		if err != nil {
			lines := r.code(b.Code, "mermaid", r.room, wide, r.wrapper())
			return append(lines, r.wrapper().wrap([]span{{"This diagram is shown as text: " + clean(err.Error()), style{fg: r.t.note, attr: italic}}}, fixed(wide))...), "", false, true
		}
		return r.canvas(c, wide), src, false, true
	}
	if slices.Contains(drawn, lang) {
		code := make([]string, len(b.Code))
		for i, l := range b.Code {
			code[i] = clean(l)
		}
		if c, ok := diagram.ASCII(code); ok {
			return r.canvas(c, wide), src, true, true
		}
	}
	return nil, "", false, false
}

// boxed tells a drawing from a listing, which stays on the left.
func boxed(ls []line, indent int) bool {
	return indent == 0 && slices.ContainsFunc(ls, func(l line) bool {
		return slices.ContainsFunc(l.spans, func(s span) bool { return s.st.bg != 0 || strings.ContainsAny(s.text, "╮┐") })
	})
}

// canvas colors a drawing. What doesn't fit fades out on the right.
func (r *renderer) canvas(c *diagram.Canvas, wide int) []line {
	out := make([]line, 0, c.H+1)
	show := min(c.W, wide)
	for y := range c.H {
		out = append(out, r.canvasRow(c, y, 0, show))
	}
	if c.W > wide {
		out = append(out, text(cut("This drawing is wider than the pane. Press enter to move around in it.", wide), style{fg: r.t.note, attr: italic}))
	}
	return out
}

func (r *renderer) canvasRow(c *diagram.Canvas, y, from, to int) line {
	var l line
	row := c.Row(y)
	for x := from; x < to; x++ {
		p := row[x]
		st := r.cellStyle(p)
		if c.W > to && x >= to-6 && !r.t.plain {
			st.fg = st.fg.mix(r.t.ground, float64(x-to+7)/7)
		}
		switch {
		case p.Cont:
			if x == from { // its other half is out of view
				l.add(" ", st)
			}
		case p.Ch == "":
			l.add(" ", st)
		case x+1 == to && x+1 < c.W && row[x+1].Cont:
			l.add(" ", st)
		default:
			l.add(p.Ch, st)
		}
	}
	// Trailing spaces without a background are nothing.
	for n := len(l.spans); n > 0 && l.spans[n-1].st.bg == 0 && strings.TrimRight(l.spans[n-1].text, " ") == ""; n-- {
		l.w -= len(l.spans[n-1].text)
		l.spans = l.spans[:n-1]
	}
	return l
}

func (r *renderer) cellStyle(p diagram.Cell) style {
	t := r.t
	hue := t.muted
	if p.Hue > 0 {
		hue = t.hues[(int(p.Hue)-1)%len(t.hues)]
	}
	own := color(0)
	if p.Bg != 0 {
		own = color(p.Bg)
		// Keep the author's color, but at a strength that suits the theme.
		hue = own.mix(t.bright, 0.35)
	}
	var st style
	switch p.Role {
	case diagram.Text:
		st.fg = t.text
		if p.Tint > 0 {
			st.fg = t.bright.mix(hue, 0.15)
		}
	case diagram.Strong:
		st.fg, st.attr = t.bright.mix(hue, 0.5), bold
		if t.plain {
			st.fg = hue
		}
	case diagram.Muted:
		st.fg = t.muted
	case diagram.Border:
		st.fg = hue.mix(t.ground, 0.15)
	case diagram.Line:
		st.fg = hue.mix(t.ground, 0.3)
	case diagram.Arrow:
		st.fg = hue
	case diagram.Label:
		st.fg, st.attr = t.text.mix(t.muted, 0.35), italic
	case diagram.Frame:
		st.fg = t.faint.mix(t.muted, 0.35)
	case diagram.FrameTitle:
		st.fg, st.attr = t.muted.mix(t.bright, 0.25), bold
	}
	if !t.plain {
		switch {
		case own != 0 && p.Tint > 0:
			st.bg = t.ground.mix(own, 0.3)
		case p.Tint > 0:
			st.bg = t.ground.mix(t.hues[(int(p.Tint)-1)%len(t.hues)], 0.13)
		case p.Tint < 0:
			st.bg = t.ground.mix(t.muted, 0.06)
		}
	}
	return st
}

// table renders each row as a unit of its own, so a row can be commented on.
func (r *renderer) table(b mdparse.Block, first, rest line, avail int) []unit {
	t := r.t
	rows := append([][]string{b.Header}, b.Rows...)
	cols := 0
	for _, row := range rows {
		cols = max(cols, len(row)) // also show cells GitHub would drop
	}
	cells := make([][][]span, len(rows))
	ws := make([]int, cols)
	for k, row := range rows {
		st := r.base()
		if k == 0 {
			st = style{fg: t.gold, attr: bold}
		}
		cells[k] = make([][]span, cols)
		for c := range cols {
			if c >= len(row) {
				continue
			}
			cells[k][c] = r.inline(row[c], st)
			n := 0
			for _, p := range cells[k][c] {
				if p.text == "\n" {
					n = 0
					continue
				}
				n += width(p.text)
				ws[c] = max(ws[c], n)
			}
		}
	}
	// Every column has a space on both sides. Narrow the widest until it fits.
	sum := 0
	for c := range ws {
		ws[c] = max(ws[c], 1)
		sum += ws[c] + 2
	}
	// Give cells their natural widths while they fit in the document pane.
	if sum > avail && cols*4 > avail {
		return r.stackedTable(b, rows, cells, first, rest, avail)
	}
	for ; sum > avail; sum-- {
		widest := 0
		for c := range ws {
			if ws[c] > ws[widest] {
				widest = c
			}
		}
		ws[widest]--
	}

	var out []unit
	for k := range rows {
		w := r.wrapper()
		parts, height := make([][]line, cols), 1
		for c := range parts {
			parts[c] = w.wrap(cells[k][c], fixed(ws[c]))
			height = max(height, len(parts[c]))
		}
		bg := color(0)
		switch {
		case k == 0:
			bg = t.band
		case k%2 == 0:
			bg = t.stripe
		}
		row := b.Start + k + 1
		if k == 0 {
			row--
		}
		u := unit{start: row - b.Start, end: b.Start + k + 1 - b.Start, plain: w.plain.String(),
			links: r.doc.BlockLinks(mdparse.Block{Kind: mdparse.KTable, Header: rows[k]})}
		for h := range height {
			head := rest
			if k == 0 && h == 0 {
				head = first
			}
			l := line{spans: slices.Clone(head.spans), w: head.w}
			for c := range parts {
				var part line
				if h < len(parts[c]) {
					part = parts[c][h]
				}
				space, left := ws[c]-part.w, 0
				if c < len(b.Align) {
					switch b.Align[c] {
					case mdparse.AlignRight:
						left = space
					case mdparse.AlignCenter:
						left = space / 2
					}
				}
				l.add(strings.Repeat(" ", max(left, 0)+1), style{bg: bg})
				for _, s := range part.spans {
					if s.st.bg == 0 {
						s.st.bg = bg
					}
					l.add(s.text, s.st)
				}
				l.add(strings.Repeat(" ", max(space-left, 0)+1), style{bg: bg})
			}
			u.lines, u.w = append(u.lines, l), max(u.w, l.w)
		}
		if t.plain && k == 0 {
			l := line{spans: slices.Clone(rest.spans), w: rest.w}
			l.add(strings.Repeat("─", sum), style{fg: t.muted})
			u.lines = append(u.lines, l)
		}
		out = append(out, u)
	}
	return out
}

// When the pane cannot fit even a few characters per column, show the cells
// vertically. Keep each source row selectable and each link attached to its text.
func (r *renderer) stackedTable(b mdparse.Block, rows [][]string, cells [][][]span, first, rest line, avail int) []unit {
	out := make([]unit, 0, len(rows))
	for k, row := range rows {
		w := r.wrapper()
		u := unit{start: k + 1, end: k + 1, links: r.doc.BlockLinks(mdparse.Block{Kind: mdparse.KTable, Header: row})}
		if k == 0 {
			u.start = 0
		}
		for c := range row {
			var ps []span
			if k > 0 {
				label := fmt.Sprintf("Column %d", c+1)
				if c < len(b.Header) && b.Header[c] != "" {
					label = mdparse.PlainText(b.Header[c], r.doc.Refs)
				}
				ps = append(ps, span{label + "  ", style{fg: r.t.muted, attr: bold}})
			}
			ps = append(ps, cells[k][c]...)
			for _, part := range w.wrap(ps, fixed(avail)) {
				head := rest
				if k == 0 && len(u.lines) == 0 {
					head = first
				}
				l := line{spans: slices.Clone(head.spans), w: head.w}
				l.append(part)
				u.lines = append(u.lines, l)
				u.w = max(u.w, l.w)
			}
		}
		u.plain = w.plain.String()
		out = append(out, u)
	}
	return out
}

// source shows the file as written, one unit per line.
func (r *renderer) source() []unit {
	out := make([]unit, 0, len(r.doc.Lines))
	for i, ps := range highlight(r.doc.Lines, "markdown", r.t) {
		out = append(out, r.sourceUnit(i+1, i+1, fmt.Sprint(i+1), ps))
	}
	return out
}

func (r *renderer) sourceUnit(start, end int, label string, ps []span) unit {
	num := len(fmt.Sprint(len(r.doc.Lines)))
	w := r.wrapper()
	u := unit{start: start, end: end, block: -1}
	for k, l := range w.wrap(ps, fixed(max(r.room-num-2, minRoom))) {
		if k > 0 {
			label = ""
		}
		full := text(fmt.Sprintf("%*s  ", num, label), style{fg: r.t.note})
		full.append(l)
		u.lines, u.w = append(u.lines, full), max(u.w, full.w)
	}
	u.plain = w.plain.String()
	return u
}

// context is how many unchanged lines the diff shows around a change.
const context = 2

// diff shows what changed, word by word, with a little context.
func (r *renderer) diff(hunks []review.Hunk) []unit {
	t := r.t
	plain := style{fg: t.muted}
	ins, del := style{fg: t.green}, style{fg: t.red.mix(t.ground, 0.2), attr: strike}
	if !t.plain {
		ins.bg = t.ground.mix(t.green, 0.14)
	}
	var out []unit
	at, total := 1, len(r.doc.Lines)
	same := func(to int, after, before bool) { // unchanged lines up to, not including, to
		from := at
		head, tail := from, to
		if after {
			head = min(from+context, to)
		}
		if before {
			tail = max(to-context, head)
		}
		if tail-head == 1 { // a fold that hides one line saves nothing
			head = tail
		}
		for ; at < to; at++ {
			if at == head && tail > head {
				l := text(fmt.Sprintf("⋯ %d unchanged lines", tail-head), style{fg: t.note, attr: italic})
				out = append(out, unit{start: head, end: tail - 1, block: -1, gap: 1, lines: []line{l}, w: l.w})
				at = tail
				if at >= to {
					break
				}
			}
			out = append(out, r.sourceUnit(at, at, fmt.Sprint(at), []span{{r.doc.Lines[at-1], plain}}))
		}
	}
	for i, h := range hunks {
		same(h.Start, i > 0, true)
		var ps []span
		for _, op := range review.WordDiff(strings.Join(h.Old, "\n"), strings.Join(h.New, "\n")) {
			st := r.base()
			switch op.Kind {
			case '+':
				st = ins
			case '-':
				st = del
			}
			text := strings.Join(op.Text, "")
			if op.Kind == '-' && len(h.New) > 0 && strings.Trim(text, " ") == "" {
				continue // only padding went away, as in a table
			}
			if op.Kind == '-' && len(h.New) > 0 && text == strings.Join(h.Old, "\n") {
				text += "\n" // a full rewrite: old text, then new text
			}
			ps = append(ps, span{text, st})
		}
		n := min(max(h.Start, 1), max(total, 1))
		out = append(out, r.sourceUnit(n, max(h.End, n), fmt.Sprint(n), ps))
		at = h.End + 1
	}
	same(total+1, len(hunks) > 0, false)
	return out
}
