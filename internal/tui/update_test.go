package tui

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"redline/internal/mdparse"
	"redline/internal/review"
)

func TestBurstsAndPastes(t *testing.T) {
	m := open(t, sample)
	press(m, "\x1b[200~jjchello\x1b[201~")
	if m.edit != nil || m.cur != 0 {
		t.Error("a paste must not act as keys")
	}
	press(m, "jjc?why")
	if m.cur != 2 || m.edit == nil || m.edit.value() != "?why" {
		t.Errorf("cursor %d, editor %+v", m.cur, m.edit)
	}
}

func TestHelpScrolls(t *testing.T) {
	m := open(t, sample)
	press(m, "?", strings.Repeat("j", 60))
	if out := view(m); !strings.Contains(out, "Everything is saved") || strings.Contains(out, "outline") {
		t.Errorf("not at the end:\n%s", out)
	}
	if press(m, "esc"); m.help {
		t.Error("esc should close it")
	}
}

func TestMouse(t *testing.T) {
	m := open(t, sample)
	m.resize(80, 14)
	rows := strings.Split(view(m), "\n")
	for y, r := range rows {
		if strings.Contains(r, "text one") {
			m.event(event{mouse: "press", x: 8, y: y})
		}
	}
	if got := m.text(m.selected()); got != "text one" {
		t.Errorf("clicked %q", got)
	}
	for range 50 {
		m.event(event{mouse: "down"})
	}
	if it := m.current(); m.top != m.total+1-m.bodyHeight() || it.off+len(it.lines) <= m.top && m.cur < len(m.items)-1 {
		t.Errorf("top %d of %d, cursor at row %d", m.top, m.total, it.off)
	}
}

func BenchmarkKey(b *testing.B) {
	b.Setenv("XDG_STATE_HOME", b.TempDir())
	f := filepath.Join(b.TempDir(), "big.md")
	writeFile(b, f, strings.Repeat(sample, 250))
	m := newModel(io.Discard, []string{f}, "", 170, 60)
	if err := m.open(f, 0); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		m.event(event{key: "j"})
		if err := m.draw(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkScrollFrame(b *testing.B) {
	m := newModel(io.Discard, nil, "", 120, 36)
	m.src = strings.Repeat(sample, 40)
	m.doc, m.rev = mdparse.Parse(m.src), &review.Review{}
	m.sections = sections(m.doc)
	m.layout()
	if err := m.draw(); err != nil {
		b.Fatal(err)
	}
	dir := 1
	for b.Loop() {
		if m.top == 0 {
			dir = 1
		} else if m.top >= m.total+1-m.bodyHeight() {
			dir = -1
		}
		m.scroll(dir)
		if err := m.draw(); err != nil {
			b.Fatal(err)
		}
	}
}
