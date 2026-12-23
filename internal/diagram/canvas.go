package diagram

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

type Role uint8

const (
	Blank Role = iota
	Text
	Strong
	Muted
	Border
	Line
	Arrow
	Label
	Frame
	FrameTitle
)

type Cell struct {
	Ch     string
	Role   Role
	Hue    int8
	Tint   int8
	Fg, Bg uint32
	Cont   bool
}

const (
	Hues           = 6
	GroupTint int8 = -1
	NoTint    int8 = 0
	RGBFlag        = 1 << 24
)

func (c Cell) HasNodeTint() bool { return c.Tint > NoTint }

type Canvas struct {
	W, H    int
	Cells   []Cell
	CanTurn bool
	wires   map[int][]wire
}

type wire struct {
	src, dst  int
	mask      uint8
	kind      lineKind
	hue       int8
	lineColor uint32
}

func (w wire) joins(o wire) bool { return w.src == o.src || w.dst != 0 && w.dst == o.dst }

type lineKind uint8

const (
	solid lineKind = iota
	dotted
	thick
)

const (
	north uint8 = 1 << iota
	east
	south
	west
)

const maxCanvasCells = 1 << 20

func tooBig(w, h int) bool { return w < 0 || h < 0 || h > 0 && w > maxCanvasCells/h }

type tooBigError struct{}

func (tooBigError) Error() string { return "this diagram is too big to draw" }

func drawingError(recovered any) error {
	if big, ok := recovered.(tooBigError); ok {
		return big
	}
	return fmt.Errorf("this diagram is too unusual to draw: %v", recovered)
}

func newCanvas(w, h int) *Canvas {
	if tooBig(w, h) {
		panic(tooBigError{})
	}
	return &Canvas{W: w, H: h, Cells: make([]Cell, w*h), wires: map[int][]wire{}}
}

func (c *Canvas) Row(y int) []Cell { return c.Cells[y*c.W : (y+1)*c.W] }

func (c *Canvas) String() string {
	var b strings.Builder
	for y := range c.H {
		line := ""
		for _, cell := range c.Row(y) {
			switch {
			case cell.Cont:
			case cell.Ch == "":
				line += " "
			default:
				line += cell.Ch
			}
		}
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	return b.String()
}

func (c *Canvas) at(x, y int) *Cell {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return &Cell{}
	}
	return &c.Cells[y*c.W+x]
}

func (c *Canvas) put(x, y int, ch string, role Role, hue int8) {
	p := c.at(x, y)
	p.Ch, p.Role, p.Hue, p.Cont = ch, role, hue, false
}

func (c *Canvas) text(x, y int, s string, role Role, hue int8) int {
	from := x
	for state := -1; s != ""; {
		var g string
		g, s, _, state = uniseg.FirstGraphemeClusterInString(s, state)
		w := width(g)
		if w == 0 {
			continue
		}
		c.put(x, y, g, role, hue)
		for k := 1; k < w; k++ {
			c.put(x+k, y, "", role, hue)
			c.at(x+k, y).Cont = true
		}
		x += w
	}
	return x - from
}

func (c *Canvas) tint(x0, y0, x1, y1 int, tint int8, bg uint32) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			p := c.at(x, y)
			p.Tint, p.Bg = tint, bg
		}
	}
}

func width(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 || s[i] < 0x20 {
			return ansi.StringWidth(s)
		}
	}
	return len(s)
}

func (c *Canvas) box(x0, y0, x1, y1 int, glyphs string, role Role, hue int8) {
	var g [6]string
	for i := range g {
		g[i] = nthRune(glyphs, i)
	}
	for x := x0 + 1; x < x1; x++ {
		c.put(x, y0, g[4], role, hue)
		c.put(x, y1, g[4], role, hue)
	}
	for y := y0 + 1; y < y1; y++ {
		c.put(x0, y, g[5], role, hue)
		c.put(x1, y, g[5], role, hue)
	}
	c.put(x0, y0, g[0], role, hue)
	c.put(x1, y0, g[1], role, hue)
	c.put(x0, y1, g[2], role, hue)
	c.put(x1, y1, g[3], role, hue)
}

func (c *Canvas) line(x0, y0, x1, y1 int, w wire) {
	dx, dy := sign(x1-x0), sign(y1-y0)
	ahead, behind := east, west
	switch {
	case dx < 0:
		ahead, behind = west, east
	case dy > 0:
		ahead, behind = south, north
	case dy < 0:
		ahead, behind = north, south
	}
	for x, y := x0, y0; ; x, y = x+dx, y+dy {
		var mask uint8
		if x != x0 || y != y0 {
			mask |= behind
		}
		if x != x1 || y != y1 {
			mask |= ahead
		}
		if mask != 0 && x >= 0 && y >= 0 && x < c.W && y < c.H {
			w.mask = mask
			c.wires[y*c.W+x] = append(c.wires[y*c.W+x], w)
		}
		if x == x1 && y == y1 {
			return
		}
	}
}

func sign(n int) int { return min(max(n, -1), 1) }

func (c *Canvas) touches(x, y int, side uint8) bool {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return false
	}
	for _, w := range c.wires[y*c.W+x] {
		if w.mask&side != 0 {
			return true
		}
	}
	return false
}

func (c *Canvas) settle() {
	for i, ws := range c.wires {
		var joined []wire
		for len(ws) > 0 {
			set := []wire{ws[0]}
			rest := slices.Clone(ws[1:])
			for k := 0; k < len(set); k++ {
				rest = slices.DeleteFunc(rest, func(o wire) bool {
					if !set[k].joins(o) {
						return false
					}
					set = append(set, o)
					return true
				})
			}
			w := set[0]
			for _, o := range set[1:] {
				w.mask |= o.mask
				w.kind = min(w.kind, o.kind)
			}
			joined, ws = append(joined, w), rest
		}
		w := joined[0]
		if len(joined) > 1 {
			all, upright := uint8(0), -1
			for k, o := range joined {
				all |= o.mask
				if o.mask == north|south {
					upright = k
				}
			}
			if upright >= 0 {
				w = joined[upright]
			} else {
				w.mask = all
			}
		}
		p := &c.Cells[i]
		p.Ch, p.Role, p.Hue, p.Cont = glyph(w.mask, w.kind), Line, w.hue, false
		if w.lineColor != 0 {
			p.Bg = w.lineColor
		}
	}
}

const (
	thin  = " ╵╶╰╷│╭├╴╯─┴╮┤┬┼"
	heavy = " ╹╺┗╻┃┏┣╸┛━┻┓┫┳╋"
)

func glyph(mask uint8, kind lineKind) string {
	if kind == dotted {
		switch mask {
		case north | south:
			return "┆"
		case east | west:
			return "┄"
		}
	}
	set := thin
	if kind == thick {
		set = heavy
	}
	return nthRune(set, int(mask))
}

func nthRune(s string, n int) string {
	for i, r := range s {
		if n == 0 {
			return s[i : i+utf8.RuneLen(r)]
		}
		n--
	}
	return ""
}

func maskOf(r rune) uint8 {
	for _, set := range []string{thin, heavy, " ╵╶└╷│┌├╴┘─┴┐┤┬┼", " ║═╚║║╔╠═╝═╩╗╣╦╬"} {
		for i, g := range []rune(set) {
			if g == r && r != ' ' {
				return uint8(i)
			}
		}
	}
	switch r {
	case '┄', '┈', '╌', '┅', '━':
		return east | west
	case '┆', '┊', '╎', '┇':
		return north | south
	}
	return 0
}

func wrapText(s string, w int) []string { return wrapName(s, w, 15) }

func wrapName(s string, w, hard int) []string {
	var out []string
	hard = max(w, hard)
	for para := range strings.SplitSeq(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			for width(word) > hard {
				if line != "" && width(line) > w/2 {
					out, line = append(out, line), ""
				}
				room := hard
				if line != "" {
					room = hard - width(line) - 1
				}
				at := seam(word, room)
				if at == 0 {
					if line != "" {
						out, line = append(out, line), ""
						continue
					}
					at = len(cutAt(word, hard))
				}
				if line != "" {
					line += " "
				}
				out, word, line = append(out, line+word[:at]), word[at:], ""
			}
			switch {
			case line == "":
				line = word
			case width(line)+1+width(word) <= w:
				line += " " + word
			default:
				out, line = append(out, line), word
			}
		}
		out = append(out, line)
	}
	for len(out) > 1 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

func seam(word string, w int) int {
	best, used := 0, 0
	var prev rune
	for i, r := range word {
		if i > 0 && used <= w {
			lower := prev >= 'a' && prev <= 'z' || prev >= '0' && prev <= '9'
			if strings.ContainsRune("_-/.:,;()=&?", prev) || lower && r >= 'A' && r <= 'Z' || r > 0x2e80 {
				best = i
			}
		}
		used += width(string(r))
		prev = r
	}
	if width(word[:best])*3 < w {
		return 0
	}
	return best
}

func cutAt(s string, w int) string {
	used := 0
	for i, r := range s {
		if used += width(string(r)); used > w && i > 0 {
			return s[:i]
		}
	}
	return s
}

func maxWidth(lines []string) int {
	w := 0
	for _, l := range lines {
		w = max(w, width(l))
	}
	return w
}
