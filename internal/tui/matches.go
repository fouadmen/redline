package tui

import (
	"runtime"
	"slices"
	"strings"

	"redline/internal/mdparse"
	"redline/internal/review"
)

type match struct {
	page, unit int
	comment    *review.Comment
}

type matchCounts struct {
	query    string
	book     *mdparse.Book
	view     viewMode
	perPage  []int32
	complete bool
	jump     int
}

func (r *renderer) wordsIn(u *unit) string {
	switch {
	case u.prepared != nil:
		return u.prepared.words
	case u.table != nil:
		return mdparse.PlainText(strings.Join(u.table.rows[u.row], " \n"), r.book.Refs)
	case u.block != nil:
		return r.book.PlainOf(*u.block)
	}
	return r.book.Lines.Join(u.start-1, u.end)
}

func wordsInComment(c *review.Comment) string {
	words := []string{c.ID, c.Severity, c.Body}
	if c.Suggest != nil {
		words = append(words, *c.Suggest)
	}
	for _, reply := range c.Replies {
		words = append(words, reply.Body)
	}
	return strings.Join(words, "\n")
}

func (p *placer) matchesIn(pg *page) []match {
	var found []match
	first, last := p.linesOwned(pg)
	comments := linesWithin(p.comments, first, last, func(c *review.Comment) int { return c.End })
	for i := range pg.units {
		if strings.Contains(strings.ToLower(p.r.wordsIn(&pg.units[i])), p.r.query) {
			found = append(found, match{pg.index, i, nil})
		}
	}
	for _, c := range comments {
		if strings.Contains(strings.ToLower(wordsInComment(c)), p.r.query) {
			at, _ := slices.BinarySearchFunc(pg.units, c.End+1, func(u unit, line int) int { return u.start - line })
			found = append(found, match{pg.index, max(at-1, 0), c})
		}
	}
	slices.SortStableFunc(found, func(a, b match) int { return a.unit - b.unit })
	return found
}

func (m *model) findMatches() {
	m.found = nil
	query := strings.ToLower(m.query)
	if query == "" {
		m.matches = matchCounts{}
		return
	}
	p := m.newPlacer()
	for _, pg := range m.pages {
		m.found = append(m.found, p.matchesIn(pg)...)
	}
	if m.matches.query != query || m.matches.book != m.book || m.matches.view != m.view {
		m.matches = matchCounts{query: query, book: m.book, view: m.view, jump: m.matches.jump}
		m.countMatches(p)
	}
}

func (m *model) countMatches(p *placer) {
	if !m.isPaged() {
		m.matches.perPage, m.matches.complete = []int32{int32(len(m.found))}, true
		return
	}
	pages := m.book.PageCount()
	key := m.measureKey()
	count := func(p *placer, workers int) []int32 {
		counts := make([]int32, pages)
		inParallelWith(workers, pages, func(i int) {
			pg := p.r.openPage(i)
			p.r.measurePage(pg, key)
			counts[i] = int32(len(p.matchesIn(pg)))
			pg.recycle()
		})
		return counts
	}
	if pages <= mostPagesInstantly {
		m.matches.perPage, m.matches.complete = count(p, 1), true
		return
	}
	query, book := m.matches.query, m.book
	background := p.forBackground()
	m.jobs = append(m.jobs, func() after {
		counts := count(background, runtime.GOMAXPROCS(0))
		return func(m *model) cmd {
			if m.matches.query != query || m.matches.book != book {
				return nil
			}
			m.matches.perPage, m.matches.complete = counts, true
			if jump := m.matches.jump; jump != 0 {
				m.matches.jump, m.msg = 0, ""
				m.jumpToMatch(jump)
			}
			return nil
		}
	})
}

func (m *model) indexOfMatchHere() int {
	it := m.current()
	return slices.Index(m.found, match{int(it.page), int(it.unitIndex), it.comment})
}

func (m *model) isOnMatch() bool { return m.indexOfMatchHere() >= 0 }

func (m *model) jumpToMatch(dir int) {
	it := m.current()
	page := int(it.page)
	here := m.indexOfMatchHere()
	isPast := func(f match) bool {
		if here >= 0 {
			return (slices.Index(m.found, f)-here)*dir > 0
		}
		return f.page == page && (f.unit-int(it.unitIndex))*dir > 0 || (f.page-page)*dir > 0
	}
	candidates := slices.Clone(m.found)
	if dir < 0 {
		slices.Reverse(candidates)
	}
	for _, f := range candidates {
		if f.page == page && isPast(f) {
			m.goToMatch(f)
			return
		}
	}
	m.jumpToMatchOnAnotherPage(page, dir)
}

func (m *model) jumpToMatchOnAnotherPage(page, dir int) {
	if !m.matches.complete {
		m.matches.jump = dir
		m.say("Searching…")
		return
	}
	pages := len(m.matches.perPage)
	for step := 1; step <= pages; step++ {
		at := page + dir*step
		next := (at%pages + pages) % pages
		if m.matches.perPage[next] == 0 {
			continue
		}
		if m.isPaged() {
			first, _ := m.book.PageLines(next)
			m.openLine(first)
			m.cur = m.itemAt(first)
			m.findMatches()
		}
		onPage := slices.DeleteFunc(slices.Clone(m.found), func(f match) bool { return f.page != next })
		if len(onPage) == 0 {
			break
		}
		target := onPage[0]
		if dir < 0 {
			target = onPage[len(onPage)-1]
		}
		m.goToMatch(target)
		m.sayWhenWrapped(at != next, dir, "match")
		return
	}
	m.say("No match here.")
}

func (m *model) goToMatch(target match) {
	if m.isPaged() {
		u := m.unitOf(target)
		m.unfoldAround(u.block, u.start)
	}
	i := slices.IndexFunc(m.items, func(it item) bool {
		return int(it.page) == target.page && int(it.unitIndex) == target.unit && it.comment == target.comment
	})
	if i >= 0 {
		m.selectItem(i, true)
		m.findMatches()
	}
}

func (m *model) unitOf(target match) *unit {
	for _, pg := range m.pages {
		if pg.index == target.page {
			return &pg.units[target.unit]
		}
	}
	return m.items[0].unit
}

func (m *model) matchPosition() (at, of int) {
	here := m.indexOfMatchHere()
	if !m.matches.complete || len(m.matches.perPage) == 0 {
		return 0, 0
	}
	for i, count := range m.matches.perPage {
		if here >= 0 && i < m.found[here].page {
			at += int(count)
		}
		of += int(count)
	}
	if here >= 0 {
		page := m.found[here].page
		at += here + 1 - slices.IndexFunc(m.found, func(f match) bool { return f.page == page })
	}
	return at, of
}
