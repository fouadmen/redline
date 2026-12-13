// Package diagram draws Mermaid and ASCII diagrams with box-drawing
// characters. It says what each cell means, and leaves the colors to the
// caller.
package diagram

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

// Role is what a cell shows.
type Role uint8

const (
	Blank      Role = iota
	Text            // a label
	Strong          // a title
	Muted           // less important text, such as a type
	Border          // the outline of a node
	Line            // a connection
	Arrow           // the end of a connection
	Label           // text on a connection
	Frame           // the outline of a group
	FrameTitle      // a group's name
)

// Cell is one column of one row.
type Cell struct {
	Ch     string // "" is empty
	Role   Role
	Hue    int8   // 0 is neutral, 1 to Hues a color of its own
	Tint   int8   // background: 0 none, -1 a group, otherwise the hue of a node
	Fg, Bg uint32 // the author's own colors as 0x1RRGGBB, or 0
	Cont   bool   // the second half of a wide character
}

// Hues is how many distinct colors a diagram uses.
const Hues = 6

// Canvas is a grid of cells.
type Canvas struct {
	W, H  int
	Cells []Cell
	wires map[int][]wire
}

// wire is a piece of a line through a cell. Wires that come from the same
// place, or go to the same place, join up where they meet. Others cross.
type wire struct {
	src, dst int   // dst is 0 on a stretch that isn't at its end yet
	mask     uint8 // sides it touches
	kind     lineKind
	hue      int8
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

func newCanvas(w, h int) *Canvas {
	return &Canvas{W: w, H: h, Cells: make([]Cell, w*h), wires: map[int][]wire{}}
}

// Row returns the cells of a row.
func (c *Canvas) Row(y int) []Cell { return c.Cells[y*c.W : (y+1)*c.W] }

// String is the diagram as plain text.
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

// text writes a string and returns the columns it took. The background stays.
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

// box draws an outline with the given corners and sides.
func (c *Canvas) box(x0, y0, x1, y1 int, glyphs string, role Role, hue int8) {
	g := []rune(glyphs) // top left, top right, bottom left, bottom right, horizontal, vertical
	for x := x0 + 1; x < x1; x++ {
		c.put(x, y0, string(g[4]), role, hue)
		c.put(x, y1, string(g[4]), role, hue)
	}
	for y := y0 + 1; y < y1; y++ {
		c.put(x0, y, string(g[5]), role, hue)
		c.put(x1, y, string(g[5]), role, hue)
	}
	c.put(x0, y0, string(g[0]), role, hue)
	c.put(x1, y0, string(g[1]), role, hue)
	c.put(x0, y1, string(g[2]), role, hue)
	c.put(x1, y1, string(g[3]), role, hue)
}

// line lays a wire along a row or a column.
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

// touches reports whether a wire leaves cell x,y towards side.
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

// settle turns the wires into characters.
func (c *Canvas) settle() {
	for i, ws := range c.wires {
		// Join what belongs together.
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
			// Where lines cross, the upright one runs on top.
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
	return string([]rune(set)[mask])
}

// maskOf is the reverse of glyph, for single and heavy lines.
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

// wrapText breaks a label into lines of at most w columns. A long name breaks
// where its words meet, as in get|User|Name, and only if it is much too long.
func wrapText(s string, w int) []string { return wrapName(s, w, 15) }

// wrapName is wrapText with a say in how long a name may be.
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

// seam finds the last good place to break a name within w columns, or 0.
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
	if width(word[:best])*3 < w { // a tiny first line looks worse than a cut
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
