package tui

import (
	"slices"
	"strings"

	"redline/internal/mdparse"
	"redline/internal/review"
)

type match struct {
	unitIndex int
	comment   *review.Comment
}

func (m *model) wordsIn(u *unit) string {
	switch {
	case u.prepared != nil:
		return u.prepared.words
	case u.table != nil:
		return mdparse.PlainText(strings.Join(u.table.rows[u.row], " \n"), m.doc.Refs)
	case u.block != noBlock:
		return m.doc.PlainOf(m.doc.Blocks[u.block])
	}
	return m.text(u.start, u.end)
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

func (m *model) findMatches() {
	m.found = nil
	query := strings.ToLower(m.query)
	if query == "" {
		return
	}
	const unitsPerChunk = 1024
	hits := make([][]match, (len(m.units)+unitsPerChunk-1)/unitsPerChunk)
	inParallel(len(hits), func(chunk int) {
		for i := chunk * unitsPerChunk; i < min((chunk+1)*unitsPerChunk, len(m.units)); i++ {
			if strings.Contains(strings.ToLower(m.wordsIn(&m.units[i])), query) {
				hits[chunk] = append(hits[chunk], match{unitIndex: i})
			}
		}
	})
	m.found = slices.Concat(hits...)
	for i := range m.items {
		if c := m.items[i].comment; c != nil && strings.Contains(strings.ToLower(wordsInComment(c)), query) {
			m.found = append(m.found, match{int(m.items[i].unitIndex), c})
		}
	}
	slices.SortStableFunc(m.found, func(a, b match) int { return a.unitIndex - b.unitIndex })
}

func (m *model) matchHere() match {
	it := m.current()
	return match{int(it.unitIndex), it.comment}
}

func (m *model) isOnMatch() bool { return slices.Contains(m.found, m.matchHere()) }

func (m *model) jumpToMatch(dir int) {
	if len(m.found) == 0 {
		m.say("No match here.")
		return
	}
	here := m.matchHere()
	next, onMatch := slices.BinarySearchFunc(m.found, here, func(a, b match) int { return a.unitIndex - b.unitIndex })
	if at := slices.Index(m.found, here); at >= 0 {
		next, onMatch = at, true
	}
	switch {
	case dir < 0:
		next--
	case onMatch:
		next++
	}
	switch {
	case next < 0:
		next = len(m.found) - 1
		m.say("Back around to the last match.")
	case next >= len(m.found):
		next = 0
		m.say("Back around to the first match.")
	}
	m.goToMatch(m.found[next])
}

func (m *model) goToMatch(target match) {
	m.unfoldAround(m.units[target.unitIndex].block)
	i := slices.IndexFunc(m.items, func(it item) bool { return int(it.unitIndex) == target.unitIndex && it.comment == target.comment })
	if i >= 0 {
		m.selectItem(i, true)
	}
}

func (m *model) matchPosition() (at, of int) {
	return slices.Index(m.found, m.matchHere()) + 1, len(m.found)
}
