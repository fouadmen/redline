package review

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestDiff(t *testing.T) {
	old := strings.Split("a\nb\nc\nd\ne", "\n")
	for _, c := range []struct{ new, want string }{
		{"a b c d e", ""},
		{"a B c d e", "2-2 [b]>[B]"},
		{"a c d e", "2-1 [b]>[]"},
		{"a b c d e f", "6-6 []>[f]"},
		{"x a b c e", "1-1 []>[x] 5-4 [d]>[]"},
		{"", "1-1 [a b c d e]>[]"},
	} {
		got := ""
		for _, h := range Hunks(old, strings.Split(c.new, " ")) {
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
		changes := Hunks(old, newLines)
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
