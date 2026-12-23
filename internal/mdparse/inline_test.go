package mdparse

import "testing"

func TestInline(t *testing.T) {
	names := []struct {
		s Style
		n string
	}{{SBold, "b"}, {SItalic, "i"}, {SCode, "c"}, {SStrike, "s"}, {SLink, "a"}, {SImage, "img"}, {SHTML, "html"}, {SBreak, "br"}, {SFootnote, "fn"}}
	refs := &Refs{Links: map[string]Ref{"ref": {URL: "r.md"}}, Notes: map[string]Note{"1": {Num: 1, Line: 1}}}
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
		{"![alt](i.png) <br> <b>", "img(alt<i.png>)( )br()( )"},
		{"see https://a.b/c_(d). (https://e.f)", "(see )a(https://a.b/c_(d)<https://a.b/c_(d)>)(. ()a(https://e.f<https://e.f>)())"},
		{"a &amp; b &copy; &nope;", "(a & b © &nope;)"},
		{"one  \ntwo[^1]", "(one)br()(two)fn(1<footnote:1>)"},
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
