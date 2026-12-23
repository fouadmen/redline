package tui

import (
	"fmt"
	"slices"
	"strings"

	"redline/internal/diagram"
	"redline/internal/mdparse"
	"redline/internal/review"
)

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (m *model) card(r *renderer, c *review.Comment, w int) []line {
	wr := r.wrapper()
	t := m.t
	w = max(w, minRoom)
	if c.Resolved {
		words := strings.Join(strings.Fields(c.Body), " ")
		if n := len(c.Replies); n > 0 {
			words += " ↳ " + strings.Join(strings.Fields(c.Replies[n-1].Body), " ")
		}
		all := wr.wrap([]span{{"✓ " + c.ID + " resolved  " + words, style{fg: t.note}}}, fixed(1<<20))[0]
		return []line{text(cut(all.String(), w), style{fg: t.note})}
	}
	ink := t.severity(c.Severity)
	bg := color(0)
	if !t.plain {
		bg = t.ground.mix(ink, 0.09)
	}
	var out []line
	put := func(ps ...span) {
		for _, l := range wr.wrap(ps, fixed(w-3)) {
			full := text("▍", style{fg: ink, bg: bg})
			full.add(" ", style{bg: bg})
			for _, s := range l.spans {
				if s.st.bg == 0 {
					s.st.bg = bg
				}
				full.add(s.text, s.st)
			}
			full.add(strings.Repeat(" ", max(w-full.w, 0)), style{bg: bg})
			out = append(out, full)
		}
	}
	body := func(lead []span, s string) {
		for i, l := range strings.Split(s, "\n") {
			if i > 0 {
				lead = append(lead, span{"\n", style{}})
			}
			lead = append(lead, r.inline(l, style{fg: t.text})...)
		}
		put(lead...)
	}

	kind := c.Severity
	if c.Suggest != nil && c.Body == "" {
		kind = "suggestion"
	}
	meta := "  " + c.ID
	if c.Author != review.You {
		meta += " by " + c.Author
	}
	if c.End > c.Start {
		meta += fmt.Sprintf(", lines %d-%d", c.Start, c.End)
	} else {
		meta += fmt.Sprintf(", line %d", c.Start)
	}
	if age := review.Age(c.At); age != "now" {
		meta += ", " + age
	}
	if !c.Sent {
		meta += ", not sent yet"
	} else if c.Author == review.You {
		meta += ", sent"
	}
	put(span{capitalize(kind), style{fg: ink, attr: bold}}, span{meta, style{fg: t.note}})

	now := c.Quote
	if c.Anchor != "" {
		now = c.Anchor
	}
	applied := c.Suggest != nil && now == *c.Suggest && c.Anchor != ""
	switch {
	case c.Lost:
		quote, _, more := strings.Cut(now, "\n")
		if more {
			quote += " …"
		}
		put(span{"⚠ This text is gone from the file: ", style{fg: t.amber}}, span{quote, style{fg: t.muted}})
	case applied:
		put(span{"✓ The suggestion is in the file now.", style{fg: t.green}})
	case c.Anchor != "":
		put(span{"The text changed since this comment.", style{fg: t.note, attr: italic}})
	}
	if c.Body != "" {
		body(nil, c.Body)
	}
	if c.Suggest != nil && !applied {
		var ps []span
		for _, op := range review.WordDiff(now, *c.Suggest) {
			words, st := strings.Join(op.Text, ""), style{fg: t.muted}
			switch op.Kind {
			case review.Added:
				st = style{fg: t.green}
			case review.Removed:
				st = style{fg: t.red.mix(t.ground, 0.2), attr: strike}
				if words == now && *c.Suggest != "" {
					words += "\n"
				}
			}
			ps = append(ps, span{words, st})
		}
		put(ps...)
	}
	for _, p := range c.Replies {
		who := style{fg: t.link, attr: bold}
		if p.Author == review.You {
			who.fg = t.muted
		}
		body([]span{{"↳ " + p.Author + "  ", who}}, p.Body)
	}
	return out
}

func (m *model) paint() {
	t, s := m.t, &m.scr
	base := style{fg: t.text, bg: t.ground}
	s.fill(0, 0, m.w, m.h, base)
	s.cursorX = -1
	s.pictures = s.pictures[:0]
	if m.zoom != nil {
		m.paintZoom()
		return
	}
	h := m.bodyHeight()
	m.paintBody(h)
	if m.rail >= 0 {
		m.paintRail(h)
	}
	m.paintMap(h)
	m.paintHeader()
	if m.treeEdge() > 0 {
		m.paintTree(h)
	}
	if m.edit != nil {
		m.paintEditor(headRows + h)
	}
	if m.pick != nil {
		m.paintPicker(h)
	}
	if m.glance != nil {
		m.paintGlance(h)
	}
	if m.help {
		m.paintHelp(h)
	}
	m.paintFooter()
}

func (m *model) paintBody(h int) {
	t, s := m.t, &m.scr
	top := m.shownTop()
	lo, hi := m.selectedItems()
	here := m.sectionAt(m.items[m.cur].start)
	start, _ := slices.BinarySearch(m.maxBottomThroughItem, top+1)
	for i := start; i < len(m.items); i++ {
		it := &m.items[i]
		m.paintBars(it, top, h)
		if it.bottom() <= top || it.off >= top+h {
			if it.off >= top+h && !it.side && it.comment == nil {
				break
			}
			continue
		}
		x := m.col + it.x
		edge := min(x, m.col)
		y0 := headRows + it.off - top
		from, to := max(y0, headRows), min(y0+it.height(), headRows+h)
		if rows := it.imageRows; rows > 0 && !m.help && m.pick == nil && m.glance == nil && m.treeEdge() <= x {
			if bottom := min(to, y0+int(rows)); bottom > from {
				p := m.pictures[it.block]
				skip := (from - y0) * p.height / int(rows)
				height := max(1, (bottom-y0)*p.height/int(rows)-skip)
				s.pictures = append(s.pictures, placement{p, x + (m.room-int(it.imageCols))/2, from, int(it.imageCols), bottom - from, skip, height})
			}
		}
		end := max(it.w, m.room)
		if it.side {
			edge, end = x, m.margin-2
		}
		lines := m.linesOf(i)
		for y := from; y < min(to, y0+len(lines)); y++ {
			s.put(x, y, lines[y-y0], m.w-2)
		}
		if i >= lo && i <= hi {
			if i > lo && it.gap > 0 && m.selectionAnchor != noSelection {
				from = max(from-int(it.gap), headRows)
			}
			if !t.plain {
				s.shade(edge-1, from, edge+end+1, to, func(st *style) {
					if st.bg == t.ground || st.bg == t.stripe {
						st.bg = t.glow
					}
				})
			}
			for y := from; y < to; y++ {
				if it.side {
					s.put(x-2, y, text("▎", style{fg: t.gold}), m.w)
				} else {
					s.put(edge-3, y, text("▌", style{fg: t.gold}), m.w)
				}
			}
		}
		if it.changed {
			for y := max(y0, headRows); y < to; y++ {
				s.put(edge-2, y, text("▎", style{fg: t.amber}), m.w)
			}
		}
		if m.look.Focus && (i < lo || i > hi) {
			f := 0.68
			if m.sectionAt(it.start) == here {
				f = 0.3
			}
			s.shade(edge-3, from, edge+end+1, to, m.fade(f))
		}
	}
}

func (m *model) paintBars(it *item, top, h int) {
	from, to := max(it.off-int(it.gap), top), min(it.off, top+h)
	if from >= to || it.block == noBlock || it.blockAbove == noBlock {
		return
	}
	bars := m.newRenderer().barsBetween(&m.doc.Blocks[it.blockAbove], &m.doc.Blocks[it.block])
	for y := from; y < to; y++ {
		m.scr.put(m.col, headRows+y-top, bars, m.w-2)
	}
}

func (m *model) fade(f float64) func(*style) {
	t := m.t
	return func(st *style) {
		if t.plain {
			st.attr |= faint
			return
		}
		st.fg = st.fg.mix(t.ground, f)
		if st.bg != t.ground {
			st.bg = st.bg.mix(t.ground, f)
		}
		st.line = st.line.mix(t.ground, f)
	}
}

func (m *model) railTop() int {
	h := m.bodyHeight() - 2
	if len(m.sections) <= h {
		return 0
	}
	return min(max(m.sectionAt(m.current().start)-h/2, 0), len(m.sections)-h)
}

func (m *model) paintRail(h int) {
	t, s := m.t, &m.scr
	w := m.railW
	here := m.sectionAt(m.current().start)
	open := map[int]string{}
	for _, sev := range review.Severities {
		for _, c := range m.rev.Open() {
			if i := m.sectionAt(c.Start); c.Severity == sev.Name && open[i] == "" {
				open[i] = sev.Name
			}
		}
	}
	first := m.railTop()
	for i := first; i < len(m.sections) && i-first < h-2; i++ {
		sec := m.sections[i]
		y := headRows + 1 + i - first
		st := style{fg: t.muted}
		mark := style{fg: t.faint}
		sign := "·"
		if m.isRead(i) {
			st.fg, sign, mark.fg = t.note, "✓", t.green.mix(t.ground, 0.35)
		}
		if i == here {
			st, sign, mark.fg = style{fg: t.gold, attr: bold}, "◆", t.gold
		}
		s.put(m.rail, y, text(sign, mark), m.w)
		indent := min(max(sec.level-1, 0), 4)
		room := w - 3 - indent
		s.put(m.rail+2+indent, y, text(cut(clean(sec.title), room), st), m.w)
		if sev := open[i]; sev != "" {
			s.put(m.rail+w-1, y, text("●", style{fg: t.severity(sev)}), m.w)
		}
	}
}

func (m *model) paintMap(h int) {
	if m.total <= h {
		return
	}
	t, s := m.t, &m.scr
	at := func(row int) int { return headRows + min(row*h/max(m.total, 1), h-1) }
	top := m.shownTop()
	a, b := at(top), at(min(top+h, m.total))
	for y := headRows; y < headRows+h; y++ {
		st, ch := style{fg: t.faint.mix(t.ground, 0.5)}, "│"
		if y >= a && y <= b {
			st, ch = style{fg: t.muted}, "┃"
		}
		s.put(m.w-1, y, text(ch, st), m.w)
	}
	for _, i := range m.marks {
		it := &m.items[i]
		switch {
		case it.comment != nil:
			s.put(m.w-1, at(it.off), text("●", style{fg: t.severity(it.comment.Severity)}), m.w)
		case it.changed:
			s.put(m.w-1, at(it.off), text("▐", style{fg: t.amber}), m.w)
		}
	}
}

func (m *model) minutes() int {
	words := m.unreadWords
	if words == 0 {
		return 0
	}
	return max((words+115)/230, 1)
}

func (m *model) paintHeader() {
	t, s := m.t, &m.scr
	type chipped struct {
		line
		spare int
	}
	var chips []chipped
	spare := 0
	chip := func(words string, st style) { chips = append(chips, chipped{text(words, st), spare}) }
	n, read := len(m.sections), m.readSections
	switch m.view {
	case viewSource:
		chip("Source", style{fg: t.link, attr: bold})
	case viewDiff:
		chip("Changes", style{fg: t.link, attr: bold})
	}
	spare = 2
	if m.query != "" && m.search == nil {
		at, of := m.matchPosition()
		chip(fmt.Sprintf("/%s %d of %d", clean(m.query), at, of), style{fg: t.link})
	}
	spare = 4
	if n > 0 && read > 0 && read < n {
		chip(fmt.Sprintf("%d/%d read", read, n), style{fg: t.muted})
	}
	spare = 5
	if left := m.minutes(); left > 0 && !m.partial {
		chip(fmt.Sprintf("%d min left", left), style{fg: t.muted})
	}
	spare = 1
	if n := len(m.hunks); n > 0 {
		chip("▎"+count(n, "change"), style{fg: t.amber})
	}
	if open := m.rev.Open(); len(open) > 0 {
		worst := "note"
		for _, sev := range review.Severities {
			if strings.Contains(review.Count(open), sev.Name) {
				worst = sev.Name
				break
			}
		}
		chip(fmt.Sprintf("● %d open", len(open)), style{fg: t.severity(worst), attr: bold})
	}
	spare = 3
	if n := len(m.rev.Unsent()); n > 0 {
		chip(fmt.Sprintf("%d to send", n), style{fg: t.link})
	}
	spare = 2
	if len(m.lint) > 0 && !m.hideLint {
		chip(fmt.Sprintf("⚠ %d", len(m.lint)), style{fg: t.amber})
	}
	spare = 1
	switch m.hash {
	case m.rev.Approved:
		chip("✓ approved", style{fg: t.green, attr: bold})
	case m.rev.Rejected:
		chip("✗ changes requested", style{fg: t.red, attr: bold})
	}

	var left line
	left.add(" ", style{})
	if n := len(m.back); n > 0 {
		left.add("‹ "+clean(base(m.back[n-1].path)), style{fg: t.muted})
		left.add("  ", style{})
	}
	pos := ""
	if i := m.fileIndex(); i >= 0 && len(m.files) > 1 {
		pos = fmt.Sprintf("  %d of %d", i+1, len(m.files))
	}
	name := "stdin"
	if m.path != "" {
		name = m.shownPath()
	}
	var right line
	for drop := 6; ; drop-- {
		right = line{}
		for _, c := range chips {
			if c.spare >= drop && c.spare > 0 {
				continue
			}
			if right.w > 0 {
				right.add("   ", style{})
			}
			right.append(c.line)
		}
		if drop == 1 || left.w+min(width(name+pos), 40)+right.w+5 <= m.w {
			break
		}
	}
	room := m.w - right.w - left.w - 4
	if over := width(name+pos) - max(room, 12); over > 0 {
		rs := []rune(name)
		name = "…" + string(rs[min(over+1, len(rs)-1):])
	}
	left.add(name, style{fg: t.bright, attr: bold})
	left.add(pos, style{fg: t.muted})
	if i := m.sectionAt(m.items[m.cur].start); i >= 0 && m.rail < 0 {
		if rest := m.w - right.w - left.w - 6; rest > 14 {
			left.add("   "+cut(clean(m.sections[i].title), rest-1), style{fg: t.muted, attr: italic})
		}
	}
	s.put(0, 0, left, max(m.w-right.w-2, 10))
	s.put(m.w-right.w-1, 0, right, m.w)

	done := 0
	if n > 0 {
		done = m.w * read / n
	}
	s.put(0, 1, blend(strings.Repeat("─", done), t.gold.mix(t.ground, 0.35), t.leaf, style{}), m.w)
	s.put(done, 1, text(strings.Repeat("─", m.w-done), style{fg: t.faint.mix(t.ground, 0.35)}), m.w)
}

func base(p string) string { return p[strings.LastIndexByte(p, '/')+1:] }

type hint struct{ key, what string }

func (m *model) hintLine(hs []hint) line {
	var l line
	for i, h := range hs {
		if i > 0 {
			l.add("   ", style{})
		}
		l.add(h.key, style{fg: m.t.bright, attr: bold})
		l.add(" "+h.what, style{fg: m.t.muted})
	}
	return l
}

func (m *model) paintFooter() {
	t, s := m.t, &m.scr
	y := m.h - 1
	var hs []hint
	it := m.current()
	switch {
	case m.confirm != nil:
		l := text(" "+clean(m.confirm.text)+"   ", style{fg: t.amber, attr: bold})
		l.append(m.hintLine([]hint{{"y", "yes"}, {"n", "no"}}))
		s.put(0, y, l, m.w)
		return
	case m.search != nil:
		s.put(1, y, text("/", style{fg: t.gold, attr: bold}), m.w)
		ls, cx, _ := m.search.draw(m.w-4, 1, style{fg: t.bright})
		s.put(2, y, ls[0], m.w)
		s.cursorX, s.cursorY = 2+cx, y
		return
	case m.msg != "":
		st := style{fg: t.leaf}
		if t.plain {
			st.fg = t.gold
		}
		if m.msgErr {
			st.fg = t.red
		}
		s.put(1, y, text(cut(strings.Join(strings.Fields(clean(m.msg)), " "), m.w-2), st), m.w)
		return
	case m.help:
		hs = []hint{{"j k", "scroll"}, {"esc", "back"}}
	case m.glance != nil:
		hs = []hint{{"enter", "go there"}, {"j k", "scroll"}, {"esc", "back"}}
	case m.pick != nil:
		hs = []hint{{"↑↓", "move"}, {"enter", "choose"}, {"esc", "back"}}
	case m.edit != nil:
		hs = m.edit.hints
	case m.tree != nil && m.tree.focus && m.tree.filter != nil:
		hs = []hint{{"↑↓", "move"}, {"enter", "open"}, {"esc", "clear"}}
	case m.tree != nil && m.tree.focus:
		hs = []hint{{"enter", "open"}, {"j k", "move"}, {"h l", "fold"}, {"/", "filter"}, {"esc", "read"}, {"f", "hide"}}
	case m.selectionAnchor != noSelection && m.path == "":
		hs = []hint{{"y", "copy selection"}, {"esc", "clear"}}
	case m.selectionAnchor != noSelection:
		hs = []hint{{"c", "comment on the range"}, {"s", "suggest"}, {"J/K", "grow or shrink"}, {"esc", "clear"}}
	case it.comment != nil && it.comment.Resolved:
		hs = []hint{{"x", "reopen"}, {"enter", "reply"}, {"d", "delete"}, {"h", "hide resolved"}}
	case it.comment != nil:
		hs = []hint{{"enter", "reply"}, {"x", "resolve"}, {"e", "edit"}, {"d", "delete"}}
	default:
		if len(m.back) > 0 {
			hs = append(hs, hint{"esc", "back to " + clean(base(m.back[len(m.back)-1].path))})
		}
		switch {
		case it.drawing:
			hs = append(hs, hint{"enter", "open drawing"})
		case len(m.linksOf(it)) > 0:
			hs = append(hs, hint{"enter", "open link"}, hint{"p", "peek"})
		default:
			if _, closed, ok := m.foldAt(it); ok {
				hs = append(hs, hint{"enter", map[bool]string{true: "unfold", false: "fold"}[closed]})
			}
		}
		hs = append(hs, hint{"+/-", "width"}, hint{"space", "read on"})
		if m.path != "" {
			hs = append(hs, hint{"c", "comment"}, hint{"s", "suggest"})
		} else {
			hs = append(hs, hint{"/", "search"}, hint{"y", "copy"})
		}
		if len(m.hunks) > 0 {
			hs = append(hs, hint{"D", "changes"})
		}
	}
	if n := len(m.rev.Unsent()); n > 0 && m.edit == nil && m.pick == nil && !m.help {
		hs = append(hs, hint{"S", fmt.Sprintf("send %d", n)})
	}
	help := line{}
	if m.edit == nil && m.pick == nil && m.glance == nil && !m.help {
		help = m.hintLine([]hint{{"T", "look"}, {"?", "keys"}})
	}
	used := 0
	for i, h := range hs {
		used += width(h.key) + 1 + width(h.what)
		if i > 0 {
			used += 3
		}
		if used > m.w-help.w-4 && i > 0 {
			hs = hs[:i]
			break
		}
	}
	s.put(1, y, m.hintLine(hs), m.w-help.w-2)
	s.put(m.w-help.w-1, y, help, m.w)
}

func (m *model) paintEditor(y int) {
	t, s, e := m.t, &m.scr, m.edit
	ink := t.gold
	if !e.multi {
		sev, _ := review.ParseSeverity(e.value())
		if sev != "note" {
			ink = t.severity(sev)
		}
	}
	h := e.height(m.h)
	bg := t.panel
	s.fill(0, y, m.w, y+h+2, style{fg: t.text, bg: bg})
	s.put(0, y, blend(strings.Repeat("─", m.w), ink, t.ground, style{bg: t.ground}), m.w)
	s.put(m.col-1, y, text(" "+cut(clean(e.title), max(m.w-m.col-2, 8))+" ", style{fg: ink, bg: t.ground, attr: bold}), m.w)
	e.w = max(min(m.room, m.w-m.col-2), 8)
	ls, cx, cy := e.f.draw(e.w, h, style{fg: t.bright})
	for i, l := range ls {
		s.put(m.col, y+1+i, l, m.w)
	}
	for i := range h {
		s.put(m.col-3, y+1+i, text("▌", style{fg: ink}), m.w)
	}
	s.cursorX, s.cursorY = m.col+cx, y+1+cy
}

func (m *model) panel(x, y, w, h int, title string) {
	t, s := m.t, &m.scr
	st := style{fg: t.gold.mix(t.panel, 0.45), bg: t.panel}
	s.fill(x, y, x+w, y+h, style{fg: t.text, bg: t.panel})
	s.put(x, y, text("╭"+strings.Repeat("─", w-2)+"╮", st), m.w)
	for k := y + 1; k < y+h-1; k++ {
		s.put(x, k, text("│", st), m.w)
		s.put(x+w-1, k, text("│", st), m.w)
	}
	s.put(x, y+h-1, text("╰"+strings.Repeat("─", w-2)+"╯", st), m.w)
	s.put(x+2, y, text(" "+title+" ", style{fg: t.gold, bg: t.panel, attr: bold}), x+w-2)
	if !t.plain {
		s.shade(x+w, y+1, x+w+1, y+h, m.fade(0.6))
		s.shade(x+1, y+h, x+w+1, y+h+1, m.fade(0.6))
	}
}

func (m *model) paintPicker(h int) {
	t, s, p := m.t, &m.scr, m.pick
	if p.moved == nil {
		s.shade(0, headRows, m.w, headRows+h, m.fade(0.55))
	}
	w := max(min(m.w-6, 92), min(m.w, 24))
	if p.moved != nil {
		w = min(w, 64)
	}
	tall := max(min(len(p.all)+4, h-1), min(h, 5))
	x, y := (m.w-w)/2, headRows+max(min((h-tall)/3, 3), 0)
	m.panel(x, y, w, tall, clean(p.title))
	room := max(tall-4, 1)
	s.put(x+2, y+1, text("›", style{fg: t.gold, attr: bold}), x+w-1)
	ls, cx, _ := p.f.draw(w-8, 1, style{fg: t.bright})
	s.put(x+4, y+1, ls[0], x+w-1)
	if len(p.f.text) == 0 {
		s.put(x+4, y+1, text("type to filter", style{fg: t.note, attr: italic}), x+w-1)
	}
	s.cursorX, s.cursorY = x+4+cx, y+1
	p.top = min(p.top, p.cur)
	if p.cur >= p.top+room {
		p.top = p.cur - room + 1
	}
	for i := p.top; i < len(p.shown) && i < p.top+room; i++ {
		c := p.all[p.shown[i]]
		row := y + 3 + i - p.top
		if row >= y+tall-1 {
			break
		}
		st := c.st
		if st.fg == 0 {
			st.fg = t.text
		}
		if i == p.cur {
			s.fill(x+1, row, x+w-1, row+1, style{fg: t.text, bg: t.band})
			s.put(x+1, row, text("▌", style{fg: t.gold}), m.w)
			st.attr |= bold
		}
		detail := cut(clean(c.detail), max(w/2, 8))
		dw := width(detail)
		s.put(x+3, row, text(cut(clean(strings.ReplaceAll(c.title, "\n", " ")), w-dw-8), st), x+w-dw-3)
		s.put(x+w-dw-3, row, text(detail, style{fg: t.muted}), x+w-1)
	}
	if len(p.shown) == 0 {
		s.put(x+4, y+3, text("Nothing matches.", style{fg: t.muted, attr: italic}), x+w-1)
	}
}

var helpKeys = []struct {
	title string
	keys  []hint
}{
	{"Read", []hint{
		{"space", "scroll on, mark the section read, go to the next"},
		{"j k", "next, previous block"},
		{"+ - 0", "narrower, wider, reset the reading width"},
		{"] [", "next, previous heading"},
		{"g G", "top, bottom"},
		{"o", "outline"},
		{"t", "jump to any heading, comment, change or problem"},
		{"/ n N", "search, next, previous match"},
		{"enter", "on a heading or a title: fold it, or open it again"},
		{"Z", "fold or open all sections"},
		{"u", "mark the section unread"},
	}},
	{"Links and drawings", []hint{
		{"enter", "open a link, or a drawing on the whole screen"},
		{"p", "peek at a link or a note without leaving"},
		{"esc", "go back. So do ← and backspace"},
		{"→", "go forward again"},
	}},
	{"Comment", []hint{
		{"c", "comment. Start with !! ! ? ~ or +"},
		{"", "!! blocker, ! issue, ? question, ~ nit, + praise"},
		{"s", "suggest a replacement"},
		{"J K", "select several blocks first"},
		{"} {", "next, previous comment"},
		{"C", "list comments"},
		{"enter", "on a comment: reply"},
		{"x e d", "on a comment: resolve, edit, delete"},
		{"h", "hide or show resolved comments"},
	}},
	{"Finish", []hint{
		{"S", "send the review to an agent"},
		{"a", "approve this version"},
		{"R", "request changes"},
		{"m", "mark all changes as seen"},
		{"Y E", "copy the review, save it beside the file"},
	}},
	{"See more", []hint{
		{"T", "look: themes, spotlight, smooth scrolling"},
		{"z", "spotlight: dim all but what you are reading"},
		{"D", "what changed since your last review"},
		{") (", "next, previous change"},
		{"v", "toggle source view"},
		{"L", "list problems, such as broken links"},
		{"w", "hide or show those problems"},
	}},
	{"Files", []hint{
		{"f", "browse the folder. Again to hide it"},
		{"", "in it: enter open, h l fold, / filter"},
		{"tab", "next file"},
		{"e", "on the text: open the file in your editor"},
		{"y", "copy the text under the cursor, or only the code of a listing"},
		{"q", "quit. Everything is saved"},
	}},
}

func (m *model) paintHelp(h int) {
	t, s := m.t, &m.scr
	s.shade(0, headRows, m.w, headRows+h, m.fade(0.55))
	var cols [2][]line
	split := m.w >= 116
	for i, g := range helpKeys {
		if m.path == "" {
			switch g.title {
			case "Comment", "Finish":
				continue
			case "Files":
				g.title = "Standard input"
				g.keys = []hint{{"J K", "select several blocks"}, {"y", "copy text"}, {"q", "quit without saving"}}
			}
		}
		c := 0
		if split && i >= 3 {
			c = 1
		}
		if len(cols[c]) > 0 {
			cols[c] = append(cols[c], line{})
		}
		cols[c] = append(cols[c], text(g.title, style{fg: t.gold, attr: bold}))
		for _, k := range g.keys {
			if m.path == "" && (k.key == "D" || k.key == ") (") {
				continue
			}
			l := text(fmt.Sprintf("%-7s", k.key), style{fg: t.bright, attr: bold})
			l.w = max(l.w, 7)
			l.add(k.what, style{fg: t.text})
			cols[c] = append(cols[c], l)
		}
	}
	rows, w := max(len(cols[0]), len(cols[1])), min(m.w-2, 64)
	if split {
		w = 114
	}
	tall := min(rows+2, h)
	m.helpTop = max(min(m.helpTop, rows-(tall-2)), 0)
	x, y := (m.w-w)/2, headRows+max((h-tall)/3, 0)
	m.panel(x, y, w, tall, "Keys")
	for c, ls := range cols {
		for k := m.helpTop; k < len(ls) && k-m.helpTop < tall-2; k++ {
			s.put(x+3+c*56, y+1+k-m.helpTop, ls[k], x+w-1)
		}
	}
}

func (z *zoom) lay(w int) {
	if z.art {
		if c, ok := diagram.ASCII(strings.Split(clean(z.src), "\n")); ok {
			z.c = c
		}
		return
	}
	src := z.src
	if z.turned%2 == 1 {
		src = diagram.Turn(src)
	}
	if c, err := diagram.Mermaid(src, w); err == nil {
		z.c = c
	}
}

func (m *model) paintZoom() {
	t, s, z := m.t, &m.scr, m.zoom
	h, w := m.h-2, m.w-2
	z.x, z.y = max(min(z.x, z.c.W-w), 0), max(min(z.y, z.c.H-h), 0)
	x, y := 1+max((w-z.c.W)/2, 0), 1+max((h-z.c.H)/2, 0)
	r := m.newRenderer()
	for k := 0; k < h && z.y+k < z.c.H; k++ {
		s.put(x, y+k, r.canvasRow(z.c, z.y+k, z.x, min(z.x+w, z.c.W)), m.w-1)
	}
	hs := []hint{{"esc", "back"}}
	if z.c.W > w || z.c.H > h {
		hs = append(hs, hint{"h j k l", "move"})
	}
	if !z.art {
		hs = append(hs, hint{"r", "turn"})
	}
	hs = append(hs, hint{"y", "copy the source"})
	if m.msg != "" {
		s.put(1, m.h-1, text(m.msg, style{fg: t.leaf}), m.w)
		m.msg = ""
		return
	}
	s.put(1, m.h-1, m.hintLine(hs), m.w)
	if z.c.W > w || z.c.H > h {
		at := text(fmt.Sprintf("%d%% across, %d%% down", (z.x+w)*100/max(z.c.W, z.x+w), (z.y+h)*100/max(z.c.H, z.y+h)), style{fg: t.muted})
		s.put(m.w-at.w-1, m.h-1, at, m.w)
	}
}

func Render(name, src string, width int) string {
	m := &model{t: themes[0], links: linkTable{}}
	m.doc = mdparse.ParseFile(name, src)
	r := &renderer{doc: m.doc, t: m.t, room: min(proseWidth(width), width), wide: width, links: &m.links}
	sc := screen{links: &m.links}
	var b []byte
	above := noBlock
	for _, u := range r.units() {
		if above != noBlock && above != u.block {
			b = append(b, strings.Repeat("\n", gapBetween(&m.doc.Blocks[above], &m.doc.Blocks[u.block]))...)
		}
		above = u.block
		for _, l := range r.draw(&u) {
			var cur style
			for _, sp := range l.spans {
				b = sc.sgr(b, &cur, sp.st)
				b = append(b, strings.ReplaceAll(sp.text, string(inlineCodePadding), " ")...)
			}
			b = sc.sgr(b, &cur, style{})
			b = append(b, '\n')
		}
	}
	return string(b)
}
