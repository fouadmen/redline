package tui

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sample = "Intro [x](other.md#b) and [y](https://e.x).\n\n# A\n\ntext one\n\n- item\n  - nested\n\n## B\n\n| a | b |\n|---|---|\n| 1 | two words |\n| 2 | x |\n\n```go\nfunc x() {}\n```\n\n## C\n\nTODO last\n"

func open(t *testing.T, src string) *model {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("REX_BLOCK", "")
	dir := t.TempDir()
	f := filepath.Join(dir, "doc.md")
	writeFile(t, f, src)
	writeFile(t, filepath.Join(dir, "other.md"), "# B\n\nother file\n")
	m := newModel(io.Discard, []string{f, filepath.Join(dir, "other.md")}, "", 80, 24)
	if err := m.open(f, 0); err != nil {
		t.Fatal(err)
	}
	work(m)
	return m
}

func work(m *model) {
	for {
		todo := m.jobs
		m.jobs = nil
		if next := m.nextChore(); next != nil {
			todo = append(todo, next)
		}
		if len(todo) == 0 {
			return
		}
		for _, c := range todo {
			if f := c(); f != nil {
				f(m)
			}
		}
	}
}

var named = strings.Fields("enter esc tab backspace space up down left right ctrl+s ctrl+d ctrl+u shift+enter")

func press(m *model, keys ...string) {
	for _, k := range keys {
		if slices.Contains(named, k) {
			m.event(event{key: k})
			continue
		}
		evs, _ := parse([]byte(k))
		for _, e := range evs {
			m.event(e)
		}
	}
}

func view(m *model) string {
	m.from = float64(m.top)
	m.paint()
	var b strings.Builder
	for y := range m.h {
		for _, c := range m.scr.cells[y*m.w : (y+1)*m.w] {
			b.Write(c.ch.append(nil))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func check(t *testing.T, m *model, when string) {
	t.Helper()
	for i, r := range strings.Split(strings.TrimSuffix(view(m), "\n"), "\n") {
		if width(r) != m.w && !strings.ContainsAny(r, "日") {
			t.Fatalf("%s: row %d is %d wide, not %d: %q", when, i, width(r), m.w, r)
		}
	}
	m.scr.flush()
	if m.cur < 0 || m.cur >= len(m.items) {
		t.Fatalf("%s: cursor at %d of %d", when, m.cur, len(m.items))
	}
	for range 60 {
		m.glide()
	}
	if m.moving() {
		t.Fatalf("%s: still moving from %v to %d", when, m.from, m.top)
	}
}

func writeFile(t testing.TB, path, src string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
}

func drawnText(r *renderer, u *unit) string {
	var words []string
	for _, l := range r.draw(u) {
		words = append(words, l.String())
	}
	return strings.Join(words, "\n")
}
