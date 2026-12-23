package mdparse

import (
	"os"
	"strings"
	"testing"
)

func largeDocument(tb testing.TB) string {
	tb.Helper()
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		tb.Fatal(err)
	}
	return strings.Repeat(string(readme)+"\n\n| a | b |\n|---|---|\n| 1 | *two* |\n\n- one\n  - two\n    text\n\n```go\nfunc x() {}\n```\n\n", 200)
}

func BenchmarkParse(b *testing.B) {
	src := largeDocument(b)
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	for b.Loop() {
		Parse(src)
	}
}

func BenchmarkInline(b *testing.B) {
	d := Parse(largeDocument(b))
	size := 0
	for _, block := range d.Blocks {
		size += len(block.Text)
	}
	b.SetBytes(int64(size))
	b.ReportAllocs()
	for b.Loop() {
		for _, block := range d.Blocks {
			ParseInline(block.Text, d.Refs)
		}
	}
}
