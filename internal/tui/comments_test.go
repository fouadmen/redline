package tui

import (
	"strings"
	"testing"

	"redline/internal/review"
)

func TestDecide(t *testing.T) {
	m := open(t, sample)
	for _, c := range []struct{ key, want string }{
		{"a", "approved"}, {"R", "changes requested"}, {"R", "no open comments"}, {"R", "changes requested"}, {"a", "approved"}, {"a", "no open comments"},
	} {
		if press(m, c.key); m.rev.Verdict(m.src) != c.want {
			t.Errorf("after %s: %s, want %s", c.key, m.rev.Verdict(m.src), c.want)
		}
	}
	press(m, "R")
	if err := review.Wait(m.path, func() error { press(m, "S", "split it in two", "enter"); return nil }); err != nil {
		t.Fatal(err)
	}
	r, _ := review.Load(m.path)
	if r.Submitted == nil || !strings.Contains(r.Submitted.Text, "# Review: changes requested") || !strings.Contains(r.Submitted.Text, "split it in two") {
		t.Errorf("%+v", r.Submitted)
	}
}

func TestEmptyCommentEdit(t *testing.T) {
	m := open(t, sample)
	press(m, "c", "x", "enter", "e", "backspace", "enter")
	if !m.msgErr || len(m.rev.Comments) != 1 || m.rev.Comments[0].Body != "x" {
		t.Fatalf("empty edit: %q, %v", m.msg, m.rev.Comments)
	}
}

func TestDeletedCommentDuringEdit(t *testing.T) {
	m := open(t, sample)
	press(m, "c", "original", "enter", "e", " added")
	if _, err := review.Update(m.path, func(r *review.Review) error { r.Comments = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	press(m, "enter")
	if !m.msgErr || !strings.Contains(m.msg, "no comment") {
		t.Fatal(m.msg)
	}
	r, err := review.Load(m.path)
	if err != nil || len(r.Comments) != 0 {
		t.Fatalf("review after edit: %v, %v", r, err)
	}
}
