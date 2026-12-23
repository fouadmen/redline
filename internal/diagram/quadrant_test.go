package diagram

import "testing"

func TestQuadrant(t *testing.T) {
	checkDrawing(t, "quadrantChart\n x-axis Cheap --> Dear\n y-axis Slow --> Fast\n quadrant-1 Buy\n quadrant-3 Skip\n A: [0.8, 0.8]\n B: [0.1, 0.2]", 44, `
     ╭──────────────────┬──────────────────╮
     │                  │       Buy        │
     │                  │                  │
Fast │                  │          ● A     │
     │                  │                  │
     │                  │                  │
     ├──────────────────┼──────────────────┤
     │       Skip       │                  │
     │                  │                  │
Slow │    ● B           │                  │
     │                  │                  │
     │                  │                  │
     ╰──────────────────┴──────────────────╯
            Cheap               Dear`)
}

func TestQuadrantRefused(t *testing.T) {
	const head = "quadrantChart\n"
	checkRefused(t, map[string]string{
		"point outside":      head + "A: [1.2, 0.5]",
		"point without y":    head + "A: [0.5]",
		"point without name": head + ": [0.5, 0.5]",
		"unknown style":      head + "A: [0.5, 0.5] shape: star",
		"unknown line":       head + "quadrant-5 Nope",
		"words":              head + "hello there",
	})
}

func TestQuadrantPointsOnOneSpot(t *testing.T) {
	c, err := Mermaid("quadrantChart\nAlpha: [0.3, 0.3]\nBeta: [0.3, 0.3]", 80)
	if err != nil {
		t.Fatal(err)
	}
	if m := lostLetters(c, "Alpha", "Beta"); m != "" {
		t.Errorf("lost %q\n%s", m, c)
	}
}

func BenchmarkQuadrant(b *testing.B) { benchmarkExample(b, "quadrant/campaigns.mmd") }

func TestQuadrantExamples(t *testing.T) {
	checkExamplesAtEveryWidth(t, "quadrant", func(t *testing.T, src string) []string {
		q, err := parseQuadrant(src)
		if err != nil {
			t.Fatal(err)
		}
		texts := []string{q.title, q.left, q.right, q.top, q.bottom}
		texts = append(texts, q.quadrants[:]...)
		for _, p := range q.points {
			texts = append(texts, p.name)
		}
		return texts
	})
}
