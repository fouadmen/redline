package tui

import (
	"strings"
	"testing"
)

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
