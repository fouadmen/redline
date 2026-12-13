package tui

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"redline/internal/mdparse"
	"redline/internal/review"
)

// Every key that changes the layout renders the whole file, so this has to
// stay well under the time a person notices.
func BenchmarkLayout(b *testing.B) {
	b.Setenv("XDG_STATE_HOME", b.TempDir())
	f := filepath.Join(b.TempDir(), "big.md")
	os.WriteFile(f, []byte(strings.Repeat(sample, 250)), 0o600) // 5,500 lines
	m := newModel(io.Discard, []string{f}, "", 120, 50)
	if err := m.open(f, 0); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		m.layout()
	}
}

// What a key costs, from the press to the bytes for the terminal.
func BenchmarkKey(b *testing.B) {
	b.Setenv("XDG_STATE_HOME", b.TempDir())
	f := filepath.Join(b.TempDir(), "big.md")
	os.WriteFile(f, []byte(strings.Repeat(sample, 250)), 0o600)
	m := newModel(io.Discard, []string{f}, "", 170, 60)
	if err := m.open(f, 0); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		m.event(event{key: "j"})
		m.draw()
	}
}

// The first look at a file nobody has rendered yet.
func BenchmarkFirst(b *testing.B) {
	src := strings.Repeat(sample, 250)
	m := newModel(io.Discard, nil, "", 170, 60)
	m.doc = mdparse.Parse(src)
	m.rev = &review.Review{}
	for b.Loop() {
		m.cache = newCache()
		m.layout()
	}
}

// Scroll an actual viewport throughout the benchmark, including the bytes sent
// to the terminal. Reverse at the ends so every sample moves.
func BenchmarkScrollFrame(b *testing.B) {
	m := newModel(io.Discard, nil, "", 120, 36)
	m.src = strings.Repeat(sample, 40)
	m.doc, m.rev = mdparse.Parse(m.src), &review.Review{}
	m.sections = sections(m.doc)
	m.layout()
	m.draw()
	dir := 1
	for b.Loop() {
		if m.top == 0 {
			dir = 1
		} else if m.top >= m.total+1-m.bodyHeight() {
			dir = -1
		}
		m.scroll(dir)
		m.draw()
	}
}
