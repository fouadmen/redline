package diagram

import (
	"strings"
	"testing"
)

func TestPacket(t *testing.T) {
	checkDrawing(t, "packet\n0-3: \"Kind\"\n4: \"URG\"\n+3: \"Spare\"\n+8: \"Length\"", 40, `
 0     3 4 5   7 8            15
┌───────┬─┬─────┬───────────────┐
│       │U│     │               │
│ Kind  │R│Spare│    Length     │
│       │G│     │               │
└───────┴─┴─────┴───────────────┘`)
}

func TestPacketRefused(t *testing.T) {
	const head = "packet\n"
	checkRefused(t, map[string]string{
		"no fields":        "packet\ntitle x",
		"gap":              head + "0-7: \"a\"\n9: \"b\"",
		"overlap":          head + "0-7: \"a\"\n7: \"b\"",
		"not from zero":    head + "1: \"a\"",
		"end before start": head + "0-7: \"a\"\n8-7: \"b\"",
		"zero bits":        head + "+0: \"a\"",
		"no quotes":        head + "0: a",
		"not a number":     head + "x: \"a\"",
		"huge":             head + "0-999999999: \"a\"",
		"too many rows":    head + strings.Repeat("+2048: \"a\"\n", 5),
		"an unknown line":  head + "0: \"a\"\ncolor red",
	})
}

func BenchmarkPacket(b *testing.B) { benchmarkExample(b, "packet/tcp.mmd") }

func TestPacketExamples(t *testing.T) {
	checkExamplesAtEveryWidth(t, "packet", func(t *testing.T, src string) []string {
		p, err := parsePacket(src)
		if err != nil {
			t.Fatal(err)
		}
		texts := []string{p.title}
		for _, f := range p.fields {
			texts = append(texts, f.label)
		}
		return texts
	})
}
