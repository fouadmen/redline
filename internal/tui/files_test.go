package tui

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"redline/internal/review"
)

func folder(t testing.TB, w, h int) (*model, string) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("REX_BLOCK", "")
	dir := review.Canon(t.TempDir())
	for name, src := range map[string]string{
		"README.md":                 "# Read me\n\nhello\n",
		"docs/design/arch.md":       "# Architecture\n\n" + sample,
		"docs/design/api.md":        "# API\n\ncalls\n",
		"notes/a.md":                "# A\n\na\n",
		"notes/b.md":                "# B\n\nb\n",
		"notes/deep/x/y.md":         "# Y\n\ny\n",
		"node_modules/skip/skip.md": "# skipped\n",
		"notes/plain.txt":           "not markdown\n",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, p, src)
	}
	docs := review.Docs(dir)
	files := make([]string, len(docs))
	for i, d := range docs {
		files[i] = d.Path
	}
	m := newModel(io.Discard, files, "", w, h)
	if err := m.openFolder(dir, docs); err != nil {
		t.Fatal(err)
	}
	work(m)
	return m, dir
}

func names(tr *tree) string {
	var out []string
	for _, n := range tr.rows {
		out = append(out, strings.Repeat(" ", n.depth)+n.name)
	}
	return strings.Join(out, "\n")
}

func (tr *tree) find(name string) int {
	for i, n := range tr.rows {
		if n.name == name {
			return i
		}
	}
	return -1
}

func TestFolderTree(t *testing.T) {
	m, dir := folder(t, 170, 40)
	tr := m.tree
	if !tr.shown || !tr.focus || !m.docked() {
		t.Fatalf("shown %v, focus %v, docked %v", tr.shown, tr.focus, m.docked())
	}
	want := "docs/design\n api.md\n arch.md\nnotes\n deep/x\n  y.md\n a.md\n b.md\nREADME.md"
	if got := names(tr); got != want {
		t.Fatalf("rows:\n%s\nwant:\n%s", got, want)
	}
	if n := tr.current(); n == nil || n.path != m.path {
		t.Fatalf("the cursor is not on the open file %s", m.path)
	}
	if m.col < m.treeW()+3 {
		t.Fatalf("the text at %d runs under the tree, %d wide", m.col, m.treeW())
	}
	check(t, m, "opened")
	if v := view(m); !strings.Contains(v, " Files ") || !strings.Contains(v, "docs/design") {
		t.Fatalf("no tree on screen:\n%s", v)
	}

	start := m.path
	tr.cur = tr.find("api.md")
	press(m, "j")
	arch := filepath.Join(dir, "docs/design/arch.md")
	if m.path != arch || !tr.focus {
		t.Fatalf("showing %s, focus %v", m.path, tr.focus)
	}
	work(m)
	if r, _ := review.Load(arch); r.Baseline != nil {
		t.Fatal("passing over a file kept a baseline")
	}
	press(m, "enter")
	work(m)
	if tr.focus || !tr.shown {
		t.Fatalf("after enter: focus %v, shown %v", tr.focus, tr.shown)
	}
	if r, _ := review.Load(arch); r.Baseline == nil {
		t.Fatal("opening a file kept no baseline")
	}
	press(m, "j")
	if m.path != arch {
		t.Fatal("j left the file")
	}
	press(m, "esc")
	if m.path != start {
		t.Fatalf("esc went to %s, not back to %s", m.path, start)
	}

	press(m, "f")
	if !tr.focus || tr.current().path != start {
		t.Fatalf("f: focus %v on %v", tr.focus, tr.current())
	}

	tr.cur = tr.find("y.md")
	press(m, "h")
	if tr.current().name != "deep/x" {
		t.Fatalf("h went to %s", tr.current().name)
	}
	press(m, "h")
	if tr.find("y.md") >= 0 || tr.current().name != "deep/x" {
		t.Fatalf("h didn't close the folder:\n%s", names(tr))
	}
	press(m, "l")
	if tr.find("y.md") < 0 {
		t.Fatal("l didn't open the folder")
	}

	tr.expanded[filepath.Join(dir, "notes")] = false
	tr.refill()
	press(m, "/", "b.m")
	if got := names(tr); got != "notes\n b.md" || m.path != filepath.Join(dir, "notes/b.md") {
		t.Fatalf("filter: %q showing %s", got, m.path)
	}
	check(t, m, "filtering")
	press(m, "esc")
	if tr.query != "" || tr.find("README.md") < 0 || tr.current().name != "b.md" {
		t.Fatalf("esc kept %q, on %v", tr.query, tr.current().name)
	}
	press(m, "/", "nothing like it")
	if len(tr.rows) != 0 || !strings.Contains(view(m), "Nothing matches.") {
		t.Fatal("a filter that matches nothing")
	}
	press(m, "enter", "j", "k", "h", "l", "g", "G", "esc")
	check(t, m, "empty filter")

	writeFile(t, filepath.Join(dir, "notes/new.md"), "# New\n")
	m.scan(0)
	work(m)
	if tr.find("new.md") < 0 {
		t.Fatalf("no new file:\n%s", names(tr))
	}

	press(m, "f")
	if tr.shown || tr.focus || m.dockW() != 0 || m.treeEdge() != 0 {
		t.Fatal("f didn't hide the tree")
	}
	check(t, m, "hidden")
}

func TestFolderMouse(t *testing.T) {
	m, dir := folder(t, 170, 40)
	tr := m.tree
	y := m.treeListY() + tr.find("a.md") - tr.top
	m.event(event{mouse: "press", x: 5, y: y})
	if m.path != filepath.Join(dir, "notes/a.md") || tr.focus {
		t.Fatalf("a click showed %s, focus %v", m.path, tr.focus)
	}
	y = m.treeListY() + tr.find("notes") - tr.top
	m.event(event{mouse: "press", x: 5, y: y})
	if tr.find("a.md") >= 0 || !tr.focus {
		t.Fatal("a click on a folder didn't close it")
	}
	m.event(event{mouse: "press", x: 100, y: 10})
	if tr.focus {
		t.Fatal("a click on the text left the keys in the tree")
	}
	m.event(event{mouse: "down", x: 5, y: 10})
	check(t, m, "wheel")
}

func TestFolderNarrow(t *testing.T) {
	m, _ := folder(t, 80, 24)
	tr := m.tree
	if m.docked() || m.dockW() != 0 || m.treeEdge() == 0 {
		t.Fatalf("docked %v, edge %d", m.docked(), m.treeEdge())
	}
	check(t, m, "narrow")
	press(m, "G", "enter")
	if tr.shown || tr.focus || m.treeEdge() != 0 {
		t.Fatal("the tree stayed over the text")
	}
	press(m, "f")
	if m.treeEdge() == 0 {
		t.Fatal("f didn't bring it back")
	}
}

func TestFolderSizes(t *testing.T) {
	m, _ := folder(t, 170, 40)
	for _, h := range []int{4, 9, 30} {
		for w := 20; w < 260; w++ {
			m.resize(w, h)
			if m.docked() && m.col-3 < m.dockW() {
				t.Fatalf("at %dx%d the text at %d runs under the tree, %d wide", w, h, m.col, m.dockW())
			}
			check(t, m, fmt.Sprintf("at %dx%d", w, h))
		}
	}
}

func TestFolderMonkey(t *testing.T) {
	keys := strings.Split("j k h l g G enter space esc tab f / a x . ? q backspace ctrl+d ctrl+u up down left right e c", " ")
	for seed := range uint64(30) {
		rnd := rand.New(rand.NewPCG(seed, 2))
		m, _ := folder(t, 24+rnd.IntN(200), 6+rnd.IntN(40))
		var log []string
		for range 200 {
			k := keys[rnd.IntN(len(keys))]
			if k == "q" || k == "e" || k == "c" && m.tree.filter == nil {
				continue
			}
			if rnd.IntN(30) == 0 {
				m.resize(24+rnd.IntN(200), 6+rnd.IntN(40))
				log = append(log, "RESIZE")
			}
			log = append(log, k)
			press(m, k)
			m.help = false
			work(m)
			check(t, m, fmt.Sprintf("seed %d after %s", seed, strings.Join(log[max(len(log)-12, 0):], " ")))
		}
	}
}

func BenchmarkFolderMove(b *testing.B) {
	b.Run("270 lines", func(b *testing.B) { benchMove(b, 12) })
	b.Run("5500 lines", func(b *testing.B) { benchMove(b, 250) })
}

func benchMove(b *testing.B, repeat int) {
	m, dir := folder(b, 170, 60)
	for i := range 40 {
		writeFile(b, filepath.Join(dir, fmt.Sprintf("notes/n%02d.md", i)), strings.Repeat(sample, repeat))
	}
	m.scan(0)
	work(m)
	press(m, "g")
	dir2 := 1
	for b.Loop() {
		if m.tree.cur == 0 || m.tree.cur == len(m.tree.rows)-1 {
			dir2 = -dir2
		}
		m.event(event{key: map[int]string{1: "j", -1: "k"}[dir2]})
		if err := m.draw(); err != nil {
			b.Fatal(err)
		}
	}
}
