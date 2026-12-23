package diagram

import "testing"

func TestXY(t *testing.T) {
	checkDrawing(t, "xychart\n x-axis [a, b, c]\n y-axis \"n\" 0 --> 10\n bar [2, 10, 5]", 60, `
n
10 ┤┈┈┈┈┈┈┈┈┈█████┈┈┈┈┈┈┈┈┈┈
   │         █████
 8 ┤┈┈┈┈┈┈┈┈┈█████┈┈┈┈┈┈┈┈┈┈
   │         █████
 6 ┤┈┈┈┈┈┈┈┈┈█████┈┈┈┈┈┈┈┈┈┈
   │         █████   █████
 4 ┤┈┈┈┈┈┈┈┈┈█████┈┈┈█████┈┈
   │         █████   █████
 2 ┤┈█████┈┈┈█████┈┈┈█████┈┈
   │ █████   █████   █████
 0 └───┬───────┬───────┬────
       a       b       c`)
	checkDrawing(t, "xychart horizontal\n x-axis [ant, bee]\n bar [-2, 4]", 40, `
ant ┤██████████▋
    │          ┊
bee ┤          ▐█████████████████████
    └──────────┬─────────┬──────────┬
    -2         0         2          4`)
}

func TestXYRanges(t *testing.T) {
	for _, c := range []struct {
		name, src string
		lo, hi    float64
	}{
		{"bars start at zero", "xychart\n bar [40, 90]", 0, 100},
		{"lines fit their data", "xychart\n line [41, 89]", 40, 90},
		{"a given range", "xychart\n y-axis 20 --> 60\n line [30]", 20, 60},
		{"data beyond the range", "xychart\n y-axis 20 --> 60\n line [10, 75]", 10, 75},
		{"only zeros", "xychart\n bar [0, 0]", 0, 1},
	} {
		chart, err := parseXY(c.src)
		if err != nil {
			t.Fatal(err)
		}
		if s := chart.scale(uprightTickGaps); s.lo != c.lo || s.hi != c.hi {
			t.Errorf("%s: %v to %v, want %v to %v", c.name, s.lo, s.hi, c.lo, c.hi)
		}
	}
}

func TestXYRefused(t *testing.T) {
	const head = "xychart\n"
	checkRefused(t, map[string]string{
		"no values":                "xychart\n title x",
		"not a number":             head + "bar [a, b]",
		"no brackets":              head + "line 1, 2",
		"more values than names":   head + "x-axis [a]\n bar [1, 2]",
		"range going down":         head + "y-axis 10 --> 0\n bar [1]",
		"half a range":             head + "x-axis 1 --> x\n bar [1]",
		"uneven series":            head + "bar [1, 2]\n line [1]",
		"unknown statement":        head + "pie [1]",
		"unknown orientation":      "xychart sideways\n bar [1]",
		"label without its quotes": head + "line [1 \"a]",
	})
}

func TestXYSidewaysLabelsFit(t *testing.T) {
	src := "---\nconfig:\n  xyChart:\n    showDataLabel: true\n---\nxychart horizontal\nx-axis [North, South]\n" +
		"bar [-123456.5, 98765]\nbar [3000, -40000]\nline [1 \"here is a point label\", 20000 \"and another\"]"
	checkAtEveryWidth(t, "sideways", src, "123456.5", "98765", "3000", "40000", "here is a point label", "and another")
}

func BenchmarkXY(b *testing.B) { benchmarkExample(b, "xychart/bars-and-line.mmd") }

func TestXYExamples(t *testing.T) {
	checkExamplesAtEveryWidth(t, "xychart", func(t *testing.T, src string) []string {
		c, err := parseXY(src)
		if err != nil {
			t.Fatal(err)
		}
		texts := []string{c.title, c.xTitle, c.yTitle}
		texts = append(texts, c.categories...)
		if !c.banded {
			texts = texts[:3]
		}
		for _, s := range c.series {
			texts = append(append(texts, s.name), s.labels...)
		}
		return texts
	})
}
