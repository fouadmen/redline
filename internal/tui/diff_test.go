package tui

import (
	"strings"
	"testing"

	"redline/internal/mdparse"
	"redline/internal/review"
)

func TestDiffView(t *testing.T) {
	old := strings.Split("a\nb\nc\nd\ne\nf\ng\nkeep one thing here\nz", "\n")
	src := "a\nb\nc\nd\ne\nf\ng\nkeep two things here\nz\nnew"
	r := &renderer{book: mdparse.Open("", src), t: themes[0], room: 60, wide: 60}
	var got []string
	for _, u := range r.diff(review.Hunks(mdparse.NewText(strings.Join(old, "\n")), r.book.Lines)) {
		got = append(got, u.prepared.lines[0].String())
	}
	want := " ⋯ 5 unchanged lines| 6  f| 7  g| 8  keep one thingtwo things here| 9  z|10  new"
	if strings.TrimSpace(strings.Join(got, "|")) != strings.TrimSpace(want) {
		t.Errorf("got  %s\nwant %s", strings.Join(got, "|"), want)
	}
}
