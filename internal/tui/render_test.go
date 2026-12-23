package tui

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"redline/internal/mdparse"
	"redline/internal/review"
)

func render(src string, w int) (*renderer, []unit, string) {
	doc := mdparse.Parse(src)
	r := &renderer{book: doc.Book, t: themes[len(themes)-1], room: w, wide: w}
	us := r.unitsOf(nil, doc.Blocks, true)
	var out []string
	var above *mdparse.Block
	for _, u := range us {
		if above != nil && above != u.block {
			for range gapBetween(above, u.block) {
				out = append(out, "")
			}
		}
		above = u.block
		for _, l := range r.draw(&u) {
			out = append(out, strings.ReplaceAll(l.String(), string(inlineCodePadding), ""))
		}
	}
	return r, us, strings.Join(out, "\n")
}

func TestRender(t *testing.T) {
	for _, c := range []struct {
		src  string
		w    int
		want string
	}{
		{"one two three four", 16, "one two three\nfour"},
		{"日本語の文章です。テストをする", 16, "日本語の文章で\nす。テストをする"},
		{"averyveryverylongword x", 18, "averyveryverylongw\nord x"},
		{"a  \nb", 20, "a\nb"},
		{"1. a\n   - bbb ccc ddd eee fff\n2. [x] z", 21, "1. a\n   ◦ bbb ccc ddd eee\n     fff\n✓ z"},
		{"> [!NOTE]\n> text", 20, "▍ ● Note\n▍ text"},
		{"- > q\n\n  ```go\n  x\n  ```", 20, "• ▍ q\n\n  ╭ go\n  │ x"},
		{"| a | bb |\n|---|--:|\n| x | 1 |\n| y | 22 |", 20, " a  bb\n───────\n x   1\n y  22"},
		{"| key | text |\n|--|--|\n| k | long cell here |\n| l | z |", 15, " key  text\n────────────────\n k    long cell\n      here\n l    z"},
		{"a\x1b]52;c;evil\x07b", 40, "a�]52;c;evil�b"},
		{"see `x` and\n\n---", 20, "see x and\n\n───────  ◆  ───────"},
		{"", 10, ""},
	} {
		_, _, got := render(c.src, c.w)
		got = regexp.MustCompile(` +\n`).ReplaceAllString(got+"\n", "\n")
		if got != c.want+"\n" {
			t.Errorf("%q at %d\n got:\n%s\nwant:\n%s", c.src, c.w, got, c.want)
		}
	}
}

func TestRenderKeepsEverything(t *testing.T) {
	squash := func(s string) string { return regexp.MustCompile(`[\s\x1f│─┼╭━]+`).ReplaceAllString(s, "") }
	for _, f := range []string{"../../README.md", "../testdata/review.txt"} {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range []int{40, 83, 160} {
			r, us, _ := render(string(src), w)
			for _, u := range us {
				for _, l := range r.draw(&u) {
					if l.w > w || l.w != width(l.String()) {
						t.Fatalf("%s:%d at %d is %d wide, says %d: %q", f, u.start, w, width(l.String()), l.w, l.String())
					}
				}
			}
			for _, b := range mdparse.Parse(string(src)).Blocks {
				if b.Kind != mdparse.KParagraph && b.Kind != mdparse.KListItem {
					continue
				}
				for _, u := range us {
					if u.block.Start == b.Start && u.block.Kind == b.Kind {
						got := ""
						for _, l := range r.draw(&u) {
							got += l.String()
						}
						got = squash(got)
						if want := squash(r.book.PlainOf(b)); !strings.Contains(strings.ReplaceAll(got, "▍", ""), want) {
							t.Fatalf("%s:%d at %d lost text\n got %s\nwant %s", f, b.Start, w, got, want)
						}
					}
				}
			}
			for name, us := range map[string][]unit{"source": r.sourceUnits(1, r.book.Lines.Len()), "diff": r.diff(review.Hunks(mdparse.NewText(""), r.book.Lines))} {
				var all string
				for _, u := range us {
					for _, l := range r.draw(&u) {
						if l.w > w {
							t.Fatalf("%s %s:%d is too wide", name, f, u.start)
						}
						all += l.String()
					}
				}
				if len(squash(all)) < len(squash(string(src))) {
					t.Fatalf("%s of %s lost text", name, f)
				}
			}
		}
	}
}
