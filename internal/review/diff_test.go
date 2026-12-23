package review

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"redline/internal/mdparse"
)

func openText(source string) *mdparse.Book { return mdparse.Open("", source) }

func textOf(lines []string) *mdparse.Text {
	return mdparse.NewText(strings.Join(append(slices.Clone(lines), ""), "\n"))
}

func TestDiff(t *testing.T) {
	old := strings.Split("a\nb\nc\nd\ne", "\n")
	for _, c := range []struct{ new, want string }{
		{"a b c d e", ""},
		{"a B c d e", "2-2 [b]>[B]"},
		{"a c d e", "2-1 [b]>[]"},
		{"a b c d e f", "6-6 []>[f]"},
		{"x a b c e", "1-1 []>[x] 5-4 [d]>[]"},
		{"", "1-0 [a b c d e]>[]"},
	} {
		got := ""
		for _, h := range Hunks(textOf(old), textOf(strings.Fields(c.new))) {
			got += fmt.Sprintf("%d-%d %v>%v ", h.Start, h.End, h.Old, h.New)
		}
		if strings.TrimSpace(got) != c.want {
			t.Errorf("%q: got %s want %s", c.new, got, c.want)
		}
	}
	if h := (Hunk{Start: 4, End: 3}); !h.Touches(4, 6) || h.Touches(1, 3) {
		t.Error("a removal shows on the line after it")
	}
	got := ""
	for _, op := range WordDiff("We keep one file per document", "We keep one JSON file per project") {
		got += fmt.Sprintf("%c[%s]", op.Kind, strings.Join(op.Text, ""))
	}
	if want := "=[We keep one ]+[JSON ]=[file per ]-[document]+[project]"; got != want {
		t.Errorf("got %s want %s", got, want)
	}
}

func TestDeletionAnchors(t *testing.T) {
	old := []string{"a", "b", "c"}
	for i := range old {
		newLines := slices.Delete(slices.Clone(old), i, i+1)
		changes := Hunks(textOf(old), textOf(newLines))
		if len(changes) != 1 {
			t.Fatalf("removed %q, got %v", old[i], changes)
		}
		h := changes[0]
		for line := 1; line <= len(old); line++ {
			if h.Touches(line, line) != (line == i+1) {
				t.Errorf("removed %q, wrong anchor at %d for %v", old[i], line, h)
			}
		}
	}
}

func longestShared(a, b []string) int {
	table := make([][]int, len(a)+1)
	for i := range table {
		table[i] = make([]int, len(b)+1)
	}
	for i := range a {
		for j := range b {
			table[i+1][j+1] = max(table[i][j+1], table[i+1][j])
			if a[i] == b[j] {
				table[i+1][j+1] = table[i][j] + 1
			}
		}
	}
	return table[len(a)][len(b)]
}

func TestDiffIsShortestAndComplete(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	letters := func() []string {
		out := make([]string, random.IntN(14))
		for i := range out {
			out[i] = string(rune('a' + random.IntN(4)))
		}
		return out
	}
	for range 20000 {
		old, new := letters(), letters()
		var before, after []string
		same := 0
		for _, op := range diffOps(old, new) {
			if op.Kind != Added {
				before = append(before, op.Text...)
			}
			if op.Kind != Removed {
				after = append(after, op.Text...)
			}
			if op.Kind == Unchanged {
				same += len(op.Text)
			}
		}
		if !slices.Equal(before, old) || !slices.Equal(after, new) || same != longestShared(old, new) {
			t.Fatalf("%v to %v keeps %d, gives %v and %v", old, new, same, before, after)
		}
	}
}
