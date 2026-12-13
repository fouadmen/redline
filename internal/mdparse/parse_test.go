package mdparse

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dump prints blocks compactly: containers, kind, lines, content.
func dump(src string) string {
	d := Parse(src)
	var out []string
	for _, b := range d.Blocks {
		var path string
		for _, c := range b.Path {
			switch {
			case c.Quote:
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
		{"one  \ntwo\\\nthree\nfour", `paragraph 1-4 "one  \ntwo  \nthree four"`},
		{"- ```\n  code\n  ```\n- b\n\npara", "- code 1-3 [\"code\"]\n- list item 4-4 \"b\"\nparagraph 6-6 \"para\""},
		{"- a\n\n  ```go\n  x\n  ```\n\n  after\n- b", "- list item 1-1 \"a\"\n_ code 3-5 go[\"x\"]\n_ paragraph 7-7 \"after\"\n- list item 8-8 \"b\""},
		{"- a\n  > q\n  > r", "- list item 1-1 \"a\"\n_> paragraph 2-3 \"q r\""},
		{"> - a\n> - b\nlazy", ">- list item 1-1 \"a\"\n>- list item 2-3 \"b lazy\""},
		{"1. a\n   - b\n     - c\n2. d", "1. list item 1-1 \"a\"\n_- list item 2-2 \"b\"\n__- list item 3-3 \"c\"\n2. list item 4-4 \"d\""},
		{"- - x", `-- list item 1-1 "x"`},
		{"-\n- b", "- list item 1-1 \"\"\n- list item 2-2 \"b\""},
		{"- [ ] open\n- [x] done", "- list item 1-1 \"open\"\n- list item 2-2 \"done\""},
		{"- a\n| x | y |\n|---|---|\n| 1 | 2 |", "- list item 1-1 \"a\"\ntable 2-4 [\"x\" \"y\"] [[\"1\" \"2\"]]"},
		{"- ```\n  x\ntext", "- code 1-2 [\"x\"]\nparagraph 3-3 \"text\""},
		{"```\nnever\nclosed\n\n", `code 1-3 ["never" "closed"]`},
		{"para\n    not code\n\n    code\n\n\n    more", "paragraph 1-2 \"para not code\"\ncode 4-7 [\"code\" \"\" \"\" \"more\"]"},
		{"---\ntitle: x\n---\n# H", "front matter 1-3 yaml[\"title: x\"]\nheading 4-4 1 \"H\""},
		{"---\n\nnot yaml\n\n---", "rule 1-1\nparagraph 3-3 \"not yaml\"\nrule 5-5"},
		{"<kbd>X</kbd> inline", `paragraph 1-1 "<kbd>X</kbd> inline"`},
		{"<details>\n<summary>S</summary>\n\nbody", "html 1-2 [\"<details>\" \"<summary>S</summary>\"]\nparagraph 4-4 \"body\""},
		{"<!-- a\n\nb -->\nx", "html 1-3 [\"<!-- a\" \"\" \"b -->\"]\nparagraph 4-4 \"x\""},
		{"[a]: http://x\n[^1]: note", "reference 1-1 a=http://x\nparagraph 2-2 \"[^1]: note\""},
		{"\xef\xbb\xbf# bom\r\ntext", "heading 1-1 1 \"bom\"\nparagraph 2-2 \"text\""},
		{"text\n2. not a list", `paragraph 1-2 "text 2. not a list"`},
		{"- a\n\n\n  b\n\nc", "- list item 1-1 \"a\"\n_ paragraph 4-4 \"b\"\nparagraph 6-6 \"c\""},
		{"", ""},
	} {
		if got := dump(c.src); got != c.want {
			t.Errorf("%q\n got: %s\nwant: %s", c.src, strings.ReplaceAll(got, "\n", "\n      "), strings.ReplaceAll(c.want, "\n", "\n      "))
		}
	}
}

func TestInline(t *testing.T) {
	names := []struct {
		s Style
		n string
	}{{SBold, "b"}, {SItalic, "i"}, {SCode, "c"}, {SStrike, "s"}, {SLink, "a"}, {SImage, "img"}, {SHTML, "html"}, {SBreak, "br"}, {SFootnote, "fn"}}
	refs := map[string]string{"ref": "r.md"}
	for _, c := range []struct{ src, want string }{
		{"*a **b** c*", "i(a )bi(b)i( c)"},
		{"**a *b* c** d_e_f ~~x~~", "b(a )bi(b)b( c)( d_e_f )s(x)"},
		{"***x***", "bi(x)"},
		{"2 * 3 * 4 and ~100", "(2 * 3 * 4 and ~100)"},
		{"**重要**です", "b(重要)(です)"},
		{"**see [x](y.md \"t\")**", "b(see )ba(x<y.md>)"},
		{"[**b** t](u)", "ba(b<u>)a( t<u>)"},
		{"`a *b* c` \\*x\\*", "c(a *b* c)( *x*)"},
		{"[ref] [t][ref] [none]", "a(ref<r.md>)( )a(t<r.md>)( [none])"},
		{"![alt](i.png) <br> <b>", "img(alt<i.png>)( )br()( )html(<b>)"},
		{"see https://a.b/c_(d). (https://e.f)", "(see )a(https://a.b/c_(d)<https://a.b/c_(d)>)(. ()a(https://e.f<https://e.f>)())"},
		{"a &amp; b &copy; &nope;", "(a & b © &nope;)"},
		{"one  \ntwo[^1]", "(one)br()(two)fn([^1])"},
		{"*unclosed **b**", "(*unclosed )b(b)"},
	} {
		got := ""
		for _, sp := range ParseInline(c.src, refs) {
			for _, n := range names {
				if sp.Style&n.s != 0 {
					got += n.n
				}
			}
			got += "(" + sp.Text
			if sp.URL != "" {
				got += "<" + sp.URL + ">"
			}
			got += ")"
		}
		if got != c.want {
			t.Errorf("%q\n got: %s\nwant: %s", c.src, got, c.want)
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

// Comments anchor to source lines, so each line must belong to one block only.
func checkCoverage(t *testing.T, name, src string) {
	d := Parse(src)
	seen := make([]int, len(d.Lines)+2)
	for _, b := range d.Blocks {
		if b.Start < 1 || b.End > len(d.Lines) || b.Start > b.End {
			t.Fatalf("%s: bad range %d-%d of %d lines", name, b.Start, b.End, len(d.Lines))
		}
		for n := b.Start; n <= b.End; n++ {
			seen[n]++
		}
	}
	for k, l := range d.Lines {
		if strings.TrimSpace(strings.NewReplacer(">", "", "\ufeff", "").Replace(l)) != "" && seen[k+1] != 1 {
			t.Fatalf("%s:%d is in %d blocks: %q", name, k+1, seen[k+1], l)
		}
	}
}

func FuzzCoverage(f *testing.F) {
	for _, s := range []string{"- a\n  > q\n\n  ```\nx", "> - ```\n> x\ny", "a|b\n-|-\n1|2\n- c", "1. \n\n   x\n===", "<pre>\n\n</pre>", "*a **b* c**"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		checkCoverage(t, "fuzz", s)
		d := Parse(s)
		for _, b := range d.Blocks {
			ParseInline(b.Text, d.Refs)
		}
	})
}

func TestCoverageOfRealFiles(t *testing.T) {
	for _, pattern := range []string{"../../README.md", "../../../docs/*.md", "../../../temp_docs/*.md", "../../../temp_docs/*/*.md"} {
		files, _ := filepath.Glob(pattern)
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			checkCoverage(t, f, string(src))
		}
	}
}
