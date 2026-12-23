package tui

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"redline/internal/review"
)

func TestLongFileShowsAtOnce(t *testing.T) {
	src := strings.Repeat("# Part\n\nsome words here\n\n", 800) + "the very end"
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := filepath.Join(t.TempDir(), "long.md")
	writeFile(t, f, src)
	start := func() *model {
		m := newModel(io.Discard, []string{f}, "", 100, 40)
		if err := m.open(f, 0); err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := start()
	if !m.partial || !strings.Contains(view(m), "some words here") {
		t.Fatal("the start should be there right away")
	}
	press(m, "j", "j")
	work(m)
	if m.partial || len(m.book.Sections) != 800 || m.cur != 2 {
		t.Errorf("partial=%v, %d sections, cursor %d", m.partial, len(m.book.Sections), m.cur)
	}
	m = start()
	press(m, "G")
	if it := m.current(); m.partial || !strings.Contains(m.newRenderer().wordsIn(it.unit), "the very end") {
		t.Errorf("G went to %q", m.newRenderer().wordsIn(it.unit))
	}
	work(m)
	if it := m.current(); !strings.Contains(m.newRenderer().wordsIn(it.unit), "the very end") {
		t.Errorf("then moved to %q", m.newRenderer().wordsIn(it.unit))
	}
	m = start()
	press(m, "j", "c", "?why", "enter")
	work(m)
	if r, _ := review.Load(f); len(r.Comments) != 1 || r.Comments[0].Lost || r.Seen != review.Hash(src) {
		t.Errorf("%+v", r.Comments)
	}
	if m = start(); m.partial {
		work(m)
	}
	if len(m.rev.Comments) != 1 || m.rev.Comments[0].Lost {
		t.Error("the comment is gone after opening again")
	}
}

func BenchmarkOpen(b *testing.B) {
	f := os.Getenv("BIG")
	if f == "" {
		b.Skip("set BIG to a file")
	}
	b.Setenv("XDG_STATE_HOME", b.TempDir())
	for b.Loop() {
		m := newModel(io.Discard, []string{f}, "", 170, 60)
		if err := m.open(f, 0); err != nil {
			b.Fatal(err)
		}
		if err := m.draw(); err != nil {
			b.Fatal(err)
		}
	}
}
