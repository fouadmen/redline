package diagram

import (
	"strings"
	"testing"
)

func TestTurning(t *testing.T) {
	chain := "\nA --> B\nB --> C\nC --> D\n"
	for name, c := range map[string]struct {
		draw, turned func(string, int) (*Canvas, error)
		src          string
		isTall       bool
	}{
		"down":                  {Mermaid, TurnedMermaid, "graph TD" + chain, true},
		"down on one line":      {Mermaid, TurnedMermaid, "graph TD; A-->B; B-->C; C-->D", true},
		"across":                {Mermaid, TurnedMermaid, "flowchart LR" + chain, false},
		"title names a graph":   {Mermaid, TurnedMermaid, "---\ntitle: Plan\nnote: |\n  graph design\n---\nflowchart LR" + chain, false},
		"state":                 {Mermaid, TurnedMermaid, "stateDiagram-v2" + chain, true},
		"state with direction":  {Mermaid, TurnedMermaid, "stateDiagram-v2\ndirection LR" + chain, false},
		"graphviz":              {Dot, TurnedDot, "digraph { a -> b -> c -> d }", true},
		"graphviz with rankdir": {Dot, TurnedDot, "digraph { rankdir=LR; a -> b -> c -> d }", false},
	} {
		written, err := c.draw(c.src, 200)
		if err != nil {
			t.Fatal(name, err)
		}
		turned, err := c.turned(c.src, 200)
		if err != nil {
			t.Fatal(name, err)
		}
		if !written.CanTurn || !turned.CanTurn {
			t.Errorf("%s: a graph should be able to turn", name)
		}
		if isTall := written.H > turned.H && written.W < turned.W; isTall != c.isTall {
			t.Errorf("%s: %d×%d turned into %d×%d", name, written.W, written.H, turned.W, turned.H)
		}
		if name == "title names a graph" && !strings.Contains(turned.String(), "Plan") {
			t.Errorf("%s: lost its title", name)
		}
	}
	for _, src := range []string{"pie\n\"a\" : 1\n\"b\" : 2", "sequenceDiagram\nA->>B: hi", "mindmap\n  root\n    a"} {
		if c, err := TurnedMermaid(src, 80); err != nil || c.CanTurn {
			t.Errorf("%q can't turn (%v)", src, err)
		}
	}
}
