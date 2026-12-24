package tui

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"redline/internal/diagram"
)

type color int32

const paletteBase color = 1

func pal(i int) color { return paletteBase + color(i) }

func (c color) paletteIndex() int { return int(c - paletteBase) }

func rgb(hex int32) color { return color(diagram.RGBFlag | hex) }

func (c color) isRGB() bool { return c >= diagram.RGBFlag }

func (c color) mix(d color, t float64) color {
	if !c.isRGB() || !d.isRGB() {
		return c
	}
	out := color(0)
	for _, shift := range []int{16, 8, 0} {
		a, b := float64(c>>shift&0xff), float64(d>>shift&0xff)
		out = out<<8 | color(a+(b-a)*t+0.5)
	}
	return rgb(int32(out))
}

type attr uint16

const (
	bold attr = 1 << iota
	faint
	italic
	under
	strike
	reverse
)

type style struct {
	fg, bg, line color
	attr         attr
	link         uint16
}

func (s style) with(a attr) style { s.attr |= a; return s }
func (s style) on(bg color) style { s.bg = bg; return s }
func (s style) in(fg color) style { s.fg = fg; return s }

type theme struct {
	name, about string
	dark        bool
	plain       bool

	ground color
	panel  color
	band   color
	stripe color
	glow   color

	text, bright, muted, faint color

	gold, leaf         color
	link, code, chip   color
	red, amber, green  color
	violet             color
	key, str, num, typ color
	fn, note           color

	hues [7]color
}

var themes = []*theme{
	{
		name: "Lapis", about: "ink blue and gold leaf", dark: true,
		ground: rgb(0x151b2e), panel: rgb(0x1d2540), band: rgb(0x27304f), stripe: rgb(0x191f35), glow: rgb(0x222b49),
		text: rgb(0xd6d2c6), bright: rgb(0xf4efe0), muted: rgb(0x8d95b3), faint: rgb(0x414b70),
		gold: rgb(0xe3a83f), leaf: rgb(0xffe6ad),
		link: rgb(0x8db8ff), code: rgb(0xf2b8a0), chip: rgb(0x262f50),
		red: rgb(0xf27a72), amber: rgb(0xe8b04a), green: rgb(0x78d3ae), violet: rgb(0xc9a6f5),
		key: rgb(0xc9a6f5), str: rgb(0xa5d8a7), num: rgb(0xf2b880), typ: rgb(0x7fd4e0), fn: rgb(0x8db8ff), note: rgb(0x737ca0),
		hues: [7]color{rgb(0x7fb2ff), rgb(0x74d1ab), rgb(0xe6b657), rgb(0xcf9ff2), rgb(0xf39a86), rgb(0x6fcbdf), rgb(0xc2b280)},
	},
	{
		name: "Murex", about: "deep purple and rose", dark: true,
		ground: rgb(0x21142a), panel: rgb(0x2d1d39), band: rgb(0x3b2749), stripe: rgb(0x261830), glow: rgb(0x352342),
		text: rgb(0xe2d4df), bright: rgb(0xfbf0f7), muted: rgb(0xa98fae), faint: rgb(0x5b4267),
		gold: rgb(0xff7e9d), leaf: rgb(0xffd9b0),
		link: rgb(0x96d0f5), code: rgb(0xffc59a), chip: rgb(0x3a2748),
		red: rgb(0xff6f7d), amber: rgb(0xf5b95f), green: rgb(0x8ed6a5), violet: rgb(0xd5a8ff),
		key: rgb(0xd5a8ff), str: rgb(0xb3dba0), num: rgb(0xffbd85), typ: rgb(0x86d9d6), fn: rgb(0x96d0f5), note: rgb(0x8f7796),
		hues: [7]color{rgb(0xff92ac), rgb(0x8fd3f0), rgb(0xf5c069), rgb(0xcfa2ff), rgb(0x8ed6a5), rgb(0xffab85), rgb(0xcdb48e)},
	},
	{
		name: "Celadon", about: "pale green glaze, for daylight",
		ground: rgb(0xe4ebe3), panel: rgb(0xd7e1d7), band: rgb(0xc6d5c9), stripe: rgb(0xdde6dc), glow: rgb(0xd2dfd6),
		text: rgb(0x26342f), bright: rgb(0x0d1a16), muted: rgb(0x5d6f67), faint: rgb(0xa9b9ae),
		gold: rgb(0x7c4a00), leaf: rgb(0xb5780f),
		link: rgb(0x1d4fa3), code: rgb(0x8b2f52), chip: rgb(0xd0dcd2),
		red: rgb(0xb02318), amber: rgb(0x925800), green: rgb(0x14693f), violet: rgb(0x6a3aa8),
		key: rgb(0x6a3aa8), str: rgb(0x1c6b3c), num: rgb(0x9a4a00), typ: rgb(0x0b6674), fn: rgb(0x1d4fa3), note: rgb(0x72847b),
		hues: [7]color{rgb(0x2a5fb0), rgb(0x1a7a52), rgb(0x936000), rgb(0x7743b5), rgb(0xb04a35), rgb(0x0f7385), rgb(0x76693a)},
	},
	{
		name: "Terminal", about: "your terminal's own colors", dark: true, plain: true,
		band: pal(0), glow: pal(0),
		muted: pal(8), faint: pal(8), gold: pal(3), leaf: pal(11), link: pal(4), code: pal(6),
		red: pal(1), amber: pal(3), green: pal(2), violet: pal(5), key: pal(5), str: pal(2), num: pal(3), typ: pal(6), fn: pal(4), note: pal(8),
		hues: [7]color{pal(4), pal(2), pal(3), pal(5), pal(1), pal(6), pal(8)},
	},
}

func (t *theme) severity(s string) color {
	switch s {
	case "blocker":
		return t.red
	case "issue":
		return t.amber
	case "question":
		return t.link
	case "praise":
		return t.green
	case "nit":
		return t.muted
	}
	return t.violet
}

type span struct {
	text string
	st   style
}

type line struct {
	spans []span
	w     int
}

func (l *line) add(text string, st style) {
	if text == "" {
		return
	}
	l.w += width(text)
	if n := len(l.spans); n > 0 && l.spans[n-1].st == st {
		l.spans[n-1].text += text
		return
	}
	l.spans = append(l.spans, span{text, st})
}

func (l *line) append(o line) {
	for _, s := range o.spans {
		l.add(s.text, s.st)
	}
}

func (l line) String() string {
	out := ""
	for _, s := range l.spans {
		out += s.text
	}
	return out
}

func text(s string, st style) line {
	var l line
	l.add(s, st)
	return l
}

func blend(s string, a, b color, st style) line {
	var l line
	if !a.isRGB() {
		l.add(s, st.in(a))
		return l
	}
	total := max(width(s)-1, 1)
	at := 0
	for s != "" {
		g, w := first(s)
		l.add(g, st.in(a.mix(b, float64(at&^1)/float64(total))))
		s = s[len(g):]
		at += w
	}
	return l
}

func simple(r rune) bool {
	return r >= 0x20 && r < 0x7f || r >= 0xa1 && r < 0x300 && r != 0xad || r >= 0x2010 && r <= 0x2027 || r >= 0x2190 && r < 0x21ff || r >= 0x2500 && r < 0x25fc
}

func first(s string) (string, int) {
	r, n := utf8.DecodeRuneInString(s)
	if r == inlineCodePadding {
		return s[:1], 1
	}
	if simple(r) {
		if n == len(s) || s[n] < 0x80 {
			return s[:n], 1
		}
		if next, _ := utf8.DecodeRuneInString(s[n:]); simple(next) {
			return s[:n], 1
		}
	}
	g, _, _, _ := uniseg.FirstGraphemeClusterInString(s, -1)
	return g, ansi.StringWidth(g)
}

func width(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if c := s[i]; c >= 0x20 && c < 0x7f && (i+1 == len(s) || s[i+1] < 0x80) {
			n++
			i++
			continue
		}
		g, w := first(s[i:])
		n += w
		i += len(g)
	}
	return n
}

func clean(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 && c != '\n' && c != inlineCodePadding || c >= 0x7f {
			out := make([]rune, 0, len(s))
			for _, r := range s {
				if r != '\n' && r != inlineCodePadding && unicode.IsControl(r) {
					r = '�'
				}
				out = append(out, r)
			}
			return string(out)
		}
	}
	return s
}

func cut(s string, w int) string {
	if width(s) <= w {
		return s
	}
	at, n := 0, 0
	for at < len(s) {
		g, gw := first(s[at:])
		if n+gw > w-1 {
			break
		}
		at, n = at+len(g), n+gw
	}
	return s[:at] + "…"
}

type glyph uint32

const (
	wideContinuation glyph = 0
	longGlyphTag           = 0xff
	maxLongGlyphs          = 1<<24 - 1
)

func indexedGlyph(index int) glyph { return glyph(index)<<8 | longGlyphTag }

func (g glyph) longIndex() (int, bool) { return int(g >> 8), byte(g) == longGlyphTag }

var longGlyphs = struct {
	at    map[string]glyph
	texts []string
}{at: map[string]glyph{}}

func glyphOf(s string) glyph {
	if len(s) <= 4 {
		var g glyph
		for i := len(s) - 1; i >= 0; i-- {
			g = g<<8 | glyph(s[i])
		}
		return g
	}
	g, ok := longGlyphs.at[s]
	if !ok {
		if len(longGlyphs.texts) >= maxLongGlyphs {
			return '?'
		}
		g = indexedGlyph(len(longGlyphs.texts))
		longGlyphs.texts, longGlyphs.at[s] = append(longGlyphs.texts, s), g
	}
	return g
}

func (g glyph) append(b []byte) []byte {
	if index, ok := g.longIndex(); ok {
		return append(b, longGlyphs.texts[index]...)
	}
	for ; g != 0; g >>= 8 {
		b = append(b, byte(g))
	}
	return b
}

type cell struct {
	ch glyph
	st style
}

type screen struct {
	w, h            int
	cells, shown    []cell
	cursorX         int
	cursorY         int
	buf             []byte
	links           *linkTable
	cursorVisible   bool
	pictures        []hungPicture
	covers          []image.Rectangle
	placing, placed []placement
	discarded       []int
}

func (s *screen) linkAt(x, y int) string {
	if i := y*s.w + x; x >= 0 && x < s.w && i >= 0 && i < len(s.shown) {
		return s.links.url(s.shown[i].st.link)
	}
	return ""
}

func (s *screen) resize(w, h int) {
	s.w, s.h = w, h
	s.cells, s.shown = make([]cell, w*h), nil
}

func (s *screen) fill(x0, y0, x1, y1 int, st style) {
	x0, y0, x1, y1 = max(x0, 0), max(y0, 0), min(x1, s.w), min(y1, s.h)
	if x0 >= x1 {
		return
	}
	if y0 >= y1 {
		return
	}
	top := s.cells[y0*s.w+x0 : y0*s.w+x1]
	top[0] = cell{' ', st}
	for n := 1; n < len(top); n *= 2 {
		copy(top[n:], top[:n])
	}
	for y := y0 + 1; y < y1; y++ {
		copy(s.cells[y*s.w+x0:y*s.w+x1], top)
	}
}

func (s *screen) put(x, y int, l line, end int) {
	if y < 0 || y >= s.h {
		return
	}
	end = min(end, s.w)
	row := s.cells[y*s.w : (y+1)*s.w]
	for _, sp := range l.spans {
		t := sp.text
		for i := 0; i < len(t); {
			n, w := 1, 1
			if c := t[i]; c < 0x20 || c >= 0x7f || i+1 < len(t) && t[i+1] >= 0x80 {
				g, gw := first(t[i:])
				n, w = len(g), gw
			}
			if x+w > end {
				return
			}
			if x >= 0 && w > 0 {
				st := sp.st
				if st.bg == 0 {
					st.bg = row[x].st.bg
				}
				ch := glyph(' ')
				if n > 1 {
					ch = glyphOf(t[i : i+n])
				} else if t[i] != inlineCodePadding {
					ch = glyph(t[i])
				}
				row[x] = cell{ch, st}
				for k := 1; k < w; k++ {
					row[x+k] = cell{wideContinuation, st}
				}
			}
			x += w
			i += n
		}
	}
}

func (s *screen) shade(x0, y0, x1, y1 int, fn func(*style)) {
	x0, y0, x1, y1 = max(x0, 0), max(y0, 0), min(x1, s.w), min(y1, s.h)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			fn(&s.cells[y*s.w+x].st)
		}
	}
}

func (s *screen) flush() []byte {
	b := s.buf[:0]
	b = append(b, "\x1b[?2026h"...)
	if s.cursorVisible {
		b = append(b, "\x1b[?25l"...)
		s.cursorVisible = false
	}
	start := len(b)
	var cur style
	fresh := s.shown == nil
	if fresh {
		s.shown = make([]cell, len(s.cells))
	}
	b = append(b, "\x1b[0m"...)
	base := len(b)
	for y := range s.h {
		row, old := s.cells[y*s.w:(y+1)*s.w], s.shown[y*s.w:(y+1)*s.w]
		if !fresh && slices.Equal(row, old) {
			continue
		}
		at := -1
		blank := s.w
		for blank > 0 && row[blank-1].ch == ' ' && row[blank-1].st == row[s.w-1].st && row[blank-1].st.attr == 0 && row[blank-1].st.link == 0 {
			blank--
		}
		for x := 0; x < s.w; x++ {
			if !fresh && row[x] == old[x] {
				continue
			}
			c := row[x]
			if c.ch == wideContinuation {
				if x > 0 && row[x-1] == old[x-1] && at != x {
					x--
					c = row[x]
				} else {
					continue
				}
			}
			if at != x {
				if at >= 0 && x-at < 4 && x > at {
					for k := at; k < x; k++ {
						if row[k].ch != wideContinuation {
							b = s.sgr(b, &cur, row[k].st)
							b = row[k].ch.append(b)
						}
					}
				} else {
					b = append(b, "\x1b["...)
					b = strconv.AppendInt(b, int64(y+1), 10)
					b = append(b, ';')
					b = strconv.AppendInt(b, int64(x+1), 10)
					b = append(b, 'H')
				}
			}
			b = s.sgr(b, &cur, c.st)
			if c.ch == ' ' && x >= blank {
				b = append(b, "\x1b[K"...)
				break
			}
			b = c.ch.append(b)
			at = x + 1
			for at < s.w && row[at].ch == wideContinuation {
				at++
			}
			if at-x > 1 {
				x = at - 1
			}
		}
	}
	changed := fresh || len(b) > base
	if cur.link != 0 {
		b = append(b, "\x1b]8;;\x1b\\"...)
	}
	s.shown, s.cells = s.cells, s.shown
	if !changed {
		b = b[:start]
	}
	before := len(b)
	b = s.flushPictures(b, fresh)
	changed = changed || len(b) != before
	if s.cursorX >= 0 {
		b = append(b, "\x1b["...)
		b = strconv.AppendInt(b, int64(s.cursorY+1), 10)
		b = append(b, ';')
		b = strconv.AppendInt(b, int64(s.cursorX+1), 10)
		b = append(b, "H\x1b[5 q\x1b[?25h"...)
		s.cursorVisible = true
		changed = true
	}
	b = append(b, "\x1b[?2026l"...)
	s.buf = b
	if !changed {
		return nil
	}
	return b
}

func (s *screen) sgr(b []byte, cur *style, st style) []byte {
	if *cur == st {
		return b
	}
	if cur.link != st.link {
		b = append(b, "\x1b]8;;"...)
		if u := s.links.url(st.link); strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
			b = append(b, clean(u)...)
		}
		b = append(b, "\x1b\\"...)
	}
	look := st
	look.link = cur.link
	if look != *cur {
		b = append(b, "\x1b[0"...)
		for i, code := range []string{";1", ";2", ";3", ";4", ";9", ";7"} {
			if st.attr&(1<<i) != 0 {
				b = append(b, code...)
			}
		}
		b = appendColor(b, st.fg, 30, 90, ";38")
		b = appendColor(b, st.bg, 40, 100, ";48")
		if st.line != 0 && st.attr&under != 0 {
			b = appendColor(b, st.line, 0, 0, ";58")
		}
		b = append(b, 'm')
	}
	*cur = st
	return b
}

func appendColor(b []byte, c color, low, high int, long string) []byte {
	switch {
	case c == 0:
		return b
	case c.isRGB():
		b = append(append(b, long...), ";2;"...)
		b = strconv.AppendInt(b, int64(c>>16&0xff), 10)
		b = strconv.AppendInt(append(b, ';'), int64(c>>8&0xff), 10)
		return strconv.AppendInt(append(b, ';'), int64(c&0xff), 10)
	}
	index := c.paletteIndex()
	switch {
	case index < 8 && low > 0:
		return strconv.AppendInt(append(b, ';'), int64(low+index), 10)
	case index < 16 && low > 0:
		return strconv.AppendInt(append(b, ';'), int64(high+index-8), 10)
	}
	return strconv.AppendInt(append(append(b, long...), ";5;"...), int64(index), 10)
}
