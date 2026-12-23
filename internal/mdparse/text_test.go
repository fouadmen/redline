package mdparse

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func splitLines(source string) []string {
	source = strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(source, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func TestTextFindsEveryLine(t *testing.T) {
	var long strings.Builder
	for i := range 5*linesPerMark + 7 {
		fmt.Fprintf(&long, "line %d\n", i)
	}
	for name, source := range map[string]string{
		"empty": "", "one line": "a", "ends with a break": "a\n", "only breaks": "\n\n\n", "blank last line": "a\n\n",
		"windows": "a\r\n\r\nb\r\nc", "old mac": "a\rb\r\nc\n", "long": long.String(), "long without a last break": strings.TrimSpace(long.String()),
	} {
		want, text := splitLines(source), NewText(source)
		if text.Len() != len(want) || !slices.Equal(text.Slice(0, text.Len()), want) {
			t.Fatalf("%s: %d lines, want %d", name, text.Len(), len(want))
		}
		reader := text.Reader()
		for _, i := range []int{0, 1, 2, 63, 64, 65, 200, 199, 0, 326} {
			if i < len(want) && (text.At(i) != want[i] || reader.At(i) != want[i]) {
				t.Fatalf("%s: line %d is %q, want %q", name, i, text.At(i), want[i])
			}
		}
		for _, part := range [][2]int{{0, 1}, {0, len(want)}, {1, 3}, {60, 70}, {3, 300}} {
			if part[1] <= len(want) && text.Join(part[0], part[1]) != strings.Join(want[part[0]:max(part[1], part[0])], "\n") {
				t.Fatalf("%s: lines %v join to %q", name, part, text.Join(part[0], part[1]))
			}
		}
	}
}

func TestNearestLines(t *testing.T) {
	for _, end := range []string{"\n", "\r\n"} {
		text := NewText(strings.ReplaceAll("x\nab\ny\nab\nabc\nz\nab\n", "\n", end))
		for _, c := range []struct {
			wanted    string
			near, got int
		}{{"ab", 0, 1}, {"ab", 3, 3}, {"ab", 4, 3}, {"ab", 6, 6}, {"ab", 99, 6}, {"y\nab", 5, 2}, {"b", 0, -1}, {"abc\nz", 0, 4}} {
			found, ok := text.Nearest(c.wanted, c.near)
			if !ok {
				found = -1
			}
			if found != c.got {
				t.Errorf("%q near %d is at %d, want %d", c.wanted, c.near, found, c.got)
			}
		}
	}
}

func TestSharedLines(t *testing.T) {
	filler := strings.Repeat("the same line\n", 1000)
	for _, c := range []struct {
		a, b           string
		atStart, atEnd int
	}{
		{"", "", 0, 0}, {"a", "a\n", 1, 0}, {"a\nb\nc", "a\nx\nc\n", 1, 1}, {"a\nb", "a\nbc", 1, 0}, {"b\nc", "a\nb\nc", 0, 2},
		{"a\na\na", "a\na", 2, 0}, {"xa\nb", "a\nb", 0, 1}, {"a\r\nb\r\n", "a\nb", 2, 0},
		{filler + "x\n" + filler, filler + "y\nz\n" + filler, 1000, 1000}, {filler + filler, filler, 1000, 0},
	} {
		atStart, atEnd := SharedLines(NewText(c.a), NewText(c.b))
		if atStart != c.atStart || atEnd != c.atEnd {
			t.Errorf("%.20q and %.20q share %d and %d lines, want %d and %d", c.a, c.b, atStart, atEnd, c.atStart, c.atEnd)
		}
	}
}
