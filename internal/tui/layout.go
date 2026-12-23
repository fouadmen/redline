package tui

import (
	"slices"
	"strings"

	"redline/internal/mdparse"
	"redline/internal/review"
)

const headRows, footRows = 2, 1

type item struct {
	*unit
	comment              *review.Comment
	off                  int
	x                    int
	unitIndex            int32
	blockAbove           int32
	imageCols, imageRows int16
	warningRows          int16
	gap                  int8
	changed              bool
	side                 bool
}

func (it *item) height() int { return it.rows + int(it.imageRows) + int(it.warningRows) }
func (it *item) bottom() int { return it.off + it.height() }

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
	return &renderer{doc: m.doc, t: m.t, room: m.room, wide: max(wide, m.room), query: strings.ToLower(m.query), links: &m.links,
		folds: m.folds, asText: m.measured.asTextInstead}
}

func (m *model) reflowSelection() {
	anchor := m.selectionAnchor
	m.layout()
	m.selectionAnchor = anchor
}

func (m *model) measureUnits() {
	r := m.newRenderer()
	key := measureKey{doc: m.doc, view: m.view, room: r.room, wide: r.wide, plain: m.t.plain}
	if m.view == viewRead {
		key.asTextInstead = r.drawingsWithQuery()
	}
	if m.view != viewDiff && len(m.units) > 0 && key.equal(m.measured) {
		return
	}
	m.measured = key
	r.asText = key.asTextInstead
	switch m.view {
	case viewSource:
		m.units = r.source()
	case viewDiff:
		m.units = r.diff(m.hunks)
	default:
		m.units = r.units()
	}
	if len(m.units) == 0 {
		l := text("This file is empty.", style{fg: m.t.note, attr: italic})
		m.units = []unit{{start: 1, end: 1, block: noBlock, rows: 1, w: l.w, prepared: &preparedLines{lines: []line{l}}}}
	}
}

func (m *model) lastUnitAt(line int) int {
	i, _ := slices.BinarySearchFunc(m.units, line+1, func(u unit, n int) int { return u.start - n })
	return max(i-1, 0)
}

func (m *model) layout() {
	if m.doc == nil {
		return
	}
	old := m.current()
	var before item
	if old != nil {
		before = *old
	}
	m.arrange()
	m.measureUnits()
	m.drawn = nil
	m.placeItems()
	m.markChangesAndComments()
	m.selectionAnchor = noSelection
	if old != nil {
		m.keepInPlace(&before)
	}
	m.cur = min(max(m.cur, 0), len(m.items)-1)
	m.clamp()
	m.findMatches()
}

func (m *model) keepInPlace(before *item) {
	screenRow := before.off - m.top
	m.cur = m.find(before)
	if screenRow < 0 && -screenRow < before.height() {
		screenRow = screenRow * m.items[m.cur].height() / max(before.height(), 1)
	}
	top := m.items[m.cur].off - screenRow
	m.from += float64(top - m.top)
	m.top = top
}

func (m *model) visibleUnits() []bool {
	visible := make([]bool, len(m.units))
	foldedUnder := int8(0)
	for i := range m.units {
		u := &m.units[i]
		if u.block == noBlock {
			visible[i] = true
			continue
		}
		b := &m.doc.Blocks[u.block]
		isHeading := b.Kind == mdparse.KHeading && len(b.Path) == 0
		if isHeading && b.Level <= foldedUnder {
			foldedUnder = 0
		}
		visible[i] = foldedUnder == 0 && !m.isFolded(u, b)
		if isHeading && foldedUnder == 0 && m.folds.isClosed(b.Slug, false) {
			foldedUnder = b.Level
		}
	}
	return visible
}

func (m *model) isFolded(u *unit, b *mdparse.Block) bool {
	for i, c := range b.Path {
		isOwnTitle := b.Kind == mdparse.KOpen && i == len(b.Path)-1
		if c.Kind == mdparse.CFold && !isOwnTitle && m.folds.isClosed(c.Box.Slug, c.Box.Closed) {
			return true
		}
	}
	return b.Kind == mdparse.KModule && u.row == moduleBody && m.folds.isClosed(b.Slug, true)
}

func (m *model) placeItems() {
	visible := m.visibleUnits()
	lastVisible := func(line int) int {
		i := m.lastUnitAt(line)
		for i > 0 && !visible[i] {
			i--
		}
		return i
	}
	comments := map[int][]*review.Comment{}
	for _, c := range m.rev.Comments {
		if !c.Resolved || !m.hideResolved {
			at := lastVisible(c.End)
			comments[at] = append(comments[at], c)
		}
	}
	m.warnings = map[int][]line{}
	r := m.newRenderer()
	if !m.hideLint {
		for _, f := range m.lint {
			at := lastVisible(f.Line)
			m.warnings[at] = append(m.warnings[at], r.wrap([]span{{"⚠ " + f.Msg, style{fg: m.t.amber, attr: italic}}}, r.room)...)
		}
	}

	m.items = slices.Grow(m.items[:0], len(m.units)+len(m.rev.Comments))
	row, noteRow, hunk := 0, 0, 0
	if m.h >= 16 {
		row = 1
	}
	above := noBlock
	for i := range m.units {
		if !visible[i] {
			continue
		}
		u := &m.units[i]
		it := item{unit: u, unitIndex: int32(i), blockAbove: int32(above), warningRows: int16(len(m.warnings[i]))}
		switch {
		case u.block == noBlock && u.prepared != nil && u.prepared.words == "" && i > 0:
			it.gap = 1
		case u.block != noBlock && above != noBlock && above != u.block:
			it.gap = int8(gapBetween(&m.doc.Blocks[above], &m.doc.Blocks[u.block]))
		}
		above = u.block
		if m.showsPicture(u.block) {
			m.reservePicture(&it, m.pictures[u.block])
		}
		if u.w > m.room || u.centered {
			it.x = (m.room - u.w) / 2
		}
		if u.w > m.room {
			it.x = max(min(it.x, m.w-3-u.w-m.col), m.page+3-m.col)
			row = max(row, noteRow-int(it.gap))
		}
		if m.view != viewDiff {
			for hunk < len(m.hunks) && m.hunks[hunk].End < u.start && m.hunks[hunk].Start < u.start {
				hunk++
			}
			it.changed = hunk < len(m.hunks) && m.hunks[hunk].Touches(u.start, u.end)
		}
		if len(m.items) > 0 {
			row += int(it.gap)
		}
		it.off = row
		row += it.height()
		m.items = append(m.items, it)
		for _, c := range comments[i] {
			row, noteRow = m.placeComment(r, c, &it, i, row, noteRow)
		}
	}
	m.total = max(row, noteRow-1)
}

func (m *model) placeComment(r *renderer, c *review.Comment, beside *item, unitIndex, row, noteRow int) (nextRow, nextNoteRow int) {
	n := item{comment: c, unitIndex: int32(unitIndex), blockAbove: noBlock, unit: &unit{start: c.Start, end: c.End, block: noBlock}}
	var lines []line
	if n.side = m.margin > 0 && beside.x+beside.w <= m.room; n.side {
		n.x, n.off = m.room+3, max(beside.off, noteRow)
		lines = m.card(r, c, m.margin-2)
		noteRow = n.off + len(lines) + 1
	} else {
		n.x, n.off = 2, row
		lines = m.card(r, c, min(m.room, 74)-4)
		row += len(lines)
	}
	n.rows, n.w, n.prepared = len(lines), widest(lines), &preparedLines{lines: lines}
	m.items = append(m.items, n)
	return row, noteRow
}

func (m *model) markChangesAndComments() {
	m.marks, m.maxBottomThroughItem = m.marks[:0], m.maxBottomThroughItem[:0]
	maxBottom := 0
	for i := range m.items {
		it := &m.items[i]
		maxBottom = max(maxBottom, it.bottom())
		m.maxBottomThroughItem = append(m.maxBottomThroughItem, maxBottom)
		if it.changed || it.comment != nil && !it.comment.Resolved {
			m.marks = append(m.marks, i)
		}
	}
}

const mostItemsKeptDrawn = 512

func (m *model) linesAt(index int) func(row int) line {
	it := &m.items[index]
	if it.long == nil {
		lines := m.linesOf(index)
		return func(row int) line { return lines[row] }
	}
	return func(row int) line {
		if row < it.rows {
			return m.lineOfListing(it, row)
		}
		return m.warnings[int(it.unitIndex)][row-it.rows]
	}
}

func (m *model) linesOf(index int) []line {
	it := &m.items[index]
	if it.prepared != nil && it.warningRows == 0 {
		return it.prepared.lines
	}
	if lines, ok := m.drawn[index]; ok {
		return lines
	}
	lines := m.newRenderer().draw(it.unit)
	if it.imageRows > 0 {
		lines = append(make([]line, it.imageRows), lines...)
	}
	if it.warningRows > 0 {
		lines = append(slices.Clip(lines), m.warnings[int(it.unitIndex)]...)
	}
	if m.drawn == nil || len(m.drawn) >= mostItemsKeptDrawn {
		m.drawn = map[int][]line{}
	}
	m.drawn[index] = lines
	return lines
}
