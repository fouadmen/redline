package tui

import (
	"cmp"
	"slices"

	"redline/internal/mdparse"
)

type selected struct{ start, end int }

var nothingSelected = selected{}

func (m *model) isSelecting() bool { return m.selection != nothingSelected }

func (m *model) startSelecting() {
	it := m.current()
	m.selection = selected{it.start, it.end}
}

func (m *model) find(old *item) int {
	if old.unit == nil {
		return 0
	}
	at := 0
	for i := range m.items {
		it := &m.items[i]
		if old.comment != nil && it.comment != nil && it.comment.ID == old.comment.ID {
			return i
		}
		if it.comment == nil && cmp.Or(cmp.Compare(it.start, old.start), cmp.Compare(it.row, old.row)) <= 0 {
			at = i
		}
	}
	return at
}

func (m *model) current() *item {
	if m.cur < 0 || m.cur >= len(m.items) {
		return nil
	}
	return &m.items[m.cur]
}

func (m *model) bodyHeight() int {
	h := m.h - headRows - footRows
	if m.edit != nil {
		h -= m.edit.height(m.h) + 2
	}
	return max(h, 1)
}

func (m *model) clamp() {
	limit := func() { m.top = max(min(m.top, m.total+1-m.bodyHeight()), 0) }
	limit()
	if m.isPaged() {
		m.loadPagesAroundTop()
		limit()
	}
	m.settle()
}

func (m *model) show(i int) {
	it, h := &m.items[i], m.bodyHeight()
	m.top = max(m.top, it.bottom()-h)
	m.top = min(m.top, max(it.off-1, 0))
	m.clamp()
}

func (m *model) selectItem(i int, jump bool) {
	m.cur = min(max(i, 0), len(m.items)-1)
	if jump {
		m.top = m.items[m.cur].off - 1
		m.clamp()
	}
	m.show(m.cur)
}

func (m *model) step(dir int) {
	it, h := m.current(), m.bodyHeight()
	bottom := it.bottom()
	if dir > 0 && it.off <= m.top+h && bottom > m.top+h {
		m.top = min(m.top+max(h/2, 1), bottom-h)
		m.clamp()
		return
	}
	if dir < 0 && it.off < m.top && bottom > m.top {
		m.top = max(m.top-max(h/2, 1), it.off-1)
		m.clamp()
		return
	}
	m.selectItem(m.cur+dir, false)
}

func (m *model) scroll(rows int) {
	m.top += rows
	m.clamp()
	h := m.bodyHeight()
	for m.cur < len(m.items)-1 && m.items[m.cur].bottom() <= m.top {
		m.cur++
	}
	for m.cur > 0 && m.items[m.cur].off >= m.top+h {
		m.cur--
	}
}

func (m *model) goToStart() {
	m.top = 0
	m.clamp()
	m.selectItem(0, true)
}

func (m *model) goToEnd() {
	if m.isPaged() {
		last := m.book.PageCount()
		m.top = m.total
		m.moveWindow(last-1, last)
	}
	m.selectItem(len(m.items)-1, false)
}

func (m *model) jumpAmongItems(dir int, what string, match func(*item) bool) {
	n := len(m.items)
	for k := 1; k <= n; k++ {
		i := ((m.cur+dir*k)%n + n) % n
		if match(&m.items[i]) {
			wrapped := dir > 0 && i <= m.cur || dir < 0 && i >= m.cur
			m.selectItem(i, true)
			m.sayWhenWrapped(wrapped, dir, what)
			return
		}
	}
	m.say("No %s here.", what)
}

func (m *model) sayWhenWrapped(wrapped bool, dir int, what string) {
	if wrapped {
		m.say("Back around to the %s %s.", map[int]string{1: "first", -1: "last"}[dir], what)
	}
}

func (m *model) jumpAmongLines(dir int, what string, count int, lineOf func(int) int) {
	if count == 0 {
		m.say("No %s here.", what)
		return
	}
	it := m.current()
	next := 0
	if dir > 0 {
		for next < count && lineOf(next) <= it.end {
			next++
		}
	} else {
		for next = count - 1; next >= 0 && lineOf(next) >= it.start; {
			next--
		}
	}
	wrapped := next < 0 || next >= count
	next = (next + count) % count
	m.gotoLine(lineOf(next))
	m.sayWhenWrapped(wrapped, dir, what)
}

func (m *model) gotoLine(line int) {
	m.openLine(line)
	m.selectItem(m.itemAt(line), true)
}

func (m *model) openLine(line int) {
	if !m.isPaged() {
		return
	}
	line = min(max(line, 1), max(m.book.Lines.Len(), 1))
	index := m.book.PageAt(line)
	if index < m.pages[0].index || index > m.pages[len(m.pages)-1].index {
		m.moveWindow(index, index+1)
	}
	m.unfoldAround(m.blockAt(line), line)
}

func (m *model) blockAt(line int) *mdparse.Block {
	for _, pg := range m.pages {
		if line < pg.first || line > pg.last {
			continue
		}
		at, _ := slices.BinarySearchFunc(pg.units, line+1, func(u unit, n int) int { return cmp.Compare(u.start, n) })
		if at > 0 {
			return pg.units[at-1].block
		}
	}
	return nil
}

func (m *model) selectedForClipboard() string {
	it := m.current()
	if !m.isSelecting() && it.block != nil && m.view == viewRead {
		if b := it.block; b.Kind == mdparse.KCode && b.End-b.Start > len(b.Code) {
			return m.text(b.Start+1, b.Start+len(b.Code))
		}
	}
	return m.text(m.selected())
}

func (m *model) selectedItems() (first, last int) {
	if !m.isSelecting() {
		return m.cur, m.cur
	}
	start, end := m.selected()
	first, last = m.cur, m.cur
	for first > 0 && m.items[first-1].start >= start {
		first--
	}
	for last < len(m.items)-1 && m.items[last+1].end <= end {
		last++
	}
	return first, last
}

func (m *model) selected() (start, end int) {
	it := m.current()
	start, end = it.start, it.end
	if m.isSelecting() {
		start, end = min(start, m.selection.start), max(end, m.selection.end)
	}
	return start, end
}

func (m *model) text(start, end int) string {
	if start < 1 || end > m.book.Lines.Len() || start > end {
		return ""
	}
	return m.book.Lines.Join(start-1, end)
}
