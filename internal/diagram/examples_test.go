package diagram

import (
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"
)

type example struct {
	name, src, refusal string
	wants              []string
	anyWidth           bool
}

func examples(t testing.TB, file string) []example {
	t.Helper()
	data, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	var out []example
	for _, block := range strings.Split("\n"+string(data), "\n=== ")[1:] {
		head, src, _ := strings.Cut(block, "\n")
		name, meta, _ := strings.Cut(head, " ")
		e := example{name: name, src: src}
		if refusal, refused := strings.CutPrefix(meta, "refused: "); refused {
			e.refusal = refusal
		} else if meta != "" {
			if meta, e.anyWidth = strings.CutPrefix(meta, "any-width | "); meta != "" {
				e.wants = strings.Split(meta, " | ")
			}
		}
		out = append(out, e)
	}
	return out
}

func lost(c *Canvas, texts ...string) string {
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

const readabilityMargin = 5

type drawer func(src string, maxW int) (*Canvas, error)

func sweep(t *testing.T, file string, draw drawer, texts func(src string) []string) {
	t.Helper()
	for _, e := range examples(t, file) {
		t.Run(e.name, func(t *testing.T) { t.Parallel(); sweepExample(t, file, e, draw, texts) })
	}
}

func sweepExample(t *testing.T, file string, e example, draw drawer, texts func(src string) []string) {
	t.Helper()
	var widths []int
	for w := 40; w <= 200; w++ {
		c, err := draw(e.src, w)
		if e.refusal != "" {
			if err == nil || !strings.Contains(err.Error(), e.refusal) {
				t.Errorf("%s %s: got error %v, want one about %q", file, e.name, err, e.refusal)
			}
			break
		}
		if err != nil {
			t.Errorf("%s %s: %v", file, e.name, err)
			break
		}
		wants := e.wants
		if texts != nil {
			wants = append(slices.Clip(wants), texts(e.src)...)
		}
		if m := lost(c, wants...); m != "" || len(c.Cells) != c.W*c.H {
			t.Errorf("%s %s at %d: lost %q\n%s", file, e.name, w, m, c)
			break
		}
		widths = append(widths, c.W)
	}
	if len(widths) == 0 || e.anyWidth {
		return
	}
	narrowest := slices.Min(widths)
	for i, got := range widths {
		if w := 40 + i; got > w && w >= narrowest+readabilityMargin {
			t.Errorf("%s %s: %d wide in %d columns, though it can be %d", file, e.name, got, w, narrowest)
			break
		}
	}
}

type feature struct {
	name, src string
	shows     []string
	hides     []string
	refusal   string
}

func features(t *testing.T, draw drawer, cases []feature) {
	t.Helper()
	for _, f := range cases {
		t.Run(f.name, func(t *testing.T) {
			c, err := draw(f.src, 100)
			if f.refusal != "" {
				if err == nil || !strings.Contains(err.Error(), f.refusal) {
					t.Fatalf("got error %v, want one about %q", err, f.refusal)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range f.shows {
				if !strings.Contains(c.String(), s) {
					t.Errorf("does not show %q\n%s", s, c)
				}
			}
			for _, s := range f.hides {
				if strings.Contains(c.String(), s) {
					t.Errorf("shows %q\n%s", s, c)
				}
			}
		})
	}
}

func benchmark(b *testing.B, draw drawer, src string) {
	b.Helper()
	b.ReportAllocs()
	if _, err := draw(src, 100); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := draw(src, 100); err != nil {
			b.Fatal(err)
		}
	}
}
