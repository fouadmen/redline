package review

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"redline/internal/mdparse"
)

const doc = `# Plan

Intro text for the plan.

## Storage

We keep one file per document in a state directory.

- first item about locks
- second item about renames

| Key | Use |
|-----|-----|
| j   | down |
| k   | up |

## Rollout

Ship it on Friday after the review.
`

func TestSync(t *testing.T) {
	line := func(s, sub string) int { return 1 + strings.Count(s[:strings.Index(s, sub)], "\n") }
	for _, c := range []struct {
		name, at, edit string
		want           string
		edited         bool
	}{
		{"unchanged", "We keep one", "", "We keep one", false},
		{"lines added above", "We keep one", "# Plan=># Plan\n\nMore\n\nAnd more", "We keep one", false},
		{"text edited", "We keep one", "one file per document in a=>one JSON file per document in the", "We keep one JSON", true},
		{"table row edited", "| k   | up", "| k   | up |=>| k   | up, or back |", "| k   | up, or", true},
		{"list item edited and moved", "- second item", "- first item about locks\n- second item about renames=>- second item about atomic renames\n- first item about locks", "- second item about atomic", true},
		{"removed", "We keep one", "We keep one file per document in a state directory.\n=>", "", false},
		{"rewritten", "Ship it on", "Ship it on Friday after the review.=>Nothing here is the same any longer, sorry.", "", false},
		{"file emptied", "Ship it on", doc + "=>", "", false},
	} {
		r := &Review{}
		n := line(doc, c.at)
		k := r.Add(mdparse.Parse(doc), n, n, You, "! fix", nil)
		after := doc
		if old, new, ok := strings.Cut(c.edit, "=>"); ok {
			if after = strings.Replace(doc, old, new, 1); after == doc {
				t.Fatalf("%s: the edit did nothing", c.name)
			}
		}
		d := mdparse.Parse(after)
		r.Sync(d)
		if c.want == "" {
			if !k.Lost || k.Start != n {
				t.Errorf("%s: want lost at %d, got line %d lost=%v", c.name, n, k.Start, k.Lost)
			}
			if r.Sync(mdparse.Parse(doc)); k.Lost {
				t.Errorf("%s: still lost after the text came back", c.name)
			}
			continue
		}
		if k.Lost || k.Start != line(after, c.want) || (k.Anchor != "") != c.edited {
			t.Errorf("%s: at %d lost=%v anchor=%q, want line %d", c.name, k.Start, k.Lost, k.Anchor, line(after, c.want))
		}
	}
}

func TestSyncDuplicates(t *testing.T) {
	src := "- yes\n- no\n- yes\n- maybe\n- yes"
	r := &Review{}
	c := r.Add(mdparse.Parse(src), 3, 3, You, "x", nil)
	r.Sync(mdparse.Parse("new\n\n" + src))
	if c.Start != 3 && c.Start != 5 {
		t.Errorf("moved to %d", c.Start)
	}
}

func TestStore(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := filepath.Join(t.TempDir(), "a b's.md")
	os.WriteFile(f, []byte(doc), 0o600)
	d := mdparse.Parse(doc)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := Update(f, func(r *Review) error { r.Add(d, 3, 3, You, "?why", nil); return nil }); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	r, err := Load(f)
	if err != nil || len(r.Comments) != 20 || r.Comments[19].ID != "c20" || r.Comments[0].Severity != "question" {
		t.Fatalf("%v, %d comments", err, len(r.Comments))
	}
	if len(All()) != 1 || len(r.Unsent()) != 20 {
		t.Errorf("all %d, unsent %d", len(All()), len(r.Unsent()))
	}
	c := r.Comments[0]
	c.Reply("agent", "because")
	if !c.Sent {
		t.Error("an agent's reply must not make the comment unsent")
	}
	c.Reply(You, "not convinced")
	if c.Sent {
		t.Error("your reply must be sent")
	}
	if Asked(f) {
		t.Error("nobody asked yet")
	}
	Wait(f, func() error {
		if !Asked(f) {
			t.Error("the waiting ask is not seen")
		}
		return nil
	})
	os.WriteFile(File(f), []byte("{broken"), 0o600)
	if _, err := Update(f, func(*Review) error { return nil }); err == nil {
		t.Error("a damaged file must not be overwritten")
	}
}

func TestSeverity(t *testing.T) {
	for in, want := range map[string]string{
		"!! stop": "blocker:stop", "!fix": "issue:fix", "? why": "question:why", "~ nit": "nit:nit",
		"+nice": "praise:nice", " plain ": "note:plain", "?": "note:?", "!!": "issue:!",
	} {
		s, b := ParseSeverity(in)
		if s+":"+b != want {
			t.Errorf("%q: got %s:%s, want %s", in, s, b, want)
		}
	}
}

func TestDiff(t *testing.T) {
	old := strings.Split("a\nb\nc\nd\ne", "\n")
	for _, c := range []struct{ new, want string }{
		{"a b c d e", ""},
		{"a B c d e", "2-2 [b]>[B]"},
		{"a c d e", "2-1 [b]>[]"},
		{"a b c d e f", "6-6 []>[f]"},
		{"x a b c e", "1-1 []>[x] 5-4 [d]>[]"},
		{"", "1-1 [a b c d e]>[]"},
	} {
		got := ""
		for _, h := range Hunks(old, strings.Split(c.new, " ")) {
			got += fmt.Sprintf("%d-%d %v>%v ", h.Start, h.End, h.Old, h.New)
		}
		if strings.TrimSpace(got) != c.want {
			t.Errorf("%q: got %s want %s", c.new, got, c.want)
		}
	}
	if h := (Hunk{Start: 4, End: 3}); !h.Touches(4, 6) || h.Touches(1, 3) {
		t.Error("a removal shows on the line after it")
	}
	got := ""
	for _, op := range WordDiff("We keep one file per document", "We keep one JSON file per project") {
		got += fmt.Sprintf("%c[%s]", op.Kind, strings.Join(op.Text, ""))
	}
	if want := "=[We keep one ]+[JSON ]=[file per ]-[document]+[project]"; got != want {
		t.Errorf("got %s want %s", got, want)
	}
}

func TestLint(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "other file.md"), []byte("# There\n<a id=\"spot\"></a>\n"), 0o600)
	src := strings.Join([]string{
		"# One",
		"### Jump",
		"[ok](other%20file.md#there) [ok](other%20file.md#spot) [ok](#one) [ok](https://x.y/z)",
		"[a](gone.md) [b](other%20file.md#nope) [c](#nope)",
		"",
		"# Two",
		"TODO write this, not `TODO` in code, by <date> or <br> <file, line>",
		"",
		"![](x.png)",
		"",
		"| a | b |",
		"|---|---|",
		"| `x|y` | z |",
		"",
		"```",
		"TODO",
	}, "\n")
	got := ""
	for _, f := range Lint(filepath.Join(dir, "a.md"), mdparse.Parse(src)) {
		got += fmt.Sprintf("%d %s\n", f.Line, f.Msg)
	}
	want := `2 heading jumps from level 1 to 3
4 link to a missing file: gone.md
4 link to a missing heading: other%20file.md#nope
4 link to a missing heading: #nope
6 second top-level heading, the first is on line 1
7 TODO left in the text
7 GitHub hides <date>, it looks like an HTML tag
9 image without alt text
9 link to a missing file: x.png
13 row has 3 cells, the header has 2. Write a literal pipe as \|
15 code fence is never closed
`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDocsChanged(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	dir := filepath.Join(root, "sub dir")
	os.Mkdir(dir, 0o700)
	write := func(name, s string) string {
		f := filepath.Join(dir, name)
		os.WriteFile(f, []byte(s), 0o600)
		return f
	}
	changed := func() string {
		var names []string
		for _, d := range Docs(dir) {
			if d.Changed {
				names = append(names, d.Name)
			}
		}
		slices.Sort(names)
		return strings.Join(names, " ")
	}
	write("same.md", "a")
	write("edited.md", "a")
	seen := write("seen.md", "a")
	if got := changed(); got != "" {
		t.Errorf("without Git or a review, nothing is known to have changed: %s", got)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	write("edited.md", "b")
	write("new é.md", "b")
	write("seen.md", "b")
	if got := changed(); got != "edited.md new é.md seen.md" {
		t.Errorf("by Git: %s", got)
	}
	Delivered(seen, "b", nil)
	if got := changed(); got != "edited.md new é.md" {
		t.Errorf("after a review: %s", got)
	}
}

func TestExport(t *testing.T) {
	d := mdparse.Parse(doc)
	r := &Review{Path: "/tmp/it's.md"}
	sug := "```\nx\n```"
	r.Add(d, 7, 7, You, "!! too vague", &sug)
	r.Add(d, 14, 15, You, "+ nice", nil).Reply("agent", "thanks")
	out := r.Export(doc, " overall fine ", r.Open())
	for _, want := range []string{
		"# Review: changes requested", "2 comments (1 blocker, 1 praise)", "\noverall fine\n",
		"## c1 · blocker · line 7", "Section: Plan › Storage", "> We keep one file", "````markdown\n```\nx\n```\n````",
		`redline resolve '/tmp/it'\''s.md' ID`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	r.Approved = Hash(doc)
	if v := r.Verdict(doc); v != "approved, with comments" {
		t.Error(v)
	}
	if v := r.Verdict(doc + "x"); v != "changes requested" {
		t.Error("an edit must void the approval, got", v)
	}
}

func TestDeletionAnchors(t *testing.T) {
	old := []string{"a", "b", "c"}
	for i := range old {
		newLines := slices.Delete(slices.Clone(old), i, i+1)
		changes := Hunks(old, newLines)
		if len(changes) != 1 {
			t.Fatalf("removed %q, got %v", old[i], changes)
		}
		h := changes[0]
		for line := 1; line <= len(old); line++ {
			if h.Touches(line, line) != (line == i+1) {
				t.Errorf("removed %q, wrong anchor at %d for %v", old[i], line, h)
			}
		}
	}
}
