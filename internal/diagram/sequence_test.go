package diagram

import (
	"strings"
	"testing"
)

func TestSequenceSpacing(t *testing.T) {
	src := `sequenceDiagram
actor A
participant B
autonumber
Note left of A: left
Note over A: first
Note right of A: middle
Note left of B: between
Note over B: last
Note over A,B: both
Note right of B: right
A->>+B: run
B->>B: self
B-->>-A: done`
	for _, width := range []int{24, 100} {
		c, err := Mermaid(src, width)
		if err != nil {
			t.Fatal(err)
		}
		drawing := c.String()
		for _, text := range []string{"left", "first", "middle", "between", "last", "both", "right", "1. run", "2. self", "3. done", "▶┃", "┃◀─╯"} {
			if !strings.Contains(drawing, text) {
				t.Errorf("missing %q at width %d\n%s", text, width, drawing)
			}
		}
	}
}
