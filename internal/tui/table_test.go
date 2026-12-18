package tui

import (
	"strings"
	"testing"
)

func TestNarrowTableKeepsEachSourceRow(t *testing.T) {
	source := "| A | B | C | D | E | F |\n|---|---|---|---|---|---|\n| alpha | beta | gamma | delta | 日本語 | [jump](#more) |"
	_, units, _ := render(source, 20)
	if len(units) != 2 || units[1].start != 3 || len(units[1].links) != 1 {
		t.Fatalf("table rows %+v", units)
	}
	for _, u := range units {
		for _, l := range u.lines {
			if l.w > 20 {
				t.Fatalf("row is too wide: %q", l.String())
			}
		}
	}
	for _, word := range []string{"alpha", "beta", "gamma", "delta", "日本語", "jump"} {
		if !strings.Contains(units[1].plain, word) {
			t.Fatalf("missing %q from row: %s", word, units[1].plain)
		}
	}
}
