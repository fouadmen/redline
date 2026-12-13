package diagram

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCorpus draws a folder of diagrams: CORPUS=dir go test -run Corpus -v
func TestCorpus(t *testing.T) {
	dir := os.Getenv("CORPUS")
	if dir == "" {
		t.Skip("set CORPUS to a folder of .mmd files")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.mmd"))
	bad, wide := 0, 0
	most := 120
	fmt.Sscan(os.Getenv("W"), &most)
	for _, f := range files {
		src, _ := os.ReadFile(f)
		began := time.Now()
		c, err := Mermaid(string(src), most)
		if d := time.Since(began); d > 30*time.Millisecond {
			t.Logf("%s: took %v, %d lines", filepath.Base(f), d, strings.Count(string(src), "\n"))
		}
		if err != nil {
			bad++
			t.Logf("%s: %v", filepath.Base(f), err)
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
	t.Logf("%d diagrams, %d failed, %d wider than %d", len(files), bad, wide, most)
}

// TestShow prints one diagram: SHOW=file W=100 go test -run Show -v
func TestShow(t *testing.T) {
	for _, f := range strings.Fields(os.Getenv("SHOW")) {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		w := 100
		c, err := Mermaid(string(src), w)
		if err != nil {
			t.Fatal(err)
		}
		os.Stdout.WriteString(filepath.Base(f) + "\n" + c.String() + "\n")
	}
}

func TestShowASCII(t *testing.T) {
	for _, f := range strings.Fields(os.Getenv("ART")) {
		src, _ := os.ReadFile(f)
		c, ok := ASCII(strings.Split(string(src), "\n"))
		if !ok {
			t.Log(f, "not a drawing")
			continue
		}
		os.Stdout.WriteString(filepath.Base(f) + "\n" + c.String() + "\n")
	}
}
