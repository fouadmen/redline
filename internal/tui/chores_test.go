package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestChoresFollowTheOpenFile(t *testing.T) {
	large := strings.Repeat("# Heading\n\nSome text\n\n", 20_000)
	m := open(t, large)
	press(m, "+")
	leftBehind := m.book
	if m.measuring != leftBehind || len(m.chores) == 0 {
		t.Fatal("a new width should measure the other pages again")
	}
	other := filepath.Join(filepath.Dir(m.path), "large.md")
	writeFile(t, other, large+"The end\n")
	if err := m.open(other, 0); err != nil {
		t.Fatal(err)
	}
	for _, c := range m.jobs {
		if then := c(); then != nil {
			then(m)
		}
	}
	m.jobs = nil
	if m.book == leftBehind || m.measuring != m.book {
		t.Fatal("the pages of the new file should be measured")
	}
	for next := m.nextChore(); next != nil; next = m.nextChore() {
		if then := next(); then != nil {
			then(m)
		}
		if m.measuring == leftBehind {
			t.Fatal("still measuring the file that was left")
		}
	}
	if m.measuring != nil || slices.Contains(m.heights.exact, false) {
		t.Fatal("not every page was measured")
	}
}
