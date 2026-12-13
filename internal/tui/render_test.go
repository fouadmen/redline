package tui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"redline/internal/mdparse"
	"redline/internal/review"
)

func render(src string, w int) (*renderer, []unit, string) {
	r := &renderer{doc: mdparse.Parse(src), t: themes[len(themes)-1], room: w, wide: w}
	us := r.units()
	var out []string
	for _, u := range us {
		for range u.gap {
			out = append(out, "")
		}
		for _, l := range u.lines {
			out = append(out, strings.ReplaceAll(l.String(), pad, ""))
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

// Whatever the width, nothing may be cut off and no word may go missing.
func TestRenderKeepsEverything(t *testing.T) {
	files, _ := filepath.Glob("../../../docs/*.md")
	more, _ := filepath.Glob("../../../temp_docs/*.md")
	files = append(files, append(more, "../../README.md")...)
	squash := func(s string) string { return regexp.MustCompile(`[\s\x1f│─┼╭━]+`).ReplaceAllString(s, "") }
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, w := range []int{40, 83, 160} {
			r, us, _ := render(string(src), w)
			for _, u := range us {
				for _, l := range u.lines {
					if l.w > w || l.w != width(l.String()) {
						t.Fatalf("%s:%d at %d is %d wide, says %d: %q", f, u.start, w, width(l.String()), l.w, l.String())
					}
				}
			}
			// Tables interleave their cells, so compare the other blocks only.
			for i, b := range r.doc.Blocks {
				if b.Kind != mdparse.KParagraph && b.Kind != mdparse.KListItem {
					continue
				}
				for _, u := range us {
					if u.block == i {
						got := ""
						for _, l := range u.lines {
							got += l.String()
						}
						got = squash(got)
						if want := squash(r.doc.PlainOf(b)); !strings.Contains(strings.ReplaceAll(got, "▍", ""), want) {
							t.Fatalf("%s:%d at %d lost text\n got %s\nwant %s", f, b.Start, w, got, want)
						}
					}
				}
			}
			for name, us := range map[string][]unit{"source": r.source(), "diff": r.diff(review.Hunks(nil, r.doc.Lines))} {
				var all string
				for _, u := range us {
					for _, l := range u.lines {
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

func TestDiffView(t *testing.T) {
	old := strings.Split("a\nb\nc\nd\ne\nf\ng\nkeep one thing here\nz", "\n")
	src := "a\nb\nc\nd\ne\nf\ng\nkeep two things here\nz\nnew"
	r := &renderer{doc: mdparse.Parse(src), t: themes[0], room: 60, wide: 60}
	var got []string
	for _, u := range r.diff(review.Hunks(old, r.doc.Lines)) {
		got = append(got, u.lines[0].String())
	}
	want := " ⋯ 5 unchanged lines| 6  f| 7  g| 8  keep one thingtwo things here| 9  z|10  new"
	if strings.TrimSpace(strings.Join(got, "|")) != strings.TrimSpace(want) {
		t.Errorf("got  %s\nwant %s", strings.Join(got, "|"), want)
	}
}

func TestHighlightKeepsLines(t *testing.T) {
	for _, code := range []string{"", "\n", "x\n\n", "a\nb", "func x() {\n\n}\n", "a \"open\n`more\n/* x\n*/ y", "\"\"\"doc\nend\"\"\" x", "<a b=\"c\nd <!-- e\nf --> g", "key: [1, \"x\"]\n- a: b # c", "it's --flag $HOME 'q'"} {
		for _, lang := range []string{"", "go", "yaml", "markdown", "nope", "json", "python", "sh", "html", "diff", "sql", "css", "lua"} {
			var got []string
			for _, l := range highlight(strings.Split(code, "\n"), lang, themes[0]) {
				s := ""
				for _, p := range l {
					s += p.text
				}
				got = append(got, s)
			}
			if strings.Join(got, "\n") != code {
				t.Errorf("%s %q became %q", lang, code, strings.Join(got, "\n"))
			}
		}
	}
}

func TestNarrowTableKeepsEachSourceRow(t *testing.T) {
	source := "| A | B | C | D | E | F |\n|---|---|---|---|---|---|\n| alpha | beta | gamma | delta | 日本語 | [jump](#more) |"
	_, units, _ := render(source, 20)
	if len(units) != 2 || units[1].start != 3 || len(units[1].links) != 1 {
		t.Fatalf("table rows %+v", units)
	}
	for _, u := range units {
		for _, l := range u.lines {
			if l.w > 20 {
				t.Fatalf("row is too wide: %q", l.String())
			}
		}
	}
	for _, word := range []string{"alpha", "beta", "gamma", "delta", "日本語", "jump"} {
		if !strings.Contains(units[1].plain, word) {
			t.Fatalf("missing %q from row: %s", word, units[1].plain)
		}
	}
}
