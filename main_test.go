package main

import (
	"os"
	"testing"

	"redline/internal/tui"
)

func TestStdin(t *testing.T) {
	in, out := os.Stdin, os.Stdout
	defer func() { os.Stdin, os.Stdout = in, out }()
	for _, src := range []string{"# Clipboard\n\n**hello** 🌍", ""} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.WriteString(src); err != nil {
			t.Fatal(err)
		}
		w.Close()
		f, err := os.CreateTemp(t.TempDir(), "out")
		if err != nil {
			t.Fatal(err)
		}
		os.Stdin, os.Stdout = r, f
		err = run(nil)
		r.Close()
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(f.Name())
		if err != nil || string(got) != tui.Render(src, 100) {
			t.Fatalf("output %q, error %v", got, err)
		}
	}
}
