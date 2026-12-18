package review

import (
	"os"
	"path/filepath"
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
	if err := os.WriteFile(f, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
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
	if err := Wait(f, func() error {
		if !Asked(f) {
			t.Error("the waiting ask is not seen")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(File(f), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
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

func BenchmarkLocateLost(b *testing.B) {
	d := mdparse.Parse(strings.Repeat(doc, 250))
	for b.Loop() {
		Locate(d, 2500, 2501, "nothing like this is in the file at all\nnot even close")
	}
}
