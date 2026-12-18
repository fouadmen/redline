package tui

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestStdinDocument(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	m := newModel(io.Discard, nil, "", 80, 24)
	const src = "# One\n\n[Next](#two) [File](missing.md)\n\n## Two\n\nHello"
	if err := m.readStdin(strings.NewReader(src)); err != nil {
		t.Fatal(err)
	}
	work(m)
	if screen := view(m); !strings.Contains(screen, "stdin") || !strings.Contains(screen, "Hello") || len(m.lint) != 0 {
		t.Fatal(screen, m.lint)
	}
	m.follow("#two")
	if m.current().start != 5 {
		t.Fatal("heading link")
	}
	press(m, "esc", "g", "space")
	if len(m.rev.Read) == 0 {
		t.Fatal("lost reading progress")
	}
	press(m, "v")
	if m.view != viewSource {
		t.Fatal("source view")
	}
	press(m, "v", "g", "/", "Hello", "enter")
	if m.query != "Hello" {
		t.Fatal(m.query)
	}
	for _, k := range []string{"f", "tab", "e", "c", "s", "S", "a", "R", "E"} {
		press(m, k)
		if m.edit != nil || m.tree != nil || m.program != nil || m.confirm != nil || m.msg == "" {
			t.Fatal(k)
		}
	}
	if files, err := os.ReadDir(state); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
