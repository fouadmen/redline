package tui

import "redline/internal/mdparse"

func (m *model) setFold(slug string, closed bool) {
	if m.folds == nil {
		m.folds = folds{}
	}
	m.folds[slug] = closed
}

func (m *model) foldAt(it *item) (slug string, closed, ok bool) {
	if it.block == noBlock || m.view != viewRead {
		return "", false, false
	}
	b := &m.doc.Blocks[it.block]
	if b.Kind == mdparse.KHeading && len(b.Path) == 0 {
		return b.Slug, m.folds.isClosed(b.Slug, false), true
	}
	slug, closedAtFirst, ok := foldOf(b)
	return slug, m.folds.isClosed(slug, closedAtFirst), ok && it.row == 0
}

func (m *model) toggleFold(it *item) bool {
	slug, closed, ok := m.foldAt(it)
	if ok {
		m.setFold(slug, !closed)
		m.layout()
	}
	return ok
}

func (m *model) toggleAllHeadings() {
	anyOpen := false
	headings := m.doc.Headings()
	for _, i := range headings {
		b := &m.doc.Blocks[i]
		anyOpen = anyOpen || b.Level > 1 && !m.folds.isClosed(b.Slug, false)
	}
	for _, i := range headings {
		if b := &m.doc.Blocks[i]; b.Level > 1 {
			m.setFold(b.Slug, anyOpen)
		}
	}
	m.layout()
	if anyOpen {
		m.say("Sections folded. Enter opens one, Z opens all.")
		return
	}
	m.say("Sections open.")
}

func (m *model) unfoldAround(block int) {
	if block == noBlock || m.view != viewRead {
		return
	}
	changed := false
	open := func(slug string, closedAtFirst bool) {
		if m.folds.isClosed(slug, closedAtFirst) {
			m.setFold(slug, false)
			changed = true
		}
	}
	for _, c := range m.doc.Blocks[block].Path {
		if c.Kind == mdparse.CFold {
			open(c.Box.Slug, c.Box.Closed)
		}
	}
	level := int8(7)
	for i := block - 1; i >= 0 && level > 1; i-- {
		if b := &m.doc.Blocks[i]; b.Kind == mdparse.KHeading && len(b.Path) == 0 && b.Level < level {
			level = b.Level
			open(b.Slug, false)
		}
	}
	if changed {
		m.layout()
	}
}
