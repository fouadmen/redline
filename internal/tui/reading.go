package tui

import (
	"fmt"
	"strconv"
	"strings"

	"redline/internal/review"
)

const (
	hexadecimal     = 16
	fingerprintBits = 64
)

func fingerprintText(print uint64) string { return fmt.Sprintf("%016x", print) }

func parseFingerprint(s string) (uint64, bool) {
	print, err := strconv.ParseUint(s, hexadecimal, fingerprintBits)
	return print, err == nil
}

func (m *model) fingerprints() []uint64 {
	if m.printedBook != m.book {
		m.prints, m.printedBook = make([]uint64, len(m.book.Sections)), m.book
		for i := range m.prints {
			text := m.book.Lines.Join(int(m.book.Sections[i].Line)-1, m.book.SectionEnd(i))
			m.prints[i], _ = parseFingerprint(review.Hash(strings.TrimSpace(text)))
		}
	}
	return m.prints
}

func (m *model) firstUnread() int {
	for i := range m.book.Sections {
		if !m.isRead(i) {
			return i
		}
	}
	return -1
}

func (m *model) readProgress() {
	m.read, m.readSections, m.unreadWords = nil, 0, 0
	if len(m.rev.Read) == 0 {
		m.unreadWords = m.book.Words()
		return
	}
	known := make(map[uint64]bool, len(m.rev.Read))
	for _, text := range m.rev.Read {
		if print, ok := parseFingerprint(text); ok {
			known[print] = true
		}
	}
	m.read = make([]bool, len(m.book.Sections))
	for i, print := range m.fingerprints() {
		if m.read[i] = known[print]; m.read[i] {
			m.readSections++
		} else {
			m.unreadWords += int(m.book.Sections[i].Words)
		}
	}
}

func (m *model) isRead(i int) bool { return i < len(m.read) && m.read[i] }

func (m *model) sectionAt(line int) int { return m.book.SectionAt(line) }

func (m *model) sectionStart(i int) int { return int(m.book.Sections[i].Line) }

func (m *model) space() {
	i := m.sectionAt(m.current().start)
	if i < 0 || m.view != viewRead {
		m.scroll(m.bodyHeight() - 2)
		return
	}
	end := m.book.SectionEnd(i)
	if bottom := m.bottomOfLine(end); bottom > m.top+m.bodyHeight() {
		m.scroll(min(m.bodyHeight()-2, bottom-m.top-m.bodyHeight()))
		for m.cur > 0 && m.items[m.cur].start > end {
			m.cur--
		}
		return
	}
	if !m.isRead(i) && !m.markRead(i, true) {
		return
	}
	n := len(m.book.Sections)
	for k := 1; k <= n; k++ {
		if next := (i + k) % n; !m.isRead(next) {
			m.gotoLine(m.sectionStart(next))
			return
		}
	}
	if m.path == "" {
		m.say("You have read all of it.")
		return
	}
	m.say("You have read all of it. S sends your comments, a approves.")
}

func (m *model) bottomOfLine(line int) int {
	if line > m.pages[len(m.pages)-1].last {
		return m.top + 2*m.bodyHeight()
	}
	bottom := 0
	for i := range m.items {
		if m.items[i].start <= line {
			bottom = m.items[i].bottom()
		}
	}
	return bottom
}

func (m *model) markRead(i int, read bool) bool {
	prints := m.fingerprints()
	known := make(map[uint64]bool, len(prints))
	for _, print := range prints {
		known[print] = true
	}
	this := prints[i]
	return m.change(func(r *review.Review) error {
		var kept []string
		for _, text := range r.Read {
			if print, ok := parseFingerprint(text); ok && print != this && known[print] {
				kept = append(kept, text)
			}
		}
		if read {
			kept = append(kept, fingerprintText(this))
		}
		r.Read = kept
		return nil
	})
}
