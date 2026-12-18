package tui

import "strings"

func (m *model) find(old *item) int {
	at := 0
	for i, it := range m.items {
		if old.comment != nil && it.comment != nil && it.comment.ID == old.comment.ID {
			return i
		}
		if it.comment == nil && it.start <= old.start {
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
	m.top = max(min(m.top, m.total+1-m.bodyHeight()), 0)
	m.settle()
}

func (m *model) show(i int) {
	it, h := m.items[i], m.bodyHeight()
	if bottom := it.off + len(it.lines); bottom > m.top+h {
		m.top = bottom - h
	}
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
	bottom := it.off + len(it.lines)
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
	for m.cur < len(m.items)-1 && m.items[m.cur].off+len(m.items[m.cur].lines) <= m.top {
		m.cur++
	}
	for m.cur > 0 && m.items[m.cur].off >= m.top+h {
		m.cur--
	}
}

func (m *model) jump(dir int, what string, match func(*item) bool) {
	n := len(m.items)
	for k := 1; k <= n; k++ {
		i := ((m.cur+dir*k)%n + n) % n
		if match(&m.items[i]) {
			wrapped := dir > 0 && i <= m.cur || dir < 0 && i >= m.cur
			m.selectItem(i, true)
			if wrapped {
				m.say("Back around to the %s %s.", map[int]string{1: "first", -1: "last"}[dir], what)
			}
			return
		}
	}
	m.say("No %s here.", what)
}

func (m *model) gotoLine(line int) {
	at := 0
	for i, it := range m.items {
		if it.comment == nil && it.start <= line {
			at = i
		}
	}
	m.selectItem(at, true)
}

func (m *model) selectedItems() (int, int) {
	if m.selectionAnchor == noSelection {
		return m.cur, m.cur
	}
	return min(m.cur, m.selectionAnchor), max(m.cur, m.selectionAnchor)
}

func (m *model) selected() (start, end int) {
	a, b := m.selectedItems()
	start, end = len(m.doc.Lines)+1, 0
	for _, it := range m.items[a : b+1] {
		start, end = min(start, it.start), max(end, it.end)
	}
	return start, end
}

func (m *model) text(start, end int) string {
	if start < 1 || end > len(m.doc.Lines) || start > end {
		return ""
	}
	return strings.Join(m.doc.Lines[start-1:end], "\n")
}
