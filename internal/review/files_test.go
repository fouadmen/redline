package review

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDocsChanged(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	dir := filepath.Join(root, "sub dir")
	os.Mkdir(dir, 0o700)
	write := func(name, s string) string {
		f := filepath.Join(dir, name)
		os.WriteFile(f, []byte(s), 0o600)
		return f
	}
	changed := func() string {
		var names []string
		for _, d := range Docs(dir) {
			if d.Changed {
				names = append(names, d.Name)
			}
		}
		slices.Sort(names)
		return strings.Join(names, " ")
	}
	write("same.md", "a")
	write("edited.md", "a")
	seen := write("seen.md", "a")
	if got := changed(); got != "" {
		t.Errorf("without Git or a review, nothing is known to have changed: %s", got)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	write("edited.md", "b")
	write("new é.md", "b")
	write("seen.md", "b")
	if got := changed(); got != "edited.md new é.md seen.md" {
		t.Errorf("by Git: %s", got)
	}
	Delivered(seen, "b", nil)
	if got := changed(); got != "edited.md new é.md" {
		t.Errorf("after a review: %s", got)
	}
}
