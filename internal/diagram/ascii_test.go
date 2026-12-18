package diagram

import (
	"strings"
	"testing"
)

func TestASCII(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"boxes", "+----+    +----+\n| ab |--->| c  |\n+----+    +-+--+\n            |\n            v", "╭────╮    ╭────╮\n│ ab │───▶│ c  │\n╰────╯    ╰─┬──╯\n            │\n            ▼"},
		{"crooked sides", "┌──────┐\n│ one │\n│ two    │\n│ ok   │\n└──────┘", "╭──────╮\n│ one  │\n│ two  │\n│ ok   │\n╰──────╯"},
		{"text in between", "+--+\n|a |  run --json a-b x = 1 | y\n+--+", "╭──╮\n│a │  run --json a-b x = 1 | y\n╰──╯"},
	} {
		got, ok := ASCII(strings.Split(c.src, "\n"))
		if !ok || strings.TrimRight(got.String(), "\n") != c.want {
			t.Errorf("%s, %v:\n%s\nwant:\n%s", c.name, ok, got, c.want)
		}
	}
	for _, src := range []string{"just text", "a - b\nc -- d", "x = 1\ny = 2\n\nls --all | wc -l", ""} {
		if _, ok := ASCII(strings.Split(src, "\n")); ok {
			t.Errorf("%q is not a drawing", src)
		}
	}
}

func FuzzASCII(f *testing.F) {
	f.Add("+--+\n|  |\n+--+-->")
	f.Add("┌─┐\n│日│\n└─┘")
	f.Fuzz(func(t *testing.T, s string) {
		lines := strings.Split(s, "\n")
		if c, ok := ASCII(lines); ok && c.H != len(lines) {
			t.Fatalf("%d rows of %d", c.H, len(lines))
		}
	})
}
