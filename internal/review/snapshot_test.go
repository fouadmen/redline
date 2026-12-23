package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func see(t *testing.T, doc, text string) *Review {
	t.Helper()
	r, err := Update(doc, func(r *Review) error { r.See(text); return nil })
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func snapshots(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(StateDir(), "*.gz"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestSnapshotStaysOutOfTheReview(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	doc := filepath.Join(t.TempDir(), "plan.md")
	text := strings.Repeat("a line of the plan\n", 5000)
	see(t, doc, text)
	r, err := Load(doc)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.SeenText(); err != nil || got != text || r.Seen != Hash(text) {
		t.Fatalf("%d bytes back of %d, error %v", len(got), len(text), err)
	}
	saved, err := os.Stat(File(doc))
	if err != nil || saved.Size() > 1000 {
		t.Fatalf("the review takes %d bytes, error %v", saved.Size(), err)
	}
	see(t, doc, "newer")
	if files := snapshots(t); len(files) != 1 {
		t.Fatalf("old snapshots stay behind: %v", files)
	}
}

func TestReviewsSavedByOlderVersions(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	doc := filepath.Join(t.TempDir(), "plan.md")
	if err := os.MkdirAll(StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(File(doc), []byte(`{"path":"`+Canon(doc)+`","next":2,"comments":[],"baseline":"old text\n"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		r, err := Load(doc)
		if err != nil || r.Next != 2 {
			t.Fatal(r, err)
		}
		if got, err := r.SeenText(); err != nil || got != "old text\n" {
			t.Fatalf("%q, %v", got, err)
		}
	}
	check()
	if _, err := Update(doc, func(*Review) error { return nil }); err != nil {
		t.Fatal(err)
	}
	check()
	if saved, _ := os.ReadFile(File(doc)); strings.Contains(string(saved), "old text") {
		t.Fatal("the snapshot is still in the review")
	}
}
