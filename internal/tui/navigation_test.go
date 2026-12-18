package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClickOnLink(t *testing.T) {
	text := strings.Repeat("plain words ", 8)
	m := open(t, "# One\n\n"+text+"[there](#two) "+text+"and [`code`](#three).\n\n| a | b |\n|---|---|\n| cell | [inside](#two) |\n\n- item [again](#two)\n\n## See [three](#three)\n\n"+strings.Repeat("more\n\n", 60)+"# Two\n\ntwo\n\n# Three\n\nthree\n")
	click := func(word string, dx int) bool {
		press(m, "g")
		view(m)
		m.scr.flush()
		for y := headRows; y < m.h; y++ {
			var row []rune
			for _, c := range m.scr.shown[y*m.w : (y+1)*m.w] {
				row = append(row, []rune(string(c.ch.append(nil)) + " ")[0])
			}
			for x := range row {
				if strings.HasPrefix(string(row[x:]), word) && x >= m.col {
					n := len(m.back)
					for range 2 {
						if m.event(event{mouse: "press", x: x + dx, y: y}); len(m.back) > n || m.pick != nil {
							return true
						}
					}
					return false
				}
			}
		}
		t.Fatalf("no %q on the screen", word)
		return false
	}
	for _, c := range []struct {
		word string
		dx   int
		want bool
	}{
		{"there", 0, true}, {"there", 4, true}, {"there", -1, false}, {"there", 5, false}, {"plain", 0, false}, {"words", 2, false},
		{"code", 0, true}, {"inside", 3, true}, {"inside", 7, false}, {"cell", 0, false}, {"again", 0, true}, {"item", 0, false},
		{"three", 1, true}, {"See", 1, false},
	} {
		if got := click(c.word, c.dx); got != c.want {
			t.Errorf("click on %q %+d: opened=%v", c.word, c.dx, got)
		}
	}
}

func TestChangeOfBlankLines(t *testing.T) {
	m := open(t, "one\n\ntwo\n")
	os.WriteFile(m.path, []byte("one\n\n\n\ntwo\n"), 0o600)
	m.docMod = m.docMod.Add(-1)
	m.refresh()
	press(m, "D")
	check(t, m, "after D")
}

func TestJumpList(t *testing.T) {
	m := open(t, sample)
	press(m, "]", "j", "c", "!!fix me", "enter", "g", "t")
	var got []string
	for _, c := range m.pick.all {
		got = append(got, strings.TrimSpace(c.title)+"@"+c.detail)
	}
	want := "Introduction@heading · line 1|A@heading · line 3|● fix me@blocker · line 5|B@heading · line 10|C@heading · line 21|⚠ TODO left in the text@problem · line 23"
	if strings.Join(got, "|") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, "|"), want)
	}
	if press(m, "todo", "enter"); m.current().start != 23 {
		t.Errorf("jumped to line %d", m.current().start)
	}
}

func TestFollowLinks(t *testing.T) {
	m := open(t, sample)
	press(m, "enter")
	if m.pick == nil {
		t.Fatal("two links should ask which")
	}
	press(m, "enter")
	if filepath.Base(m.path) != "other.md" || m.current().start != 1 {
		t.Errorf("at %s:%d", m.path, m.current().start)
	}
	for _, k := range []string{"backspace", "esc", "left", "b"} {
		if press(m, k); filepath.Base(m.path) != "doc.md" || m.current().start != 1 {
			t.Errorf("%s should go back, at %s:%d", k, m.path, m.current().start)
		}
		if press(m, "right"); filepath.Base(m.path) != "other.md" {
			t.Error("right should go forward again")
		}
	}
	if out := view(m); !strings.Contains(out, "esc back to doc.md") || !strings.Contains(out, "‹ doc.md") {
		t.Errorf("nothing says how to go back:\n%s", out)
	}
	press(m, "esc", "esc")
	if filepath.Base(m.path) != "doc.md" {
		t.Error("esc at the start must stay")
	}
	if m.follow("file:///etc/passwd"); !strings.HasPrefix(m.msg, "Not opening") {
		t.Error(m.msg)
	}
}

func TestSingleFileTab(t *testing.T) {
	m := open(t, sample)
	m.files = m.files[:1]
	press(m, "tab")
	if m.tree == nil || !m.tree.focus {
		t.Fatal("tab should focus the file tree")
	}
	press(m, "esc", "q")
	if !m.quit {
		t.Fatal("q should quit after leaving the tree")
	}
}
