package tui

import (
	"strings"
	"testing"
)

func TestTerminalColors(t *testing.T) {
	for _, tc := range []struct {
		color color
		want  string
	}{
		{0, ""},
		{pal(0), ";30"},
		{pal(7), ";37"},
		{pal(8), ";90"},
		{pal(15), ";97"},
		{pal(16), ";38;5;16"},
		{pal(255), ";38;5;255"},
		{rgb(0), ";38;2;0;0;0"},
		{rgb(0xabcdef), ";38;2;171;205;239"},
	} {
		if got := string(appendColor(nil, tc.color, 30, 90, ";38")); got != tc.want {
			t.Errorf("%d gave %q, want %q", tc.color, got, tc.want)
		}
	}
}

func TestGlyphRoundTrip(t *testing.T) {
	for _, text := range []string{"A", "界", "🚀", "🇯🇵", "👩‍💻"} {
		g := glyphOf(text)
		if got := string(g.append(nil)); got != text || glyphOf(text) != g {
			t.Errorf("%q became %q", text, got)
		}
	}
}

func TestTerminalBackground(t *testing.T) {
	m := open(t, "hello")
	for _, tc := range []struct{ reply, theme string }{
		{"11;rgb:ff/ff/ff", "Celadon"},
		{"11;rgb:xx/00/00", "Celadon"},
		{"10;rgb:00/00/00", "Celadon"},
		{"11;rgb:0000/0000/0000", "Lapis"},
	} {
		press(m, "\x1b]"+tc.reply+"\x07")
		if m.t.name != tc.theme {
			t.Errorf("%q selected %q, want %q", tc.reply, m.t.name, tc.theme)
		}
	}
}

func TestInlineCodeAndWideGlyphs(t *testing.T) {
	m := open(t, "# Text\n\nA `code` 界👩‍💻 end")
	screen := view(m)
	if !strings.Contains(screen, "A  code  界👩‍💻 end") || strings.ContainsRune(screen, '\x1f') {
		t.Fatal(screen)
	}
	check(t, m, "wide glyphs")
	press(m, "/", "code", "enter")
	if m.current().start != 3 {
		t.Fatal("inline code not found")
	}
}
