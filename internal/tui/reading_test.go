package tui

import (
	"strings"
	"testing"
)

func TestSpaceReadsEverything(t *testing.T) {
	m := open(t, strings.Repeat("# Same\n\n"+strings.Repeat("some words here.\n\n", 30), 1)+sample)
	for n := 0; ; n++ {
		if n > 40 {
			t.Fatal("space never reaches the end")
		}
		if press(m, "space"); strings.HasPrefix(m.msg, "You have read all") {
			break
		}
	}
	for i := range m.book.Sections {
		if !m.isRead(i) {
			t.Errorf("%s is unread", m.book.Title(i))
		}
	}
	press(m, "g", "]", "u")
	left := m.sectionAt(m.current().start)
	if err := m.open(m.path, 0); err != nil {
		t.Fatal(err)
	}
	if got := m.sectionAt(m.current().start); got != left || left == 0 {
		t.Errorf("reopened at section %d, want %d", got, left)
	}
	press(m, "g", "u")
	if m.isRead(0) {
		t.Error("u should mark it unread")
	}
}
