package tex

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"
)

func checkBox(t *testing.T, src string, b *Box) {
	t.Helper()
	if b.W < 1 || len(b.Rows) == 0 || b.Base < 0 || b.Base >= len(b.Rows) {
		t.Fatalf("%q: %d wide, %d rows, base row %d", src, b.W, len(b.Rows), b.Base)
	}
	for i, row := range b.Rows {
		if got := cellsOf(row); got != b.W {
			t.Fatalf("%q: row %d takes %d cells of %d:\n%s", src, i, got, b.W, strings.Join(b.Rows, "\n"))
		}
		checkRow(t, src, row)
	}
}

func checkRow(t *testing.T, src, row string) {
	t.Helper()
	for _, r := range row {
		if unicode.IsControl(r) || r == unicode.ReplacementChar && !strings.ContainsRune(src, r) {
			t.Fatalf("%q: %U in %q", src, r, row)
		}
	}
}

func TestEveryRowFillsItsBoxAtEveryWidth(t *testing.T) {
	for _, c := range drawings {
		for maxWidth := range 90 {
			b, err := Display(c.src, maxWidth)
			if err != nil {
				t.Fatalf("%s at %d: %v", c.name, maxWidth, err)
			}
			checkBox(t, c.src, b)
		}
	}
}

func TestEverySymbolTakesTheCellsItShould(t *testing.T) {
	index := positionsByName()
	for i, position := range index {
		name, text := position.name(), position.text()
		if cellsOf(text) != len([]rune(text)) {
			t.Errorf(`\%s is %s, %d cells wide`, name, text, cellsOf(text))
		}
		if i == 0 {
			continue
		}
		if index[i-1].name() == name {
			t.Errorf(`\%s stands for two symbols`, name)
		}
	}
}

func TestEveryLetterSurvives(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		src := randomFormula(random, 4)
		want := lettersOf(src)
		b, err := Display(src, 40)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		checkBox(t, src, b)
		if got := lettersOf(strings.Join(b.Rows, "")); got != want {
			t.Fatalf("%s\nletters %s, want %s:\n%s", src, got, want, drawingOf(b))
		}
		if text, err := Inline(src); err == nil && lettersOf(text) != want {
			t.Fatalf("%s\nletters %s, want %s: %s", src, lettersOf(text), want, text)
		}
	}
}

func randomFormula(random *rand.Rand, depth int) string {
	letter := func() string { return string("abcijkmnxyABCKNTXY"[random.IntN(18)]) }
	if depth == 0 {
		return letter()
	}
	part := func() string { return randomFormula(random, depth-1) }
	switch random.IntN(16) {
	case 0:
		return `\frac{` + part() + `}{` + part() + `}`
	case 1:
		return `\sqrt{` + part() + `}`
	case 2:
		return letter() + `^{` + part() + `}`
	case 3:
		return letter() + `_{` + part() + `}`
	case 4:
		return letter() + `_{` + part() + `}^{` + part() + `}`
	case 5:
		return `\sum_{` + part() + `}^{` + part() + `} ` + part()
	case 6:
		return `\int_{` + part() + `}^{` + part() + `} ` + part()
	case 7:
		return `\left(` + part() + `\right)^{` + part() + `}`
	case 8:
		return `\begin{bmatrix}` + part() + `&` + part() + `\\` + part() + `&` + part() + `\end{bmatrix}`
	case 9:
		return `\begin{cases}` + part() + `&` + part() + `\\` + part() + `\end{cases}`
	case 10:
		return `\overbrace{` + part() + `}^{` + part() + `}`
	case 11:
		return `\overset{` + part() + `}{=}`
	case 12:
		return `{` + part() + `}^{` + part() + `}`
	case 13:
		return `\Big[` + part() + `\Big]_{` + part() + `}`
	case 14:
		return `\hat{` + part() + `}`
	}
	return part() + []string{"+", "-", "=", ",", " ", `\,`, `\cdot `}[random.IntN(7)] + part()
}

func lettersOf(text string) string {
	const letters = "abcijkmnxyABCKNTXY"
	plainForms := map[rune]rune{'ĉ': 'c', 'ŷ': 'y', 'â': 'a', 'î': 'i', 'ĵ': 'j', 'Â': 'A', 'Ĉ': 'C', 'Ŷ': 'Y'}
	for _, letter := range letters {
		plainForms[letter] = letter
		if small, ok := inScript(letter, true); ok {
			plainForms[small] = letter
		}
		if small, ok := inScript(letter, false); ok {
			plainForms[small] = letter
		}
	}
	var found []rune
	for _, r := range withoutCommands(text) {
		if letter, ok := plainForms[r]; ok {
			found = append(found, letter)
		}
	}
	slices.Sort(found)
	return string(found)
}

func withoutCommands(text string) string {
	for _, environment := range []string{"{bmatrix}", "{cases}"} {
		text = strings.ReplaceAll(text, environment, " ")
	}
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] != '\\' {
			b.WriteByte(text[i])
			continue
		}
		if text[i+1] == '\\' {
			i++
			continue
		}
		for i+1 < len(text) && isLetter(text[i+1]) {
			i++
		}
	}
	return b.String()
}

func FuzzDisplay(f *testing.F) {
	for _, c := range drawings {
		f.Add(c.src, 40)
	}
	for _, src := range []string{
		`\newcommand{\a}[2][x]{#1^{#2}} \a{y} \a[z]{w}`, `\text{a $b_1$ \textbf{c} \'e --- d}`, `\ce{^{227}_{90}Th+ <=>[a][{b}] CuSO4*5H2O ^}`,
		`\left.\middle|\right)^2_3 \big\{ \bigg/ x \Big\}`, `\begin{array}{r|l:c||c@{\,}c*{2}{r}} a&b&c&d&e\\\hline\hline\hdashline\end{array}`,
		`a \over b`, `x'''^{2}_{\frac12}`, `\operatorname*{a b}_{x}`, `\not\in \char"263a \verb|x^2|`, `\overline{\hat{\vec{x}}} \cancel{\frac ab}`,
		"é 日本語 🇫🇷 👩\u200d👩\u200d👧", `\Braket{a|b|c} \Set{x|y} \genfrac[]{0pt}{0}{a}{b}`, `\kern-3mu\hspace{-1em}a\phantom{bc}\vphantom{\frac ab}`,
	} {
		f.Add(src, 10)
	}
	f.Fuzz(func(t *testing.T, src string, maxWidth int) {
		if b, err := Display(src, maxWidth); err == nil {
			checkBox(t, src, b)
		} else if strings.Contains(err.Error(), "collide") || strings.Contains(err.Error(), "outside its rows") {
			t.Fatalf("%q: %v", src, err)
		}
		if text, err := Inline(src); err == nil {
			checkRow(t, src, text)
		}
	})
}
