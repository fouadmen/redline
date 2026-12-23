package diagram

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

func lostLetters(c *Canvas, texts ...string) string {
	have := map[rune]int{}
	for _, r := range c.String() {
		have[r]++
	}
	out := ""
	for _, s := range texts {
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				if have[r]--; have[r] == -1 {
					out += string(r)
				}
			}
		}
	}
	return out
}

func docExamples(t testing.TB, kind string) map[string]string {
	files, err := filepath.Glob(filepath.Join("testdata", kind, "*.mmd"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no examples for %s: %v", kind, err)
	}
	out := map[string]string{}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[f] = string(src)
	}
	return out
}

func checkExamplesAtEveryWidth(t *testing.T, kind string, texts func(t *testing.T, src string) []string) {
	for name, src := range docExamples(t, kind) {
		checkAtEveryWidth(t, name, src, texts(t, src)...)
	}
}

func checkAtEveryWidth(t *testing.T, name, src string, texts ...string) {
	t.Helper()
	for w := 40; w <= 200; w++ {
		c, err := Mermaid(src, w)
		if err != nil {
			t.Errorf("%s at %d: %v", name, w, err)
			return
		}
		if m := lostLetters(c, texts...); m != "" || c.W > w || strings.Contains(c.String(), "…") {
			t.Errorf("%s at %d: %d wide, lost %q\n%s", name, w, c.W, m, c)
			return
		}
	}
}

func checkDrawing(t *testing.T, src string, w int, want string) {
	t.Helper()
	c, err := Mermaid(src, w)
	if err != nil {
		t.Errorf("%s: %v", src, err)
		return
	}
	if strings.Trim(c.String(), "\n") != strings.Trim(want, "\n") {
		t.Errorf("%s:\n%s\nwant:%s", src, c, want)
	}
}

func checkRefused(t *testing.T, sourceByCase map[string]string) {
	t.Helper()
	for name, src := range sourceByCase {
		if c, err := Mermaid(src, 100); err == nil {
			t.Errorf("%s was drawn:\n%s", name, c)
		}
	}
}

func TestChartsRefuseEndlessWords(t *testing.T) {
	word := strings.Repeat("x", longestToken+1)
	cases := map[string]string{}
	for _, header := range []string{"gantt", "timeline", "journey", "quadrantChart", "xychart", "radar", "sankey", "treemap", "packet"} {
		cases[header] = header + "\ntitle " + word
	}
	checkRefused(t, cases)
}

func benchmarkExample(b *testing.B, file string) {
	raw, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		b.Fatal(err)
	}
	src := string(raw)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Mermaid(src, 100); err != nil {
			b.Fatal(err)
		}
	}
}
