package tui

import (
	"slices"
	"strings"

	"redline/internal/review"
)

const headRows, footRows = 2, 1

func (m *model) arrange() {
	const railMin, gap = 20, 3
	left := m.dockW()
	m.page, m.rail, m.margin = left, -1, 0
	if railW := min(max((m.w-left)/8, railMin), 32); m.view == viewRead && len(m.sections) > 2 && m.w-left-1-railW-gap >= minProse+12 {
		m.rail, m.railW = left+1, railW
		m.page = m.rail + m.railW + gap
	}
	available := m.w - m.page
	gutter := min(max(available/16, 3), 6)
	measure := proseWidth(available) * 100 / m.look.percent()
	m.room = max(min(available-2*gutter, measure), 1)
	m.col = max(left+(m.w-left-m.room)/2, m.page+gutter)
	if m.view != viewRead {
		return
	}
	if right := m.w - m.col - m.room - 3; right >= 34 {
		m.margin = min(right, 48)
	}
}

func (m *model) newRenderer() *renderer {
	wide := m.w - m.page - 6
	return &renderer{doc: m.doc, t: m.t, room: m.room, wide: max(wide, m.room), query: strings.ToLower(m.query), links: &m.links, cache: m.cache}
}

func (m *model) reflowSelection() {
	anchor := m.selectionAnchor
	m.layout()
	m.selectionAnchor = anchor
}

func (m *model) layout() {
	if m.doc == nil {
		return
	}
	old := m.current()
	screenRow := 0
	if old != nil {
		screenRow = old.off - m.top
	}
	m.arrange()
	r := m.newRenderer()
	var units []unit
	switch m.view {
	case viewSource:
		units = r.source()
	case viewDiff:
		units = r.diff(m.hunks)
	default:
		units = r.units()
	}
	if len(units) == 0 {
		l := text("This file is empty.", style{fg: m.t.note, attr: italic})
		units = []unit{{start: 1, end: 1, block: -1, lines: []line{l}, w: l.w}}
	}

	last := func(at int) int {
		i, _ := slices.BinarySearchFunc(units, at+1, func(u unit, n int) int { return u.start - n })
		return max(i-1, 0)
	}
	with := map[int][]*review.Comment{}
	for _, c := range m.rev.Comments {
		if !c.Resolved || !m.hideResolved {
			at := last(c.End)
			with[at] = append(with[at], c)
		}
	}
	if !m.hideLint {
		for _, f := range m.lint {
			u := &units[last(f.Line)]
			u.lines = slices.Clip(u.lines)
			u.lines = append(u.lines, r.wrapper().wrap([]span{{"⚠ " + f.Msg, style{fg: m.t.amber, attr: italic}}}, fixed(r.room))...)
		}
	}

	items := make([]item, 0, len(units)+len(m.rev.Comments))
	row, noteRow := 0, 0
	if m.h >= 16 {
		row = 1
	}
	hunk := 0
	for i, u := range units {
		it := item{unit: u}
		if p := m.pictures[u.block]; p != nil && m.view == viewRead && m.cellRatio > 0 && m.col+m.room <= m.w-2 && m.bodyHeight() > 1 {
			m.reservePicture(&it, p)
		}
		if u.w > m.room || u.centered {
			it.x = (m.room - u.w) / 2
		}
		if u.w > m.room {
			it.x = max(min(it.x, m.w-3-u.w-m.col), m.page+3-m.col)
			row = max(row, noteRow-u.gap)
		}
		if m.view != viewDiff {
			for hunk < len(m.hunks) && m.hunks[hunk].End < u.start && m.hunks[hunk].Start < u.start {
				hunk++
			}
			it.changed = hunk < len(m.hunks) && m.hunks[hunk].Touches(u.start, u.end)
		}
		if i > 0 {
			row += u.gap
		}
		it.off = row
		row += len(it.lines)
		items = append(items, it)
		for _, c := range with[i] {
			w := r.wrapper()
			n := item{comment: c, unit: unit{start: c.Start, end: c.End, block: -1}}
			if m.margin > 0 && it.x+u.w <= m.room {
				n.side, n.x = true, m.room+3
				n.lines = m.card(r, w, c, m.margin-2)
				n.off = max(it.off, noteRow)
				noteRow = n.off + len(n.lines) + 1
			} else {
				n.x = 2
				n.lines = m.card(r, w, c, min(m.room, 74)-4)
				n.off = row
				row += len(n.lines)
			}
			n.plain = w.plain.String()
			items = append(items, n)
		}
	}
	m.items = items
	m.marks, m.maxBottomThroughItem = m.marks[:0], m.maxBottomThroughItem[:0]
	maxBottom := 0
	for i := range items {
		it := &items[i]
		maxBottom = max(maxBottom, it.off+len(it.lines))
		m.maxBottomThroughItem = append(m.maxBottomThroughItem, maxBottom)
		if it.changed || it.comment != nil && !it.comment.Resolved {
			m.marks = append(m.marks, i)
		}
	}
	m.total = max(row, noteRow-1)
	m.selectionAnchor = noSelection
	if old != nil {
		m.cur = m.find(old)
		if screenRow < 0 && -screenRow < len(old.lines) {
			screenRow = screenRow * len(m.items[m.cur].lines) / max(len(old.lines), 1)
		}
		top := m.items[m.cur].off - screenRow
		m.from += float64(top - m.top)
		m.top = top
	}
	m.cur = min(max(m.cur, 0), len(m.items)-1)
	m.clamp()
}
