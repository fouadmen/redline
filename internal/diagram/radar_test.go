package diagram

import (
	"strings"
	"testing"
)

func TestRadar(t *testing.T) {
	checkDrawing(t, "radar\n axis a, b, c, d\n curve x{4, 2, 4, 2}\n max 4", 40, `
                  a
            ⠄⠐⠐⠂⠉⢠●⡀⠈⠂⠐ ⠄
        ⡀⠂⠈     ⢠⠃⠁⠱⡀    ⠈ ⠂⡀
      ⠐        ⢠⠃ ⠁ ⠱⡀       ⠐
    ⠠⠈        ⢠⠃  ⠁  ⠱⡀       ⠈⠠
    ⠂        ⢠⠃  ⣀⣁⡀  ⠱⡀        ⠂
  ⢀⠁        ⢠⠃⠔⠊⠁ ⠁ ⠉⠒⢄⠱⡀        ⢁
  ⡠        ⢠⠃⠁    ⠁    ⠱⠱⡀       ⠰
  ⠆       ⢠⠃⠁     ⠁     ⢡⠱⡀       ⡃
d ⡃ ⠁ ⠁ ⠁ ●⡀⠁ ⠁ ⠁ ⠁ ⠁ ⠁ ⠹⢠● ⠁ ⠁ ⠁ ⡅ b
  ⢡        ⠱⡀     ⠁    ⢠⢠⠃       ⠠⠂
  ⠐         ⠱⡀⢄⡀  ⠁  ⣀⠔⢠⠃        ⠐
   ⠁⡀        ⠱⡀⠈⠁⠒⠓⠂⠉ ⢠⠃        ⡀⠁
    ⠠         ⠱⡀  ⠁  ⢠⠃        ⠠
     ⠈⢀        ⠱⡀ ⠁ ⢠⠃       ⢀⠈
        ⠂⡀      ⠱⡀⠁⢠⠃      ⡀⠂
          ⠈ ⠄⢀ ⡀ ⠱⣠⠃ ⣀⢀ ⠄⠈
               ⠈⠈⠁●⠈⠁
                  c

0 at the center, 4 at the rim

    ● x
a     4
b     2
c     4
d     2`)
}

func TestRadarValuesByAxisName(t *testing.T) {
	r, err := parseRadar("radar\n axis a, b, c\n curve x{ c: 3, a: 1,\n b: 2 }")
	if err != nil {
		t.Fatal(err)
	}
	if v := r.curves[0].values; v[0] != 1 || v[1] != 2 || v[2] != 3 {
		t.Errorf("got %v", v)
	}
}

func TestRadarRefused(t *testing.T) {
	const head = "radar\n axis a, b\n"
	checkRefused(t, map[string]string{
		"no axes":               "radar\n title x",
		"too few values":        head + " curve c{1}",
		"too many values":       head + " curve c{1, 2, 3}",
		"an unknown axis":       head + " curve c{a: 1, z: 2}",
		"mixed values":          head + " curve c{1, b: 2}",
		"not a number":          head + " curve c{1, two}",
		"max below min":         head + " curve c{1, 2}\n max 1\n min 5",
		"unknown graticule":     head + " graticule star",
		"unknown line":          head + " legend on",
		"label without quotes":  "radar\n axis a[Speed]",
		"brace left open":       head + " curve c{1, 2",
		"too many axes to show": "radar\n axis " + strings.Repeat("a, ", mostAxes) + "b",
	})
}

func BenchmarkRadar(b *testing.B) { benchmarkExample(b, "radar/polygon.mmd") }

func TestRadarExamples(t *testing.T) {
	checkExamplesAtEveryWidth(t, "radar", func(t *testing.T, src string) []string {
		r, err := parseRadar(src)
		if err != nil {
			t.Fatal(err)
		}
		texts := append([]string{r.title}, r.axes...)
		for _, c := range r.curves {
			texts = append(texts, c.name)
		}
		return texts
	})
}
