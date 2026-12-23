package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"redline/internal/mdparse"
)

const headRows, footRows = 2, 1

func (m *model) arrange() {
	const railMin, gap = 20, 3
	left := m.dockW()
	m.page, m.rail, m.margin = left, -1, 0
	if railW := min(max((m.w-left)/8, railMin), 32); m.view == viewRead && len(m.book.Sections) > 2 && m.w-left-1-railW-gap >= minProse+12 {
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
	return &renderer{
		book: m.book, t: m.t, room: m.room, wide: max(wide, m.room), query: strings.ToLower(m.query),
		links: &m.links, folds: m.folds, listingAt: m.isInsideListing,
	}
}

func (m *model) reflowSelection() {
	selection := m.selection
	m.layout()
	m.selection = selection
}

func (m *model) layout() {
	if m.book == nil {
		return
	}
	var before item
	hadItems := m.current() != nil
	if hadItems {
		before = *m.current()
	}
	screenRow := before.off - m.top
	m.arrange()
	m.selection = nothingSelected
	if !m.isPaged() {
		m.showDiff()
	} else {
		m.reopenPages(&before)
	}
	if hadItems {
		m.keepOnScreenRow(&before, screenRow)
	}
	m.cur = min(max(m.cur, 0), len(m.items)-1)
	m.clamp()
	m.findMatches()
}

func (m *model) reopenPages(around *item) {
	wasPaged := len(m.pages) > 0 && m.pages[0].measured.book == m.book
	from, to := 0, 1
	if wasPaged {
		from, to = m.pages[0].index, m.pages[len(m.pages)-1].index+1
	} else if around.unit != nil {
		from = m.book.PageAt(around.start)
		to = from + 1
	}
	m.openPages(from, to)
	m.placePages()
}

func (m *model) keepOnScreenRow(before *item, screenRow int) {
	m.cur = m.find(before)
	if screenRow < 0 && -screenRow < before.height() {
		screenRow = screenRow * m.items[m.cur].height() / max(before.height(), 1)
	}
	top := m.items[m.cur].off - screenRow
	m.from += float64(top - m.top)
	m.top = top
}

func (m *model) itemAt(line int) int {
	at, _ := slices.BinarySearchFunc(m.items, line+1, func(it item, n int) int { return cmp.Compare(it.start, n) })
	for at--; at > 0 && m.items[at].comment != nil; {
		at--
	}
	return max(at, 0)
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
		return m.warningsOf(it)[row-it.rows]
	}
}

func (m *model) warningsOf(it *item) []line {
	for _, pg := range m.pages {
		if pg.index == int(it.page) {
			return pg.warnings[int(it.unitIndex)]
		}
	}
	return nil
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
		lines = append(slices.Clip(lines), m.warningsOf(it)...)
	}
	if m.drawn == nil || len(m.drawn) >= mostItemsKeptDrawn {
		m.drawn = map[int][]line{}
	}
	m.drawn[index] = lines
	return lines
}

func (m *model) isInsideListing(line int) bool {
	for _, pg := range m.pages {
		if line < pg.first || line > pg.last {
			continue
		}
		at, _ := slices.BinarySearchFunc(pg.blocks, line+1, func(b mdparse.Block, n int) int { return cmp.Compare(b.Start, n) })
		if at > 0 {
			b := &pg.blocks[at-1]
			return b.Kind == mdparse.KCode && line > b.Start && line < b.End
		}
	}
	return false
}

func (m *model) findingCount() string {
	if len(m.lint) >= mostFindingsShown {
		return fmt.Sprintf("%d+", mostFindingsShown)
	}
	return fmt.Sprint(len(m.lint))
}
