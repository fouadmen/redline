package tui

import (
	"fmt"
	"strings"

	"redline/internal/mdparse"
)

type slide struct{ first, last int }

type slideshow struct {
	slides []slide
	at     int
	top    int
	lines  []line
	w      int
}

func (m *model) eachBlock(do func(b *mdparse.Block)) {
	for page := range m.book.PageCount() {
		blocks := m.book.Pages(page, page+1).Blocks
		for i := range blocks {
			do(&blocks[i])
		}
	}
}

func isSlideRule(b *mdparse.Block) bool { return b.Kind == mdparse.KRule && len(b.Path) == 0 }

func (m *model) findSlides() []slide {
	splitsAtRules := false
	m.eachBlock(func(b *mdparse.Block) { splitsAtRules = splitsAtRules || isSlideRule(b) })
	var slides []slide
	open := slide{}
	endSlide := func() {
		if open.first > 0 {
			slides = append(slides, open)
		}
		open = slide{}
	}
	m.eachBlock(func(b *mdparse.Block) {
		if splitsAtRules && isSlideRule(b) {
			endSlide()
			return
		}
		if !splitsAtRules && isSectionHeading(b) && b.Level <= 2 {
			endSlide()
		}
		if !isContent(b) {
			return
		}
		if open.first == 0 {
			open.first = b.Start
		}
		open.last = b.End
	})
	endSlide()
	return slides
}

func isContent(b *mdparse.Block) bool {
	switch b.Kind {
	case mdparse.KHidden, mdparse.KFrontMatter, mdparse.KModule, mdparse.KRefDef:
		return false
	}
	return true
}

func (m *model) blocksOf(s slide) []mdparse.Block {
	doc := m.book.Pages(m.book.PageAt(s.first), m.book.PageAt(s.last)+1)
	var blocks []mdparse.Block
	for _, b := range doc.Blocks {
		if b.Start >= s.first && b.End <= s.last {
			blocks = append(blocks, b)
		}
	}
	return blocks
}

func (m *model) present() {
	slides := m.findSlides()
	if len(slides) == 0 {
		m.say("There is nothing to show.")
		return
	}
	m.slides = &slideshow{slides: slides}
	here := m.current().start
	for i, s := range slides {
		if here >= s.first {
			m.slides.at = i
		}
	}
}

func (s *slideshow) move(by int) {
	s.at, s.top, s.lines = min(max(s.at+by, 0), len(s.slides)-1), 0, nil
}

func (m *model) slideKey(k string) cmd {
	s := m.slides
	hidden := len(s.lines) - m.slideRows()
	switch k {
	case "space", "l", "right", "n", "enter", "pgdown":
		if s.top < hidden {
			s.top += m.slideRows() - 1
			break
		}
		s.move(1)
	case "h", "left", "p", "backspace", "pgup":
		s.move(-1)
	case "j", "down":
		s.top++
	case "k", "up":
		s.top--
	case "g", "home":
		s.move(-len(s.slides))
	case "G", "end":
		s.move(len(s.slides))
	default:
		m.slides = nil
		if line := s.slides[s.at].first; m.sectionAt(line) != m.sectionAt(m.current().start) {
			m.gotoLine(line)
		}
	}
	s.top = max(min(s.top, hidden), 0)
	return nil
}

func (m *model) slideRows() int { return max(m.h-4, 1) }

func (m *model) paintSlides() {
	s, t := m.slides, m.t
	room := max(min(m.w-8, maxProse), minRoom)
	if s.lines == nil || s.w != m.w {
		r := &renderer{book: m.book, t: t, room: room, wide: max(m.w-8, room), links: &m.links, opens: true}
		s.w, s.lines = m.w, r.drawBlocks(m.blocksOf(s.slides[s.at]))
		if len(s.lines) == 0 {
			s.lines = []line{{}}
		}
	}
	rows := m.slideRows()
	y := 1 + max((rows-len(s.lines))/2, 0)
	for i := range min(rows, len(s.lines)-s.top) {
		l := s.lines[s.top+i]
		x := (m.w - max(min(l.w, m.w), room)) / 2
		m.scr.put(x, y+i, l, m.w)
	}
	done := m.w * (s.at + 1) / len(s.slides)
	m.scr.put(0, m.h-2, blend(strings.Repeat("─", done), t.gold.mix(t.ground, 0.35), t.leaf, style{}), m.w)
	m.scr.put(1, m.h-1, m.hintLine([]hint{{"space", "next"}, {"h", "previous"}, {"esc", "back"}}), m.w)
	at := text(fmt.Sprintf("%d of %d", s.at+1, len(s.slides)), style{fg: t.muted})
	m.scr.put(m.w-at.w-1, m.h-1, at, m.w)
}
