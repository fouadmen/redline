package tui

import "redline/internal/mdparse"

type chore struct {
	book *mdparse.Book
	do   cmd
}

func (m *model) whenQuiet(book *mdparse.Book, do cmd) {
	m.chores = append(m.chores, chore{book, do})
}

func (m *model) nextChore() cmd {
	for len(m.chores) > 0 {
		next := m.chores[0]
		m.chores = m.chores[1:]
		if next.book == nil || next.book == m.book {
			return next.do
		}
	}
	m.chores = nil
	return nil
}
