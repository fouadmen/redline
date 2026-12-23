package diagram

import "testing"

func TestTreemap(t *testing.T) {
	checkDrawing(t, "treemap\n\"Fruit\"\n  \"Apple\": 3\n  \"Pear\": 1", 40, `
╭─ Fruit  4 ───────────────────────────╮
│╭───────────────────────────╮╭───────╮│
││                           ││       ││
││                           ││       ││
││                           ││       ││
││           Apple           ││ Pear  ││
││             3             ││   1   ││
││                           ││       ││
││                           ││       ││
││                           ││       ││
│╰───────────────────────────╯╰───────╯│
╰──────────────────────────────────────╯`)
	checkDrawing(t, "treemap\n\"Disk\"\n  \"Home\": 1,000\n  \"Logs\": 0", 60, `
Disk     1,000  100%  ██████████████████████████████████████
├─ Home  1,000  100%  ██████████████████████████████████████
╰─ Logs      0    0%`)
}

func TestTreemapValueFormats(t *testing.T) {
	for _, c := range []struct {
		spec  string
		value float64
		want  string
	}{
		{"", 1234567.5, "1,234,567.5"},
		{"$0,0", 700000, "$700,000"},
		{",", 12, "12"},
		{"$", 1234, "$1234"},
		{"$,.2f", 1234, "$1,234.00"},
		{".1f", 2, "2.0"},
		{".1%", 0.35, "35.0%"},
	} {
		if got := readValueStyle(c.spec).format(c.value); got != c.want {
			t.Errorf("%q gave %q, want %q", c.spec, got, c.want)
		}
	}
}

func TestTreemapRefused(t *testing.T) {
	const head = "treemap\n"
	checkRefused(t, map[string]string{
		"empty":                 "treemap",
		"name without quotes":   head + "Fruit",
		"quote left open":       head + "\"Fruit",
		"word as value":         head + "\"A\": lots",
		"negative value":        head + "\"A\": -1",
		"badly grouped number":  head + "\"A\": 1,2,3",
		"two dots":              head + "\"A\": 1.2.3",
		"missing value":         head + "\"A\":",
		"text after the name":   head + "\"A\" 3",
		"style without a class": head + "\"A\":::",
	})
}

func BenchmarkTreemap(b *testing.B) { benchmarkExample(b, "treemap/hierarchy.mmd") }

func TestTreemapExamples(t *testing.T) {
	checkExamplesAtEveryWidth(t, "treemap", func(t *testing.T, src string) []string {
		tm, err := parseTreemap(src)
		if err != nil {
			t.Fatal(err)
		}
		texts := []string{tm.title}
		for i, n := range tm.nodes {
			texts = append(texts, n.name)
			if n.leaf {
				texts = append(texts, tm.valueText(i))
			}
		}
		return texts
	})
}
