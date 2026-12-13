package tui

import (
	"io"
	"os"
	"testing"
)

// From the command to the first full screen: BIG=file go test -bench Open
func BenchmarkOpen(b *testing.B) {
	f := os.Getenv("BIG")
	if f == "" {
		b.Skip("set BIG to a file")
	}
	b.Setenv("XDG_STATE_HOME", b.TempDir())
	for b.Loop() {
		m := newModel(io.Discard, []string{f}, "", 170, 60)
		if err := m.open(f, 0); err != nil {
			b.Fatal(err)
		}
		m.draw()
	}
}
