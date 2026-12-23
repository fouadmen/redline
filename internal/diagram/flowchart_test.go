package diagram

import (
	"strings"
	"testing"
)

func lostFromModel(t *testing.T, file string) {
	t.Helper()
	for _, e := range examples(t, file) {
		for _, w := range []int{40, 60, 100, 200} {
			c, err := Mermaid(e.src, w)
			if err != nil {
				continue
			}
			if m := missing(e.src, c); m != "" {
				t.Errorf("%s %s at %d: lost %q\n%s", file, e.name, w, m, c)
				break
			}
		}
	}
}

func TestFlowchartDocs(t *testing.T) {
	sweep(t, "flowchart.mmd", Mermaid, nil)
	lostFromModel(t, "flowchart.mmd")
}

func TestFlowchartFeatures(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "a shape by name", src: "flowchart TD\nA@{ shape: lin-cyl, label: \"Disk\" }", shows: []string{"├──", "Disk"}},
		{name: "a text block has no box", src: "flowchart TD\nA@{ shape: text, label: \"Just words\" }", shows: []string{"Just words"}, hides: []string{"─"}},
		{name: "a stop mark without text", src: "flowchart TD\nA-->B@{ shape: fr-circ }", shows: []string{"◉"}, hides: []string{"B"}},
		{name: "an unknown shape", src: "flowchart TD\nA@{ shape: banana }", refusal: "no shape called"},
		{name: "an ellipse", src: "flowchart TD\nid1(-round words-)", shows: []string{"round words"}, hides: []string{"-round"}},
		{name: "a named and animated edge", src: "flowchart LR\nA e1@--> B\ne1@{ animate: true }", shows: []string{"▶"}, hides: []string{"e1"}},
		{name: "data over several lines", src: "flowchart TD\nA@{\n shape: rounded\n label: \"Spread out\"\n}", shows: []string{"╭", "Spread out"}},
		{name: "markdown marks", src: "flowchart TD\nA[\"`**bold** and _slanted_ but snake_case`\"]", shows: []string{"bold and slanted but", "snake_case"}},
		{name: "an icon alone", src: "flowchart TD\nA(fa:fa-spinner)", shows: []string{"spinner"}},
		{name: "screen reader text", src: "flowchart TD\naccTitle: Hidden title\naccDescr {\n more hidden\n}\nA-->B", hides: []string{"Hidden", "hidden"}},
		{name: "a collapsed group", src: "flowchart TD\nsubgraph one [My Group]\nA-->B\nend\nS-->one\none@{ view: collapsed }", shows: []string{"My Group", "╓"}, hides: []string{"A", "B"}},
		{name: "a direction that does not exist", src: "flowchart TD\nsubgraph s\ndirection XY\nA\nend", refusal: "can't read"},
		{name: "an edge to itself keeps its label", src: "flowchart TD\nA-->|again|A", shows: []string{"↻ again"}},
		{name: "an edge to itself without a label", src: "flowchart TD\nA-->A", shows: []string{"↻"}},
		{name: "an unfinished quote", src: "flowchart TD\nA[\"never closed", refusal: "can't read"},
	})
}

func TestSubgraphDirection(t *testing.T) {
	row := func(c *Canvas, s string) int {
		for y, line := range strings.Split(c.String(), "\n") {
			if strings.Contains(line, s) {
				return y
			}
		}
		t.Fatalf("no %q in\n%s", s, c)
		return 0
	}
	for _, tc := range []struct {
		name, src string
		stacked   bool
	}{
		{"its own direction", "flowchart LR\nsubgraph s\ndirection TB\nfirst-->second\nend\nout-->s", true},
		{"a node linked outside keeps the direction of the graph", "flowchart LR\nsubgraph s\ndirection TB\nfirst-->second\nend\nout-->second", false},
	} {
		c, err := Mermaid(tc.src, 100)
		if err != nil {
			t.Fatal(err)
		}
		if stacked := row(c, "first") != row(c, "second"); stacked != tc.stacked {
			t.Errorf("%s: stacked %v\n%s", tc.name, stacked, c)
		}
	}
}
