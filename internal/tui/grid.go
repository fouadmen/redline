package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"redline/internal/mdparse"
)

const (
	widestGridColumn = 48
	mostRowsMeasured = 2000
	gridHeadRows     = 1
	gridDetailRows   = 4
)

type sortOrder int8

const (
	unsorted sortOrder = iota
	ascending
	descending
)

type grid struct {
	header    []string
	rows      [][]string
	widths    []int
	order     []int
	row       int
	column    int
	top       int
	left      int
	sortedBy  int
	sortOrder sortOrder
}

func (m *model) openGrid(s *tableShape, row int) {
	g := &grid{rows: s.block.Rows, header: s.block.Header, widths: make([]int, len(s.widths))}
	if g.header == nil {
		g.header = make([]string, len(s.widths))
	}
	r := m.newRenderer()
	for c := range g.widths {
		g.widths[c] = width(r.cellLine(g.header, c, style{}).String())
	}
	for _, cells := range g.rows[:min(len(g.rows), mostRowsMeasured)] {
		for c := range cells {
			g.widths[c] = max(g.widths[c], r.cellLine(cells, c, style{}).w)
		}
	}
	for c := range g.widths {
		g.widths[c] = min(max(g.widths[c], 3), widestGridColumn)
	}
	g.resetOrder()
	if s.hasHeader {
		row--
	}
	g.row = min(max(row, 0), max(len(g.rows)-1, 0))
	m.grid = g
}

func (r *renderer) cellLine(cells []string, column int, st style) line {
	var l line
	if column >= len(cells) {
		return l
	}
	for _, s := range r.inline(cells[column], st) {
		if s.text == "\n" {
			s.text = " / "
		}
		l.add(s.text, s.st)
	}
	return l
}

func (g *grid) resetOrder() {
	g.order = make([]int, len(g.rows))
	for i := range g.order {
		g.order[i] = i
	}
}

func (g *grid) cell(row, column int) string {
	if row < len(g.order) && column < len(g.rows[g.order[row]]) {
		return g.rows[g.order[row]][column]
	}
	return ""
}

func (m *model) sortGrid() {
	g := m.grid
	if g.sortedBy != g.column {
		g.sortedBy, g.sortOrder = g.column, unsorted
	}
	g.sortOrder = (g.sortOrder + 1) % (descending + 1)
	selected := g.order[g.row]
	g.resetOrder()
	if g.sortOrder != unsorted {
		keys := make([]sortKey, len(g.rows))
		for i, cells := range g.rows {
			if g.column < len(cells) {
				keys[i] = newSortKey(mdparse.PlainText(cells[g.column], m.book.Refs))
			}
		}
		slices.SortStableFunc(g.order, func(a, b int) int {
			if g.sortOrder == descending {
				a, b = b, a
			}
			return keys[a].compare(keys[b])
		})
	}
	g.row = slices.Index(g.order, selected)
}

type sortKey struct {
	number   float64
	isNumber bool
	text     string
}

func newSortKey(text string) sortKey {
	digits := strings.Trim(strings.ReplaceAll(text, ",", ""), " $€£¥%")
	n, err := strconv.ParseFloat(digits, 64)
	return sortKey{n, err == nil, strings.ToLower(text)}
}

func (k sortKey) compare(o sortKey) int {
	if k.isNumber && o.isNumber {
		return cmp.Compare(k.number, o.number)
	}
	if k.isNumber != o.isNumber {
		if k.isNumber {
			return -1
		}
		return 1
	}
	return cmp.Compare(k.text, o.text)
}

func (m *model) gridKey(k string) cmd {
	g := m.grid
	page := max(m.gridRowsShown()/2, 1)
	switch k {
	case "h", "left", "shift+tab":
		g.column--
	case "l", "right", "tab":
		g.column++
	case "j", "down":
		g.row++
	case "k", "up":
		g.row--
	case "space", "pgdown", "ctrl+d":
		g.row += page
	case "pgup", "ctrl+u":
		g.row -= page
	case "g", "home":
		g.row = 0
	case "G", "end":
		g.row = len(g.rows) - 1
	case "s":
		if len(g.rows) > 0 {
			m.sortGrid()
		}
	case "y":
		m.copy(mdparse.PlainText(g.cell(g.row, g.column), m.book.Refs))
		m.say("Copied the cell.")
	case "enter":
		links := mdparse.Links(g.cell(g.row, g.column), m.book.Refs)
		if m.grid = nil; len(links) > 0 {
			return m.openLinks(links)
		}
	default:
		m.grid = nil
	}
	g.row = min(max(g.row, 0), max(len(g.rows)-1, 0))
	g.column = min(max(g.column, 0), len(g.widths)-1)
	return nil
}

func (m *model) gridRowsShown() int { return max(m.h-footRows-gridHeadRows-gridDetailRows, 1) }

func (g *grid) numberWidth() int { return len(strconv.Itoa(len(g.rows))) + 2 }

func (g *grid) follow(rowsShown, roomForCells int) {
	g.top = min(max(g.top, g.row-rowsShown+1), g.row)
	start := 0
	for _, w := range g.widths[:g.column] {
		start += w + 2
	}
	end := start + g.widths[g.column] + 2
	g.left = min(max(g.left, end-roomForCells), start)
}

func (m *model) paintGrid() {
	g, s, t := m.grid, &m.scr, m.t
	r := m.newRenderer()
	numbers, shown := g.numberWidth(), m.gridRowsShown()
	g.follow(shown, m.w-numbers-1)

	s.fill(0, 0, m.w, 1, style{fg: t.text, bg: t.band})
	m.paintGridRow(r, 0, g.header, style{fg: t.gold, attr: bold}, t.band)
	if g.sortOrder != unsorted {
		m.paintSortMark(numbers)
	}
	for i := range min(shown, len(g.order)-g.top) {
		row := g.top + i
		y := gridHeadRows + i
		bg := t.ground
		if row%2 == 1 {
			bg = t.stripe
		}
		if row == g.row {
			bg = t.glow
		}
		s.fill(0, y, m.w, y+1, style{fg: t.text, bg: bg})
		m.paintGridRow(r, y, g.rows[g.order[row]], r.base(), bg)
		number := style{fg: t.note, bg: bg}
		if row == g.row {
			number.fg = t.gold
		}
		s.fill(0, y, numbers, y+1, number)
		s.put(0, y, text(fmt.Sprintf("%*d", numbers-1, g.order[row]+1), number), numbers)
	}
	s.fill(0, 0, numbers, 1, style{fg: t.text, bg: t.band})
	m.paintWholeCell(r)
	m.paintGridFooter()
}

func (m *model) paintGridRow(r *renderer, y int, cells []string, st style, bg color) {
	g := m.grid
	numbers := g.numberWidth()
	x := numbers - g.left
	for c, w := range g.widths {
		if x+w+2 > numbers && x < m.w {
			cell := r.cellLine(cells, c, st).cutTo(w)
			isSelected := c == g.column && (y == 0 || g.top+y-gridHeadRows == g.row)
			if isSelected && y > 0 {
				m.scr.fill(max(x, numbers), y, x+w+2, y+1, style{fg: m.t.bright, bg: m.t.band})
			}
			m.scr.put(x+1, y, cell.over(0, 0), m.w)
		}
		x += w + 2
	}
}

func (l line) cutTo(w int) line {
	if l.w <= w {
		return l
	}
	var out line
	for _, s := range l.spans {
		room := w - 1 - out.w
		if room <= 0 {
			break
		}
		kept := s.text
		if width(kept) > room {
			kept = strings.TrimSuffix(cut(kept, room+1), "…")
		}
		out.add(kept, s.st)
	}
	out.add("…", style{fg: l.spans[0].st.fg})
	return out
}

func (m *model) paintSortMark(numbers int) {
	g := m.grid
	x := numbers - g.left
	for _, w := range g.widths[:g.sortedBy] {
		x += w + 2
	}
	mark := map[sortOrder]string{ascending: "▲", descending: "▼"}[g.sortOrder]
	if at := x + g.widths[g.sortedBy] + 1; at >= numbers {
		m.scr.put(at, 0, text(mark, style{fg: m.t.leaf, bg: m.t.band}), m.w)
	}
}

func (m *model) paintWholeCell(r *renderer) {
	g, t := m.grid, m.t
	y := m.h - footRows - gridDetailRows
	m.scr.put(0, y, text(strings.Repeat("─", m.w), style{fg: t.faint}), m.w)
	name := mdparse.PlainText(g.header[g.column], m.book.Refs)
	if name == "" {
		name = fmt.Sprintf("Column %d", g.column+1)
	}
	spans := append([]span{{name + "  ", style{fg: t.muted, attr: bold}}}, r.inline(g.cell(g.row, g.column), r.base())...)
	for i, l := range r.wrap(spans, m.w-4) {
		if i < gridDetailRows-1 {
			m.scr.put(2, y+1+i, l, m.w-2)
		}
	}
}

func (m *model) paintGridFooter() {
	g, y := m.grid, m.h-1
	if m.msg != "" {
		m.scr.put(1, y, text(m.msg, style{fg: m.t.leaf}), m.w)
		m.msg = ""
		return
	}
	m.scr.put(1, y, m.hintLine([]hint{{"esc", "back"}, {"h j k l", "move"}, {"s", "sort"}, {"y", "copy the cell"}}), m.w)
	at := text(fmt.Sprintf("row %d of %d, column %d of %d", g.row+1, len(g.rows), g.column+1, len(g.widths)), style{fg: m.t.muted})
	m.scr.put(m.w-at.w-1, y, at, m.w)
}
