package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"redline/internal/review"
)

func TestSendToAsk(t *testing.T) {
	m := open(t, sample)
	press(m, "c", "?why", "enter")
	if err := review.Wait(m.path, func() error {
		press(m, "S", "please hurry", "enter")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r, _ := review.Load(m.path)
	if r.Submitted == nil || !strings.Contains(r.Submitted.Text, "please hurry") || !strings.Contains(r.Submitted.Text, "why") || len(r.Unsent()) != 0 {
		t.Errorf("%+v", r.Submitted)
	}
	press(m, "a")
	if err := review.Wait(m.path, func() error { press(m, "S", "enter"); return nil }); err != nil {
		t.Fatal(err)
	}
	if r, _ = review.Load(m.path); !strings.Contains(r.Submitted.Text, "# Review: approved") {
		t.Errorf("%s", r.Submitted.Text)
	}
}

func TestExportKey(t *testing.T) {
	m := open(t, sample)
	press(m, "E")
	if !strings.HasPrefix(m.msg, "There are no") {
		t.Error(m.msg)
	}
	press(m, "c", "?why", "enter", "E", "E")
	for _, name := range []string{"doc.review.md", "doc.review-2.md"} {
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(m.path), name)); err != nil || !strings.Contains(string(b), "why") {
			t.Errorf("%v %s", err, b)
		}
	}
}
