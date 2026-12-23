package tui

import (
	"fmt"
	"strings"

	"redline/internal/mdparse"
)

type slide struct{ from, to int }

type slideshow struct {
	slides []slide
	at     int
	top    int
	lines  []line
	w      int
}

func slidesOf(doc *mdparse.Doc) []slide {
	splitsAtRules := false
	for i := range doc.Blocks {
		b := &doc.Blocks[i]
		splitsAtRules = splitsAtRules || b.Kind == mdparse.KRule && len(b.Path) == 0
	}
	var slides []slide
	start := 0
	add := func(to int) {
		if hasContent(doc.Blocks[start:to]) {
			slides = append(slides, slide{start, to})
		}
	}
	for i := range doc.Blocks {
		b := &doc.Blocks[i]
		isRule := b.Kind == mdparse.KRule && len(b.Path) == 0
		startsSection := b.Kind == mdparse.KHeading && b.Level <= 2 && len(b.Path) == 0
		switch {
		case splitsAtRules && isRule:
			add(i)
			start = i + 1
		case !splitsAtRules && startsSection:
			add(i)
			start = i
		}
	}
	add(len(doc.Blocks))
	return slides
}

func hasContent(blocks []mdparse.Block) bool {
	for i := range blocks {
		switch blocks[i].Kind {
		case mdparse.KHidden, mdparse.KFrontMatter, mdparse.KModule, mdparse.KRefDef:
		default:
			return true
		}
	}
	return false
}

func (m *model) present() {
	slides := slidesOf(m.doc)
	if len(slides) == 0 {
		m.say("There is nothing to show.")
		return
	}
	m.slides = &slideshow{slides: slides}
	here := m.current().block
	for i, s := range slides {
		if here >= s.from {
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
		if line := m.doc.Blocks[s.slides[s.at].from].Start; m.sectionAt(line) != m.sectionAt(m.current().start) {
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
		r := &renderer{doc: m.doc, t: t, room: room, wide: max(m.w-8, room), links: &m.links, opens: true}
		s.w, s.lines = m.w, r.drawRange(s.slides[s.at].from, s.slides[s.at].to)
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
