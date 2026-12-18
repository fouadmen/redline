package tui

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"redline/internal/mdparse"
	"redline/internal/review"
)

const sample = "Intro [x](other.md#b) and [y](https://e.x).\n\n# A\n\ntext one\n\n- item\n  - nested\n\n## B\n\n| a | b |\n|---|---|\n| 1 | two words |\n| 2 | x |\n\n```go\nfunc x() {}\n```\n\n## C\n\nTODO last\n"

func open(t *testing.T, src string) *model {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("REX_BLOCK", "")
	dir := t.TempDir()
	f := filepath.Join(dir, "doc.md")
	os.WriteFile(f, []byte(src), 0o600)
	os.WriteFile(filepath.Join(dir, "other.md"), []byte("# B\n\nother file\n"), 0o600)
	m := newModel(io.Discard, []string{f, filepath.Join(dir, "other.md")}, "", 80, 24)
	if err := m.open(f, 0); err != nil {
		t.Fatal(err)
	}
	work(m)
	return m
}

func work(m *model) {
	for len(m.jobs) > 0 {
		todo := m.jobs
		m.jobs = nil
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

func TestMonkey(t *testing.T) {
	keys := strings.Split("j k J K ] [ } { ) ( g G n N / space u o t v D h w L c s x e d C a R m y Y f S ? T z left right shift+enter enter enter enter esc esc tab backspace ctrl+s ctrl+d ctrl+u up down y !!words b", " ")
	for seed := range uint64(60) {
		rnd := rand.New(rand.NewPCG(seed, 1))
		m := open(t, sample)
		m.resize(24+rnd.IntN(200), 8+rnd.IntN(40))
		var log []string
		for range 300 {
			k := keys[rnd.IntN(len(keys))]
			log = append(log, k)
			if rnd.IntN(40) == 0 {
				lines := strings.Split(m.src, "\n")
				at := rnd.IntN(len(lines))
				lines[at] = []string{"", "# New", "changed text here", "```"}[rnd.IntN(4)]
				if rnd.IntN(5) == 0 {
					lines = nil
				}
				os.WriteFile(m.path, []byte(strings.Join(lines, "\n")), 0o600)
				m.docMod = m.docMod.Add(-1)
				m.refresh()
				work(m)
				work(m)
				log = append(log, "EDIT")
			}
			press(m, k)
			check(t, m, fmt.Sprintf("seed %d after %s", seed, strings.Join(log[max(len(log)-12, 0):], " ")))
		}
	}
}

func TestReviewFlow(t *testing.T) {
	m := open(t, sample)
	m.resize(90, 60)
	press(m, "]", "j", "c", "! not clear", "enter")
	if n := len(m.rev.Comments); n != 1 || m.current().comment == nil {
		t.Fatalf("%d comments, cursor on %+v", n, m.current())
	}
	c := m.rev.Comments[0]
	if c.Severity != "issue" || c.Body != "not clear" || c.Quote != "text one" || c.Heading != "A" {
		t.Errorf("%+v", c)
	}
	press(m, "enter", "more", "enter", "e", " really", "enter")
	if c = m.rev.Comments[0]; len(c.Replies) != 1 || c.Body != "not clear really" {
		t.Errorf("%+v", c)
	}

	press(m, "c", "draft", "esc")
	if m.edit == nil {
		t.Fatal("the first esc closed the editor")
	}
	if press(m, "esc"); m.edit != nil || len(m.rev.Comments[0].Replies) != 1 {
		t.Error("the second esc should cancel")
	}

	press(m, "/", "two words", "enter", "s", "!", "ctrl+s")
	s := m.rev.Comments[1]
	if s.Quote != "| 1 | two words |" || s.Suggest == nil || *s.Suggest != "| 1 | two words |!" {
		t.Errorf("%+v", s)
	}

	src := "new\n\n" + strings.Replace(sample, s.Quote, *s.Suggest, 1)
	os.WriteFile(m.path, []byte(src), 0o600)
	review.Update(m.path, func(r *review.Review) error {
		c, _ := r.Get("c1")
		c.Reply("agent", "done")
		c.Resolved = true
		return nil
	})
	m.docMod = m.docMod.Add(-1)
	m.blurred = true
	m.refresh()
	work(m)
	if it := m.current(); it.comment == nil || it.comment.ID != "c2" || !m.unseen {
		t.Errorf("the cursor left the comment: %+v", it)
	}
	if out := view(m); !strings.Contains(out, "The suggestion is in the file now") || !strings.Contains(out, "c1 resolved") || !strings.Contains(out, "2 changes") {
		t.Errorf("screen:\n%s", out)
	}
	press(m, "D")
	if out := view(m); !strings.Contains(out, "Changes") || !strings.Contains(out, "new") {
		t.Errorf("screen:\n%s", out)
	}
	if press(m, "m"); len(m.hunks) != 0 || m.view != viewRead {
		t.Error("m should clear the changes")
	}

	press(m, "}", "d", "n")
	if len(m.rev.Comments) != 2 {
		t.Error("deleted without a yes")
	}
	if press(m, "d", "y"); len(m.rev.Comments) != 1 {
		t.Error("not deleted")
	}
}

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
	for i, s := range m.sections {
		if !m.isRead(i) {
			t.Errorf("%s is unread", s.title)
		}
	}
	press(m, "g", "]", "u")
	left := m.sectionAt(m.current().start)
	m.open(m.path, 0)
	if got := m.sectionAt(m.current().start); got != left || left == 0 {
		t.Errorf("reopened at section %d, want %d", got, left)
	}
	press(m, "g", "u")
	if m.isRead(0) {
		t.Error("u should mark it unread")
	}
}

func TestSendToAsk(t *testing.T) {
	m := open(t, sample)
	press(m, "c", "?why", "enter")
	review.Wait(m.path, func() error {
		press(m, "S", "please hurry", "enter")
		return nil
	})
	r, _ := review.Load(m.path)
	if r.Submitted == nil || !strings.Contains(r.Submitted.Text, "please hurry") || !strings.Contains(r.Submitted.Text, "why") || len(r.Unsent()) != 0 {
		t.Errorf("%+v", r.Submitted)
	}
	press(m, "a")
	review.Wait(m.path, func() error { press(m, "S", "enter"); return nil })
	if r, _ = review.Load(m.path); !strings.Contains(r.Submitted.Text, "# Review: approved") {
		t.Errorf("%s", r.Submitted.Text)
	}
}

func TestArrange(t *testing.T) {
	m := open(t, sample+"\n| one | two | three | four |\n|--|--|--|--|\n"+strings.Repeat("| some longer words here to wrap ", 4)+"|\n\n"+strings.Repeat("word ", 60))
	for _, notes := range []bool{false, true} {
		if notes {
			press(m, "j", "c", "!!x", "enter")
		}
		for w := 24; w < 260; w++ {
			m.resize(w, 30)
			if m.col < 3 || m.col+m.room > w-2 || m.margin > 0 && m.col+m.room+3+m.margin-2 > w-1 || w > 90 && m.room < minProse {
				t.Fatalf("at %d: text %d-%d, margin %d", w, m.col, m.col+m.room, m.margin)
			}
			if wants := w >= 1+20+3+minProse+12; (m.rail >= 0) != wants {
				t.Fatalf("at %d: outline at %d", w, m.rail)
			}
			if spare := w - m.room - 2*m.col; (spare < 0 || spare > 1) && !(m.rail >= 0 && m.col <= m.page+6) {
				t.Fatalf("off-center at %d: column %d, measure %d", w, m.col, m.room)
			}
			if m.rail >= 0 && (m.rail < 1 || m.rail+m.railW+4 > m.col) {
				t.Fatalf("at %d: outline at %d, text at %d", w, m.rail, m.col)
			}
			for _, it := range m.items {
				if x := m.col + it.x; x < 0 || x+it.w > w-1 {
					t.Fatalf("at %d: an item from %d to %d", w, x, x+it.w)
				}
				if m.rail >= 0 && m.col+it.x-3 < m.rail+m.railW {
					t.Fatalf("at %d the outline overlaps the item at %d", w, m.col+it.x)
				}
			}
		}
	}
}

func TestWideBlocksUseBothGutters(t *testing.T) {
	box := "+" + strings.Repeat("-", 140) + "+"
	src := "# Reader\n\n" + strings.Repeat("ordinary prose ", 18) + "\n\n## Figures\n\n```ascii\n" + box + "\n|" + strings.Repeat(" ", 135) + "RIGHT|\n" + box + "\n```\n\n" +
		"```mermaid\nsequenceDiagram\n"
	for i := 0; i < 8; i++ {
		src += fmt.Sprintf("participant P%d as Service%02d\n", i, i)
	}
	src += "P0->>P7: finished\n```\n\n## Data\n\n| left | right |\n|---|---|\n|" + strings.Repeat("aaa ", 17) + "|" + strings.Repeat("bbb ", 17) + "|\n\n```go\n" + strings.Repeat("x", 138) + "\n```"
	m := open(t, src)
	for _, docked := range []bool{false, true} {
		if docked {
			m.tree = &tree{shown: true}
		}
		m.resize(180, 50)
		if docked {
			m.resize(240, 50)
		}
		drawings, tables, code := 0, 0, 0
		for i, it := range m.items {
			kind := m.doc.Blocks[it.block].Kind
			if kind != mdparse.KTable && kind != mdparse.KCode {
				continue
			}
			if it.w <= m.room || it.x >= 0 || it.w+it.x <= m.room {
				t.Fatalf("block %v has width %d at offset %d with %d prose columns", kind, it.w, it.x, m.room)
			}
			left, right := m.col+it.x-m.page, m.w-(m.col+it.x+it.w)
			off := 2*(m.col+it.x) + it.w - (2*m.col + m.room)
			if left < 3 || right < 3 || (off < -1 || off > 1) && left != 3 && right != 3 {
				t.Fatalf("margins %d and %d, %d off the prose center", left, right, off)
			}
			if it.diagram != "" {
				drawings++
				if it.art {
					m.selectItem(i, true)
					if frame := view(m); !strings.Contains(frame, "RIGHT") || strings.Contains(frame, "wider than the pane") {
						t.Fatalf("cropped drawing:\n%s", frame)
					}
					m.scr.flush()
					m.event(event{mouse: "press", x: m.col + it.x + it.w - 2, y: headRows + it.off - m.top + 1})
					if m.zoom == nil {
						t.Fatal("right edge of diagram did not open it")
					}
					press(m, "esc")
				}
			} else if kind == mdparse.KTable {
				tables++
			} else {
				code++
			}
		}
		if drawings != 2 || tables != 2 || code != 1 {
			t.Fatalf("got %d drawings, %d table rows, %d listings", drawings, tables, code)
		}
	}
	m.resize(60, 24)
	for i, it := range m.items {
		if !it.art {
			continue
		}
		m.selectItem(i, true)
		if !strings.Contains(view(m), "wider than the pane") {
			t.Fatal("missing overflow hint")
		}
		press(m, "enter", "l")
		if m.zoom == nil || m.zoom.x == 0 {
			t.Fatal("cannot pan oversized drawing")
		}
	}
}

func TestLongFileShowsAtOnce(t *testing.T) {
	src := strings.Repeat("# Part\n\nsome words here\n\n", 800) + "the very end"
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := filepath.Join(t.TempDir(), "long.md")
	os.WriteFile(f, []byte(src), 0o600)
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
	if m.partial || len(m.sections) != 800 || m.cur != 2 {
		t.Errorf("partial=%v, %d sections, cursor %d", m.partial, len(m.sections), m.cur)
	}
	m = start()
	press(m, "G")
	if it := m.current(); m.partial || !strings.Contains(it.plain, "the very end") {
		t.Errorf("G went to %q", it.plain)
	}
	work(m)
	if it := m.current(); !strings.Contains(it.plain, "the very end") {
		t.Errorf("then moved to %q", it.plain)
	}
	m = start()
	press(m, "j", "c", "?why", "enter")
	work(m)
	if r, _ := review.Load(f); len(r.Comments) != 1 || r.Comments[0].Lost || r.Baseline == nil || *r.Baseline != src {
		t.Errorf("%+v", r.Comments)
	}
	if m = start(); m.partial {
		work(m)
	}
	if len(m.rev.Comments) != 1 || m.rev.Comments[0].Lost {
		t.Error("the comment is gone after opening again")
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

func TestExportKey(t *testing.T) {
	m := open(t, sample)
	press(m, "E")
	if !strings.HasPrefix(m.msg, "There are no") {
		t.Error(m.msg)
	}
	press(m, "c", "?why", "enter", "E", "E")
	for _, name := range []string{"doc.review.md", "doc.review-2.md"} {
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(m.path), name)); err != nil || !strings.Contains(string(b), "why") {
			t.Errorf("%v %s", err, b)
		}
	}
}

func TestDecide(t *testing.T) {
	m := open(t, sample)
	for _, c := range []struct{ key, want string }{
		{"a", "approved"}, {"R", "changes requested"}, {"R", "no open comments"}, {"R", "changes requested"}, {"a", "approved"}, {"a", "no open comments"},
	} {
		if press(m, c.key); m.rev.Verdict(m.src) != c.want {
			t.Errorf("after %s: %s, want %s", c.key, m.rev.Verdict(m.src), c.want)
		}
	}
	press(m, "R")
	review.Wait(m.path, func() error { press(m, "S", "split it in two", "enter"); return nil })
	r, _ := review.Load(m.path)
	if r.Submitted == nil || !strings.Contains(r.Submitted.Text, "# Review: changes requested") || !strings.Contains(r.Submitted.Text, "split it in two") {
		t.Errorf("%+v", r.Submitted)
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

func TestReadingWidth(t *testing.T) {
	m := open(t, strings.Repeat(sample, 8))
	m.resize(160, 40)
	press(m, "]", "J")
	start, end := m.selected()
	for _, width := range []int{40, 80, 160} {
		m.resize(width, 40)
		if a, b := m.selected(); a != start || b != end {
			t.Fatalf("resize to %d changed selection from %d-%d to %d-%d", width, start, end, a, b)
		}
	}
	full := m.room
	press(m, "+")
	if m.room >= full || loadLook().Zoom != 1 {
		t.Fatalf("text fallback width %d, saved zoom %d", m.room, loadLook().Zoom)
	}
	if a, b := m.selected(); a != start || b != end {
		t.Fatal("reflow lost the selection")
	}
	press(m, "====")
	if m.look.percent() != 200 {
		t.Fatal("upper zoom limit")
	}
	press(m, "------")
	if m.look.percent() != 75 {
		t.Fatal("lower zoom limit")
	}
	press(m, "0")
	if m.room != full || loadLook().Zoom != 0 {
		t.Fatal("reset")
	}
	press(m, "c", "+-0=")
	if m.edit.value() != "+-0=" || m.look.Zoom != 0 {
		t.Fatal("width keys intercepted typing")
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

func TestEmptyCommentEdit(t *testing.T) {
	m := open(t, sample)
	press(m, "c", "x", "enter", "e", "backspace", "enter")
	if !m.msgErr || len(m.rev.Comments) != 1 || m.rev.Comments[0].Body != "x" {
		t.Fatalf("empty edit: %q, %v", m.msg, m.rev.Comments)
	}
}

func TestDeletedCommentDuringEdit(t *testing.T) {
	m := open(t, sample)
	press(m, "c", "original", "enter", "e", " added")
	if _, err := review.Update(m.path, func(r *review.Review) error { r.Comments = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	press(m, "enter")
	if !m.msgErr || !strings.Contains(m.msg, "no comment") {
		t.Fatal(m.msg)
	}
	r, err := review.Load(m.path)
	if err != nil || len(r.Comments) != 0 {
		t.Fatalf("review after edit: %v, %v", r, err)
	}
}
