package diagram

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCorpus(t *testing.T) {
	dir := os.Getenv("CORPUS")
	if dir == "" {
		t.Skip("set CORPUS to a folder of .mmd files")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.mmd"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no .mmd files in %s", dir)
	}
	wide := 0
	most := 120
	if w := os.Getenv("W"); w != "" {
		most, err = strconv.Atoi(w)
		if err != nil || most < 1 {
			t.Fatalf("invalid width %q", w)
		}
	}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		began := time.Now()
		c, err := Mermaid(string(src), most)
		if d := time.Since(began); d > 30*time.Millisecond {
			t.Logf("%s: took %v, %d lines", filepath.Base(f), d, strings.Count(string(src), "\n"))
		}
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
			continue
		}
		if m := missing(string(src), c); m != "" {
			t.Errorf("%s: lost %q", filepath.Base(f), m)
		}
		if c.W > most {
			wide++
			t.Logf("%s: %d wide: %s", filepath.Base(f), c.W, strings.SplitN(string(src), "\n", 2)[0])
		}
	}
	t.Logf("%d diagrams, %d wider than %d", len(files), wide, most)
}
