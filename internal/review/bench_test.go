package review

import (
	"strings"
	"testing"

	"redline/internal/mdparse"
)

func BenchmarkLocateLost(b *testing.B) {
	d := mdparse.Parse(strings.Repeat(doc, 250))
	for b.Loop() {
		Locate(d, 2500, 2501, "nothing like this is in the file at all\nnot even close")
	}
}
