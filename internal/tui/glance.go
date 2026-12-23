package tui

import (
	"os"
	"slices"
	"strings"

	"redline/internal/mdparse"
	"redline/internal/review"
)

type glance struct {
	title string
	lines []line
	top   int
	visit func() cmd
}

const mostBlocksInGlance = 120

func (m *model) glanceAt(links []mdparse.Link) {
	links = slices.DeleteFunc(slices.Clone(links), func(l mdparse.Link) bool { return l.Image })
	switch len(links) {
	case 0:
		m.say("No link here to look at.")
		return
	case 1:
		m.openGlance(links[0])
		return
	}
	var choices []choice
	for _, l := range links {
		choices = append(choices, choice{title: m.linkTitle(l), detail: linkDetail(l), do: func() cmd { m.openGlance(l); return nil }})
	}
	m.pick = newPicker("Look at", choices, 0)
}

func (m *model) openGlance(l mdparse.Link) {
	doc, from, to, title := m.targetOf(l.URL)
	if doc == nil {
		m.say("%s", l.URL)
		return
	}
	r := &renderer{doc: doc, t: m.t, room: m.glanceWidth() - 6, links: &m.links}
	r.wide = r.room
	m.glance = &glance{title: title, lines: r.drawRange(from, to), visit: func() cmd { return m.follow(l.URL) }}
}

func (m *model) glanceWidth() int { return max(min(m.w-6, 88), min(m.w, 24)) }

func (r *renderer) drawRange(from, to int) []line {
	var lines []line
	var units []unit
	for i := from; i < min(to, from+mostBlocksInGlance); i++ {
		units = r.measure(units, i, false)
	}
	for i := range units {
		if i > 0 && units[i].block != units[i-1].block {
			gap := gapBetween(&r.doc.Blocks[units[i-1].block], &r.doc.Blocks[units[i].block])
			lines = append(lines, make([]line, gap)...)
		}
		lines = append(lines, r.draw(&units[i])...)
	}
	return lines
}

func (m *model) targetOf(link string) (doc *mdparse.Doc, from, to int, title string) {
	if label, ok := strings.CutPrefix(link, mdparse.NoteURL); ok {
		from, to = m.doc.NoteBlocks(label)
		return m.doc, from, to, "Note " + label
	}
	target, local := review.Resolve(m.path, link)
	if !local || strings.HasPrefix(link, mdparse.WikiURL) {
		return nil, 0, 0, ""
	}
	doc, title = m.doc, "#"+target.Anchor
	if target.Path != "" && target.Path != m.path {
		source, err := os.ReadFile(target.Path)
		if err != nil || !review.IsMarkdown(target.Path) {
			return nil, 0, 0, ""
		}
		doc, title = mdparse.ParseFile(target.Path, string(source)), m.rel(target.Path)
	}
	if target.Anchor == "" {
		return doc, 0, len(doc.Blocks), title
	}
	line := review.FindAnchor(doc, target.Anchor)
	if line == 0 {
		return nil, 0, 0, ""
	}
	from = doc.BlockAt(line)
	return doc, from, doc.SectionEnd(from), title
}

func (m *model) glanceKey(k string) cmd {
	g := m.glance
	switch k {
	case "j", "down":
		g.top++
	case "k", "up":
		g.top--
	case "space", "pgdown", "ctrl+d":
		g.top += m.bodyHeight() / 2
	case "pgup", "ctrl+u":
		g.top -= m.bodyHeight() / 2
	case "enter":
		m.glance = nil
		return g.visit()
	default:
		m.glance = nil
	}
	return nil
}

func (m *model) paintGlance(h int) {
	g, s := m.glance, &m.scr
	s.shade(0, headRows, m.w, headRows+h, m.fade(0.55))
	w := m.glanceWidth()
	tall := max(min(len(g.lines)+4, h-2), min(h, 5))
	x, y := (m.w-w)/2, headRows+max((h-tall)/3, 0)
	m.panel(x, y, w, tall, cut(clean(g.title), w-6))
	rows := tall - 4
	g.top = max(min(g.top, len(g.lines)-rows), 0)
	for i := range min(rows, len(g.lines)-g.top) {
		s.put(x+3, y+2+i, g.lines[g.top+i], x+w-2)
	}
	if below := len(g.lines) - g.top - rows; below > 0 {
		more := text(" "+count(below, "more line")+" ", style{fg: m.t.note, bg: m.t.panel})
		s.put(x+w-more.w-2, y+tall-1, more, x+w-1)
	}
}
