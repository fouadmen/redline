package tui

import (
	"slices"
	"strings"
	"sync"

	"redline/internal/mdparse"
)

type page struct {
	index       int
	first, last int
	blocks      []mdparse.Block
	units       []unit
	spareUnits  []unit
	measured    measureKey
	items       []item
	rows        int
	warnings    map[int][]line
	hasPictures bool
}

type measureKey struct {
	book           *mdparse.Book
	view           viewMode
	room, wide     int
	plain          bool
	queryInDrawing string
}

const (
	guessedRowsPerLine = 1
	mostPagesInstantly = 16
)

type pageHeights struct {
	key         measureKey
	rows        []int32
	exact       []bool
	hasPictures []bool
	pictures    pictureRoom
	version     int
}

func (h *pageHeights) reset(key measureKey) {
	pages := key.book.PageCount()
	keepsGuesses := h.key.book == key.book && h.key.view == key.view
	old := h.rows
	h.key, h.rows, h.exact, h.hasPictures = key, make([]int32, pages), make([]bool, pages), make([]bool, pages)
	h.version++
	for i := range h.rows {
		first, last := key.book.PageLines(i)
		h.rows[i] = int32((last - first + 1) * guessedRowsPerLine)
		if keepsGuesses {
			h.rows[i] = old[i]
		}
	}
}

func (h *pageHeights) before(page int) int {
	total := 0
	for _, rows := range h.rows[:page] {
		total += int(rows)
	}
	return total
}

func (h *pageHeights) at(row int) (page, rowInPage int) {
	for i, rows := range h.rows {
		if row < int(rows) {
			return i, max(row, 0)
		}
		row -= int(rows)
	}
	last := len(h.rows) - 1
	return last, row + int(h.rows[last])
}

func (h *pageHeights) outdate(from, to int) {
	for i := max(from, 0); i <= min(to, len(h.exact)-1); i++ {
		h.exact[i] = false
	}
	h.version++
}

func (h *pageHeights) refitPictures(room pictureRoom) {
	if h.pictures == room {
		return
	}
	h.pictures = room
	h.version++
	for i, has := range h.hasPictures {
		h.exact[i] = h.exact[i] && !has
	}
}

func (h *pageHeights) learn(p measuredPage) {
	h.rows[p.index], h.hasPictures[p.index], h.exact[p.index] = p.rows, p.hasPictures, true
}

type measuredPage struct {
	index       int
	rows        int32
	hasPictures bool
}

func (p *page) heights() measuredPage { return measuredPage{p.index, int32(p.rows), p.hasPictures} }

func (m *model) outdateLines(from, to int) {
	if m.book != nil && len(m.heights.rows) > 0 {
		m.heights.outdate(m.book.PageAt(from), m.book.PageAt(to))
	}
}

func (m *model) isPaged() bool { return m.view != viewDiff }

func (m *model) rowsAbove() int {
	if m.h >= 16 {
		return 1
	}
	return 0
}

func (m *model) measureKey() measureKey {
	r := m.newRenderer()
	return measureKey{book: m.book, view: m.view, room: r.room, wide: r.wide, plain: m.t.plain}
}

func (r *renderer) measurePage(p *page, key measureKey) {
	if key.view == viewRead {
		key.queryInDrawing = r.queryInDrawings(p.blocks)
	}
	if p.units != nil && p.measured == key {
		return
	}
	p.measured = key
	if key.view == viewSource {
		p.units = r.sourceUnits(p.first, p.last)
		return
	}
	p.units, p.spareUnits = r.unitsOf(p.spareUnits, p.blocks, p.index == 0), nil
	if len(p.units) == 0 && r.book.PageCount() == 1 {
		p.units = []unit{*r.emptyUnit("This file is empty.")}
	}
}

var sparePages = sync.Pool{New: func() any { return new(page) }}

func (p *page) recycle() {
	mdparse.Recycle(p.blocks)
	clear(p.units)
	clear(p.items)
	*p = page{spareUnits: p.units[:0], items: p.items[:0]}
	sparePages.Put(p)
}

func (r *renderer) openPage(index int) *page {
	p := sparePages.Get().(*page)
	p.index = index
	p.first, p.last = r.book.PageLines(index)
	p.blocks = r.book.Pages(index, index+1).Blocks
	return p
}

func (m *model) openPages(from, to int) {
	kept := m.pages
	m.pages = make([]*page, 0, to-from)
	for index := from; index < to; index++ {
		at := slices.IndexFunc(kept, func(p *page) bool { return p.index == index && p.measured.book == m.book })
		if at >= 0 {
			m.pages = append(m.pages, kept[at])
			continue
		}
		m.pages = append(m.pages, m.newRenderer().openPage(index))
	}
}

func (m *model) pagesNeeded() (from, to int) {
	height := m.bodyHeight()
	from, _ = m.heights.at(m.top - m.rowsAbove() - height)
	to, _ = m.heights.at(m.top - m.rowsAbove() + 2*height)
	return from, to + 1
}

func (m *model) loadPagesAroundTop() {
	const mostTries, spare = 12, 2
	for range mostTries {
		from, to := m.pagesNeeded()
		first, last := m.pages[0].index, m.pages[len(m.pages)-1].index+1
		if from >= first && to <= last && last-first <= to-from+spare {
			return
		}
		m.moveWindow(from, to)
	}
}

func (m *model) moveWindow(from, to int) {
	var before item
	if it := m.current(); it != nil {
		before = *it
	}
	anchor, rowInAnchor := m.heights.at(m.top - m.rowsAbove())
	distance := float64(m.top) - m.from
	m.openPages(from, to)
	m.placePages()
	m.top = m.rowsAbove() + m.heights.before(anchor) + rowInAnchor
	m.from = float64(m.top) - distance
	m.cur = m.find(&before)
}

func (m *model) placePages() {
	key := m.measureKey()
	if m.heights.key != key {
		m.heights.reset(key)
	}
	m.heights.refitPictures(m.pictureRoom())
	p := m.newPlacer()
	m.items, m.drawn = m.items[:0], nil
	for _, pg := range m.pages {
		p.r.measurePage(pg, key)
		p.place(pg)
		m.heights.learn(pg.heights())
	}
	for _, pg := range m.pages {
		start := m.rowsAbove() + m.heights.before(pg.index)
		for _, it := range pg.items {
			it.off += start
			m.items = append(m.items, it)
		}
		pg.items = nil
	}
	m.finishItems()
	m.total = m.rowsAbove() + m.heights.before(len(m.heights.rows))
	m.measureOtherPictures()
	m.forgetDistantPictures()
	m.measureElsewhere()
}

func (m *model) finishItems() {
	if len(m.items) == 0 {
		m.items = append(m.items, item{unit: m.newRenderer().emptyUnit("Nothing to show here.")})
	}
	m.lowestThroughItem = m.lowestThroughItem[:0]
	lowest := 0
	for i := range m.items {
		lowest = max(lowest, m.items[i].bottom())
		m.lowestThroughItem = append(m.lowestThroughItem, int32(lowest-m.items[0].off))
	}
}

func (r *renderer) emptyUnit(message string) *unit {
	l := text(message, style{fg: r.t.note, attr: italic})
	return &unit{start: 1, end: 1, rows: 1, w: l.w, prepared: &preparedLines{lines: []line{l}}}
}

func (m *model) measureElsewhere() {
	if m.measuring == m.book || !m.isPaged() || !slices.Contains(m.heights.exact, false) {
		return
	}
	var todo []int
	for i, exact := range m.heights.exact {
		if !exact {
			todo = append(todo, i)
		}
	}
	book, key, version := m.book, m.heights.key, m.heights.version
	m.measuring = book
	p := m.newPlacer().forBackground()
	m.whenQuiet(book, func() after {
		measured := make([]measuredPage, len(todo))
		for i := range todo {
			pg := p.r.openPage(todo[i])
			p.r.measurePage(pg, key)
			p.place(pg)
			measured[i] = pg.heights()
			pg.recycle()
		}
		return func(m *model) cmd {
			if m.measuring == book {
				m.measuring = nil
			}
			if m.heights.key == key && m.heights.version == version {
				m.applyHeights(measured)
			}
			m.measureElsewhere()
			return nil
		}
	})
}

func (m *model) applyHeights(measured []measuredPage) {
	first := m.pages[0].index
	startBefore := m.heights.before(first)
	for _, page := range measured {
		if !m.heights.exact[page.index] {
			m.heights.learn(page)
		}
	}
	shift := m.heights.before(first) - startBefore
	for i := range m.items {
		m.items[i].off += shift
	}
	m.top += shift
	m.from += float64(shift)
	m.total = m.rowsAbove() + m.heights.before(len(m.heights.rows))
}

func (m *model) rowOfLine(line int) int {
	index := m.book.PageAt(line)
	if index >= m.pages[0].index && index <= m.pages[len(m.pages)-1].index {
		return m.items[m.itemAt(line)].off
	}
	first, last := m.book.PageLines(index)
	rows := int(m.heights.rows[index])
	return m.rowsAbove() + m.heights.before(index) + (line-first)*rows/max(last-first+1, 1)
}

func (m *model) showDiff() {
	r := m.newRenderer()
	pg := &page{units: r.diff(m.hunks), last: m.book.Lines.Len()}
	if len(pg.units) == 0 {
		pg.units = []unit{*r.emptyUnit("This file is empty.")}
	}
	p := m.newPlacer()
	p.place(pg)
	m.pages, m.items, m.drawn = []*page{pg}, pg.items, nil
	for i := range m.items {
		m.items[i].off += m.rowsAbove()
	}
	m.finishItems()
	m.total = m.rowsAbove() + pg.rows
}

func (r *renderer) queryInDrawings(blocks []mdparse.Block) string {
	if r.query != "" && slices.ContainsFunc(blocks, func(b mdparse.Block) bool { return (isDrawing(&b) || isFormula(&b)) && r.showsAsText(&b) }) {
		return r.query
	}
	return ""
}

func (r *renderer) showsAsText(b *mdparse.Block) bool {
	return r.query != "" && slices.ContainsFunc(b.Code, func(l string) bool { return strings.Contains(strings.ToLower(l), r.query) })
}
