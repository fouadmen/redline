package mdparse

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

func dump(src string) string {
	d := Parse(src)
	var out []string
	for _, b := range d.Blocks {
		var path string
		for _, c := range b.Path {
			switch {
			case c.Kind != CItem:
				path += ">"
			case c.First:
				path += c.Marker
			default:
				path += "_"
			}
		}
		body := fmt.Sprintf("%q", b.Text)
		switch b.Kind {
		case KCode, KHTML, KFrontMatter:
			body = fmt.Sprintf("%s%q", b.Lang, b.Code)
		case KTable:
			body = fmt.Sprintf("%q %q", b.Header, b.Rows)
		case KHeading:
			body = fmt.Sprintf("%d %q", b.Level, b.Text)
		case KRefDef:
			body = b.Label + "=" + b.URL
		case KRule:
			body = ""
		}
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s %s %d-%d %s", path, b.Kind, b.Start, b.End, body)))
	}
	return strings.Join(out, "\n")
}

func TestBlocks(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"a | b\n---\ntext", "heading 1-2 2 \"a | b\"\nparagraph 3-3 \"text\""},
		{"| a |\n|---|\n| x |", `table 1-3 ["a"] [["x"]]`},
		{"a | b\n--|--\n`x\\|y` | z", "table 1-3 [\"a\" \"b\"] [[\"`x|y`\" \"z\"]]"},
		{"one  \ntwo\\\nthree\nfour", `paragraph 1-4 "one  \ntwo\\\nthree\nfour"`},
		{"- ```\n  code\n  ```\n- b\n\npara", "- code 1-3 [\"code\"]\n- list item 4-4 \"b\"\nparagraph 6-6 \"para\""},
		{"- a\n\n  ```go\n  x\n  ```\n\n  after\n- b", "- list item 1-1 \"a\"\n_ code 3-5 go[\"x\"]\n_ paragraph 7-7 \"after\"\n- list item 8-8 \"b\""},
		{"- a\n  > q\n  > r", "- list item 1-1 \"a\"\n_> paragraph 2-3 \"q\\nr\""},
		{"> - a\n> - b\nlazy", ">- list item 1-1 \"a\"\n>- list item 2-3 \"b\\nlazy\""},
		{"1. a\n   - b\n     - c\n2. d", "1. list item 1-1 \"a\"\n_- list item 2-2 \"b\"\n__- list item 3-3 \"c\"\n2. list item 4-4 \"d\""},
		{"- - x", `-- list item 1-1 "x"`},
		{"-\n- b", "- list item 1-1 \"\"\n- list item 2-2 \"b\""},
		{"- [ ] open\n- [x] done", "- list item 1-1 \"open\"\n- list item 2-2 \"done\""},
		{"- a\n| x | y |\n|---|---|\n| 1 | 2 |", "- list item 1-1 \"a\"\ntable 2-4 [\"x\" \"y\"] [[\"1\" \"2\"]]"},
		{"- ```\n  x\ntext", "- code 1-2 [\"x\"]\nparagraph 3-3 \"text\""},
		{"```\nnever\nclosed\n\n", `code 1-3 ["never" "closed"]`},
		{"para\n    not code\n\n    code\n\n\n    more", "paragraph 1-2 \"para\\nnot code\"\ncode 4-7 [\"code\" \"\" \"\" \"more\"]"},
		{"---\ntitle: x\n---\n# H", "front matter 1-3 yaml[\"title: x\"]\nheading 4-4 1 \"H\""},
		{"---\n\nnot yaml\n\n---", "rule 1-1\nparagraph 3-3 \"not yaml\"\nrule 5-5"},
		{"<kbd>X</kbd> inline", `paragraph 1-1 "<kbd>X</kbd> inline"`},
		{"<details>\n<summary>S</summary>\n\nbody", "hidden 1-1 \"\"\n> title 2-2 \"S\"\n> paragraph 4-4 \"body\""},
		{"<!-- a\n\nb -->\nx", "hidden 1-3 \"\"\nparagraph 4-4 \"x\""},
		{"[a]: http://x\n[^1]: note", "reference 1-1 a=http://x\n> paragraph 2-2 \"note\""},
		{"\xef\xbb\xbf# bom\r\ntext", "heading 1-1 1 \"bom\"\nparagraph 2-2 \"text\""},
		{"text\n2. not a list", "paragraph 1-2 \"text\\n2. not a list\""},
		{"- a\n\n\n  b\n\nc", "- list item 1-1 \"a\"\n_ paragraph 4-4 \"b\"\nparagraph 6-6 \"c\""},
		{"", ""},
	} {
		if got := dump(c.src); got != c.want {
			t.Errorf("%q\n got: %s\nwant: %s", c.src, strings.ReplaceAll(got, "\n", "\n      "), strings.ReplaceAll(c.want, "\n", "\n      "))
		}
	}
}

func TestSlugs(t *testing.T) {
	d := Parse("# A & B\n# A & B\n## `code` §1. 日本語_x-y")
	got := ""
	for _, i := range d.Headings() {
		got += d.Blocks[i].Slug + " "
	}
	if want := "a--b a--b-1 code-1-日本語_x-y "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func checkCoverage(t *testing.T, name, src string) {
	d := ParseFile(name, src)
	seen := make([]int, d.Lines.Len()+2)
	last := 1
	for _, b := range d.Blocks {
		if b.Start < last {
			t.Fatalf("%s: the block at %d comes after one at %d", name, b.Start, last)
		}
		last = b.Start
		if b.Start < 1 || b.End > d.Lines.Len() || b.Start > b.End {
			t.Fatalf("%s: bad range %d-%d of %d lines", name, b.Start, b.End, d.Lines.Len())
		}
		for n := b.Start; n <= b.End; n++ {
			seen[n]++
		}
	}
	for k, l := range d.Lines.Slice(0, d.Lines.Len()) {
		if strings.TrimSpace(strings.NewReplacer(">", "", "\ufeff", "").Replace(l)) != "" && (seen[k+1] == 0 || seen[k+1] > 1 && !strings.Contains(src, "<")) {
			t.Fatalf("%s:%d is in %d blocks: %q", name, k+1, seen[k+1], l)
		}
	}
}

func checkPages(t *testing.T, name, src string) {
	t.Helper()
	whole := outline(ParseFile(name, src))
	book := openInPages(name, src, 1)
	if paged := outline(book.Pages(0, book.PageCount())); paged != whole {
		t.Fatalf("%s in %d pages\n got: %s\nwant: %s\nsource: %q", name, book.PageCount(), paged, whole, src)
	}
	lines := 0
	for page := range book.PageCount() {
		first, last := book.PageLines(page)
		if first != lines+1 {
			t.Fatalf("page %d starts at line %d, after %d", page, first, lines)
		}
		lines = last
		for _, b := range book.Pages(page, page+1).Blocks {
			if b.Start < first || b.End > last {
				t.Fatalf("page %d holds lines %d-%d, but a block has %d-%d", page, first, last, b.Start, b.End)
			}
		}
	}
	if lines != book.Lines.Len() {
		t.Fatalf("the pages end at line %d of %d", lines, book.Lines.Len())
	}
}

func TestPagesReadLikeTheWhole(t *testing.T) {
	for _, file := range []string{"commonmark", "gfm"} {
		var all strings.Builder
		for _, c := range specCases(t, "testdata/"+file+".json") {
			checkPages(t, "a.md", c.MD)
			checkPages(t, "a.mdx", c.MD)
			all.WriteString(c.MD + "\n\n")
		}
		checkPages(t, file, all.String())
	}
}

func FuzzCoverage(f *testing.F) {
	for _, s := range []string{"- a\n  > q\n\n  ```\nx", "> - ```\n> x\ny", "a|b\n-|-\n1|2\n- c", "1. \n\n   x\n===", "<pre>\n\n</pre>", "*a **b* c**",
		"<details>\n<summary>a</summary>\n\n- <li>x\n\n</details>", "<table><tr><td>a\n\n<td rowspan=2>b</table>", "> [!tip]- x\n> :::note\n> $$\n> x\n> $$",
		"import a\n\n<Tabs items={['a']}>\n<Tab>\n  - {1 +\n  2}\n</Tab>", "a\n: b\n\n[^1]: - c\n    :::", "!!! note \"x\"\n    === \"a\"\n        b"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, name := range []string{"fuzz.md", "fuzz.mdx"} {
			checkCoverage(t, name, s)
			checkPages(t, name, s)
			d := ParseFile(name, s)
			for _, b := range d.Blocks {
				ParseInline(b.Text, d.Refs)
				d.BlockLinks(b)
			}
			if !reflect.DeepEqual(noDetail, Detail{}) {
				t.Fatal("a block wrote into the detail that plain blocks share")
			}
		}
	})
}

func TestCoverageOfRealFiles(t *testing.T) {
	for _, f := range []string{"../../README.md", "../testdata/review.txt"} {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		checkCoverage(t, f, string(src))
	}
}

func TestAnchorsOfRepeatedHeadings(t *testing.T) {
	b := Open("a.md", "# Setup\n\n# Setup\n\n# Setup-1\n\n# Named {#here}\n\n# Setup\n\n"+strings.Repeat("# Again\n", 70_000))
	for slug, want := range map[string]int{"setup": 1, "setup-1": 3, "here": 7, "setup-2": 9, "again": 11, "again-1": 12, "again-69999": 70_010} {
		if line, ok := b.LineOfAnchor(slug); !ok || line != want {
			t.Errorf("%s is at line %d (found: %v), want %d", slug, line, ok, want)
		}
	}
	for _, slug := range []string{"named", "again-70000", "again-01", "setup-", "-", ""} {
		if line, ok := b.LineOfAnchor(slug); ok {
			t.Errorf("%q should lead nowhere, not to line %d", slug, line)
		}
	}
}
