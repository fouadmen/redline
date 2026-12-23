package tui

import (
	"maps"
	"strings"

	"redline/internal/mdparse"
)

type folds struct {
	changed        map[string]bool
	sectionsClosed bool
}

const boxSlugMark = "+"

func (f folds) isClosed(slug string, closedAtFirst bool) bool {
	if closed, chosen := f.changed[slug]; chosen {
		return closed
	}
	return closedAtFirst
}

func (f folds) isHeadingClosed(slug string, level int8) bool {
	return f.isClosed(slug, f.sectionsClosed && level > 1)
}

func (f folds) anyHeadings() bool { return f.sectionsClosed || len(f.changed) > 0 }

func (m *model) setFold(slug string, closed bool) {
	if m.folds.changed == nil {
		m.folds.changed = map[string]bool{}
	}
	m.folds.changed[slug] = closed
}

func (m *model) foldAt(it *item) (slug string, closed, ok bool) {
	if it.block == nil || m.view != viewRead {
		return "", false, false
	}
	if isSectionHeading(it.block) {
		return it.block.Slug, m.folds.isHeadingClosed(it.block.Slug, it.block.Level), true
	}
	slug, closedAtFirst, ok := foldOf(it.block)
	return slug, m.folds.isClosed(slug, closedAtFirst), ok && it.row == 0
}

func (m *model) toggleFold(it *item) bool {
	slug, closed, ok := m.foldAt(it)
	if ok {
		m.setFold(slug, !closed)
		m.outdateLines(it.start, m.endOfSection(it.start))
		m.layout()
	}
	return ok
}

func (m *model) endOfSection(line int) int {
	at := m.book.SectionAt(line)
	if at < 0 {
		return line
	}
	next := at + 1
	for next < len(m.book.Sections) && m.book.Sections[next].Level > m.book.Sections[at].Level {
		next++
	}
	return m.book.SectionEnd(next - 1)
}

func (m *model) toggleAllHeadings() {
	reopened := false
	for slug, closed := range m.folds.changed {
		reopened = reopened || !closed && !strings.HasPrefix(slug, boxSlugMark)
	}
	m.folds.sectionsClosed = !m.folds.sectionsClosed || reopened
	maps.DeleteFunc(m.folds.changed, func(slug string, _ bool) bool { return !strings.HasPrefix(slug, boxSlugMark) })
	m.outdateLines(1, m.book.Lines.Len())
	m.layout()
	if m.folds.sectionsClosed {
		m.say("Sections folded. Enter opens one, Z opens all.")
		return
	}
	m.say("Sections open.")
}

func (m *model) unfoldAround(b *mdparse.Block, line int) {
	if m.view != viewRead {
		return
	}
	changed := false
	open := func(slug string, isClosed bool) {
		if isClosed {
			m.setFold(slug, false)
			changed = true
		}
	}
	if b != nil {
		for _, c := range b.Path {
			if c.Kind == mdparse.CFold {
				open(c.Box.Slug, m.folds.isClosed(c.Box.Slug, c.Box.Closed))
			}
		}
	}
	if m.folds.anyHeadings() {
		level := int8(7)
		for i := m.book.SectionAt(line - 1); i >= 0 && level > 1; i-- {
			s := &m.book.Sections[i]
			if s.IsIntro || s.Level >= level {
				continue
			}
			level = s.Level
			slug := m.book.SlugOf(i)
			open(slug, m.folds.isHeadingClosed(slug, level))
		}
	}
	if changed {
		m.outdateLines(1, m.book.Lines.Len())
		m.layout()
	}
}
