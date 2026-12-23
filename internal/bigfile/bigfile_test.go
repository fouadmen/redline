package bigfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTextSurvivesChangesToTheFile(t *testing.T) {
	for name, size := range map[string]int{"small": 100, "large": 3 * Large} {
		path, scratch := filepath.Join(t.TempDir(), "a.md"), t.TempDir()
		want := strings.Repeat("0123456789abcdef", size/16)
		if err := os.WriteFile(path, []byte(want), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := Read(path, scratch)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("short"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s: the text changed with the file", name)
		}
		if left, err := os.ReadDir(scratch); err != nil || len(left) != 0 {
			t.Fatalf("%s: left behind %v, %v", name, left, err)
		}
	}
}

func TestKeep(t *testing.T) {
	for _, want := range []string{"", "a", strings.Repeat("x", Large+3)} {
		if got, err := Keep(strings.NewReader(want), t.TempDir()); err != nil || got != want {
			t.Fatalf("kept %d bytes of %d, error %v", len(got), len(want), err)
		}
	}
}
