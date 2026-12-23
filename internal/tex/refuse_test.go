package tex

import (
	"strings"
	"testing"
	"time"
)

func TestDisplayRefuses(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"nothing", ` `, "the formula is empty"},
		{"only space", `\quad~`, "the formula shows nothing"},
		{"unknown command", `x + \foo{y}`, `unknown command \foo`},
		{"unknown environment", `\begin{CD}A\end{CD}`, "the environment CD can't be laid out"},
		{"missing brace", `\frac{a}{b`, "a } is missing"},
		{"extra brace", `a}`, "a } closes nothing"},
		{"missing argument", `\frac{a}`, `\frac needs an argument`},
		{"missing script", `x^`, "^ needs an argument"},
		{"two superscripts", `x^a^b`, "two superscripts on one symbol"},
		{"left without right", `\left( x`, `\left has no \right`},
		{"right without left", `x \right)`, `\right comes without its \left`},
		{"bracket that can't grow", `\left a x \right)`, "a is not a bracket that can grow"},
		{"loose ampersand", `a & b`, "a & stands outside a table"},
		{"mismatched environment", `\begin{matrix}a\end{pmatrix}`, `\begin{matrix} ends with \end{pmatrix}`},
		{"dollar inside", `a $ b`, "a $ stands inside the formula"},
		{"overlap", `\rlap{x}y`, `\rlap draws over what is next to it`},
		{"drawn bar", `\rule{1em}{1em}`, `\rule draws a bar`},
		{"percentage that TeX would drop", `p = 95%`, `a % after a number starts a comment; \% writes the sign`},
		{"escape character", "a \x1b[31m b", "the character U+001B can't be shown"},
		{"escape character in words", "\\text{\x1b]0;x\x07}", "the character U+001B can't be shown"},
		{"escape character by code", `\char"1b`, `\char names no character that can be shown`},
		{"code of no character", `\char1200000`, `\char names no character that can be shown`},
		{"text direction override", "a\u202eb", "the character U+202E can't be shown"},
		{"accent without a letter", "a+ \u0302", "the accent U+0302 has no letter to sit on"},
		{"broken text", "a\xff", "the formula is not valid text"},
		{"endless macro", `\def\a{\a\a}\a`, "the macros never end"},
		{"exploding macro", `\def\a{` + strings.Repeat("x", 200) + `}` + strings.Repeat(`\a`, 400), "the macros grow too large"},
		{"deep nesting", strings.Repeat("{", 5000), "the formula is nested too deeply"},
		{"long source", strings.Repeat("x", 1<<20), "the formula is too long"},
		{"huge space", `a\hspace{9999999em}b`, `\hspace needs a size such as 1em`},
		{"huge table", `\begin{matrix}` + strings.Repeat("&", 5000) + strings.Repeat(`\\`, 5000) + `a\end{matrix}`, "the table is too large"},
		{"unknown chemistry", `\ce{A ! B}`, `\ce can't read ! here`},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, err := Display(c.src, 80)
			if err == nil {
				t.Fatalf("drawn as\n%s", drawingOf(b))
			}
			if err.Error() != c.want {
				t.Errorf("got %q, want %q", err, c.want)
			}
		})
	}
}

func TestInlineRefusesWhatNeedsRows(t *testing.T) {
	for _, src := range []string{
		`\underbrace{a+b}_{n}`, `\widehat{ABC}`, `\overrightarrow{AB}`, `X \xrightarrow[g]{f} Y`, `a \atop b`,
		`\begin{matrix}a\\b\end{matrix}`, `\begin{array}{c}a\\\hline b\end{array}`,
	} {
		if got, err := Inline(src); err == nil {
			t.Errorf("%s written as %q", src, got)
		}
		if _, err := Display(src, 80); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
}

func TestHostileFormulasEndSoon(t *testing.T) {
	nested := func(before, inside, after string) string {
		return strings.Repeat(before, maxDepth-2) + inside + strings.Repeat(after, maxDepth-2)
	}
	wide := strings.Repeat("x", 8000)
	for name, src := range map[string]string{
		"nested scripts":     nested("x^{α", "y", "}"),
		"nested wide script": nested("x^{α", wide, "}"),
		"nested fractions":   nested(`\frac{1}{1+`, wide, "}"),
		"nested strikes":     nested(`\cancel{`, wide, "}"),
		"open brackets":      strings.Repeat(`\big(`, 3000),
		"many operators":     strings.Repeat("a+", 8000),
		"many tables":        strings.Repeat(`\begin{matrix}a&b\\c&d\end{matrix}`, 450),
		"repeated columns":   `\begin{array}{*{99}{*{99}{*{99}{*{99}{|}}}}}a\end{array}`,
	} {
		began := time.Now()
		if b, err := Display(src, 1); err == nil {
			checkBox(t, src, b)
		}
		if text, err := Inline(src); err == nil {
			checkRow(t, src, text)
		}
		if spent := time.Since(began); spent > 5*time.Second {
			t.Errorf("%s took %v", name, spent)
		}
	}
}
