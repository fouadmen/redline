package tui

import (
	"slices"
	"strings"

	"redline/internal/mdparse"
	"redline/internal/review"
)

func sections(d *mdparse.Doc) []section {
	var out []section
	add := func(s section) {
		if len(out) > 0 {
			out[len(out)-1].end = s.start - 1
		}
		out = append(out, s)
	}
	for _, b := range d.Blocks {
		if b.Kind == mdparse.KHeading {
			add(section{start: b.Start, title: mdparse.PlainText(b.Text, d.Refs), level: b.Level})
		} else if len(out) == 0 && b.Kind != mdparse.KFrontMatter {
			add(section{start: b.Start, title: "Introduction", level: 1})
		}
	}
	for i := range out {
		if i == len(out)-1 {
			out[i].end = len(d.Lines)
		}
		for _, l := range d.Lines[out[i].start-1 : out[i].end] {
			in := false
			for k := 0; k < len(l); k++ {
				if space := l[k] == ' '; !space && !in {
					in = true
					out[i].words++
				} else if space {
					in = false
				}
			}
		}
	}
	return out
}

func (m *model) fingerprint(i int) string {
	s := &m.sections[i]
	if s.print == "" {
		s.print = review.Hash(strings.TrimSpace(strings.Join(m.doc.Lines[s.start-1:s.end], "\n")))
	}
	return s.print
}

func (m *model) firstUnread() int {
	for i := range m.sections {
		if !m.isRead(i) {
			return i
		}
	}
	return -1
}

func (m *model) readProgress() {
	known := make(map[string]bool, len(m.rev.Read))
	for _, fingerprint := range m.rev.Read {
		known[fingerprint] = true
	}
	m.readSections, m.unreadWords = 0, 0
	for i := range m.sections {
		s := &m.sections[i]
		s.read = len(known) > 0 && known[m.fingerprint(i)]
		if s.read {
			m.readSections++
		} else {
			m.unreadWords += s.words
		}
	}
}

func (m *model) isRead(i int) bool { return m.sections[i].read }

func (m *model) sectionAt(line int) int {
	i, found := slices.BinarySearchFunc(m.sections, line, func(s section, n int) int { return s.start - n })
	if found {
		return i
	}
	return i - 1
}

func (m *model) space() {
	i := m.sectionAt(m.current().start)
	if i < 0 || m.view != viewRead {
		m.scroll(m.bodyHeight() - 2)
		return
	}
	s := m.sections[i]
	bottom := 0
	for _, it := range m.items {
		if it.start <= s.end {
			bottom = it.off + len(it.lines)
		}
	}
	if bottom > m.top+m.bodyHeight() {
		m.scroll(min(m.bodyHeight()-2, bottom-m.top-m.bodyHeight()))
		for m.cur > 0 && m.items[m.cur].start > s.end {
			m.cur--
		}
		return
	}
	if !m.isRead(i) && !m.markRead(i, true) {
		return
	}
	n := len(m.sections)
	for k := 1; k <= n; k++ {
		if next := (i + k) % n; !m.isRead(next) {
			m.gotoLine(m.sections[next].start)
			return
		}
	}
	if m.path == "" {
		m.say("You have read all of it.")
		return
	}
	m.say("You have read all of it. S sends your comments, a approves.")
}

func (m *model) markRead(i int, read bool) bool {
	known := map[string]bool{}
	for k := range m.sections {
		known[m.fingerprint(k)] = true
	}
	this := m.fingerprint(i)
	return m.change(func(r *review.Review) error {
		r.Read = slices.DeleteFunc(r.Read, func(h string) bool { return h == this || !known[h] })
		if read {
			r.Read = append(r.Read, this)
		}
		return nil
	})
}
