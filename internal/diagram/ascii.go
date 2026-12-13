package diagram

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

var (
	reArt  = regexp.MustCompile(`\+[-=]{2,}|[-=]{2,}\+|[-=]{2,}>|<[-=]{2,}|\.[-]{3,}\.|'[-]{3,}'`)
	reTree = regexp.MustCompile("^[\\s│|]*(?:[├└╰]─+|[|+`]--+)\\s*[^\\s─+-]")
)

// ASCII redraws a drawing made of characters. It keeps every character in its
// place, joins the lines up, and finds the boxes. It reports false when the
// text doesn't look like a drawing.
func ASCII(lines []string) (*Canvas, bool) {
	marks, art, trees := 0, 0, 0
	for _, l := range lines {
		for _, r := range l {
			if maskOf(r) != 0 {
				marks++
			}
		}
		if reArt.MatchString(l) {
			art++
		}
		if reTree.MatchString(l) {
			trees++
		}
	}
	if marks < 4 && art < 2 && trees < 2 {
		return nil, false
	}

	w := 0
	for _, l := range lines {
		w = max(w, width(l))
	}
	c := newCanvas(max(w, 1), max(len(lines), 1))
	for y, l := range lines {
		c.text(0, y, strings.TrimRight(l, " "), Text, 0)
	}
	a := &art2{c: c, mask: make([]uint8, len(c.Cells))}
	a.lines()
	a.heal()
	a.boxes()
	if trees >= 2 && trees*2 >= len(lines)/2 {
		a.tree(lines)
	}
	return c, true
}

type art2 struct {
	c    *Canvas
	mask []uint8 // how each cell connects, 0 for text
}

func (a *art2) r(x, y int) rune {
	if x < 0 || y < 0 || x >= a.c.W || y >= a.c.H {
		return ' '
	}
	p := a.c.at(x, y)
	if p.Ch == "" {
		return ' '
	}
	r, _ := utf8.DecodeRuneInString(p.Ch)
	return r
}

func isRune(r rune, set string) bool { return strings.ContainsRune(set, r) }

func wordy(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

// lines finds what is a line and gives it a proper character.
func (a *art2) lines() {
	c := a.c
	type change struct {
		i    int
		ch   string
		role Role
	}
	var todo []change
	set := func(x, y int, mask uint8, ch string, role Role) {
		i := y*c.W + x
		a.mask[i] = mask
		todo = append(todo, change{i, ch, role})
	}
	// An upright bar counts when something continues it above or below.
	upright := func(x, y int) bool {
		up, down := a.r(x, y-1), a.r(x, y+1)
		return isRune(up, "|+^'.") || isRune(down, "|+vV'.") || maskOf(up)&south != 0 || maskOf(down)&north != 0
	}
	level := func(r rune) bool { return isRune(r, "-=") || maskOf(r)&(east|west) == east|west }

	for y := range c.H {
		for x := 0; x < c.W; x++ {
			r := a.r(x, y)
			switch {
			case maskOf(r) != 0:
				m, ch := maskOf(r), string(r)
				if i := strings.IndexRune("┌┐└┘", r); i >= 0 {
					ch = string([]rune("╭╮╰╯")[i/3])
				}
				set(x, y, m, ch, Line)
			case isRune(r, "▶►→➜➔▸"), isRune(r, "◀◄←◂"), isRune(r, "▲↑▴"), isRune(r, "▼↓▾"):
				set(x, y, 0, string(r), Arrow)
			case r == '-' || r == '=':
				end := x
				for a.r(end, y) == r {
					end++
				}
				before, after := a.r(x-1, y), a.r(end, y)
				n := end - x
				tied := isRune(before, "+|<'.`") || isRune(after, "+|>'.") || maskOf(before) != 0 || maskOf(after) != 0
				flag := n <= 2 && wordy(after) && !isRune(before, "+|<>")    // --json
				inWord := n == 1 && (wordy(before) || wordy(after) || !tied) // a-b
				sum := r == '=' && n == 1                                    // x = y
				if flag || inWord || sum || n == 2 && !tied && after != '>' {
					x = end - 1
					continue
				}
				ch := "─"
				if r == '=' {
					ch = "═"
				}
				for ; x < end; x++ {
					set(x, y, east|west, ch, Line)
				}
				x = end - 1
			case r == '|':
				if upright(x, y) {
					set(x, y, north|south, "│", Line)
				}
			case r == '+' || isRune(r, ".'`,"):
				var m uint8
				if level(a.r(x+1, y)) || r == '+' && a.r(x+1, y) == '+' {
					m |= east
				}
				if level(a.r(x-1, y)) || r == '+' && a.r(x-1, y) == '+' {
					m |= west
				}
				if isRune(a.r(x, y-1), "|+^.") || maskOf(a.r(x, y-1))&south != 0 {
					m |= north
				}
				if isRune(a.r(x, y+1), "|+vV'`") || maskOf(a.r(x, y+1))&north != 0 {
					m |= south
				}
				if r != '+' && (m&(east|west) == 0 || m&(north|south) == 0) {
					continue // just punctuation
				}
				if m&(east|west) == 0 && m&(north|south) != north|south || m == 0 {
					continue
				}
				if r == '.' || r == ',' {
					m &^= north
				} else if r != '+' {
					m &^= south
				}
				set(x, y, m, glyph(m, solid), Line)
			case r == '>' && level(a.r(x-1, y)) && !wordy(a.r(x+1, y)):
				set(x, y, 0, "▶", Arrow)
			case r == '<' && level(a.r(x+1, y)) && !wordy(a.r(x-1, y)):
				set(x, y, 0, "◀", Arrow)
			case (r == 'v' || r == 'V') && !wordy(a.r(x-1, y)) && !wordy(a.r(x+1, y)) && (isRune(a.r(x, y-1), "|+") || maskOf(a.r(x, y-1))&south != 0):
				set(x, y, 0, "▼", Arrow)
			case r == '^' && !wordy(a.r(x-1, y)) && !wordy(a.r(x+1, y)) && (isRune(a.r(x, y+1), "|+") || maskOf(a.r(x, y+1))&north != 0):
				set(x, y, 0, "▲", Arrow)
			}
		}
	}
	for _, t := range todo {
		p := &c.Cells[t.i]
		p.Ch, p.Role = t.ch, t.role
	}
}

// heal straightens the right side of boxes. Boxes written by hand, or by an AI,
// are often a column or two off in some rows.
func (a *art2) heal() {
	c := a.c
	m := func(x, y int) uint8 {
		if x < 0 || y < 0 || x >= c.W || y >= c.H {
			return 0
		}
		return a.mask[y*c.W+x]
	}
	for y := range c.H {
		for x := range c.W {
			if m(x, y) != east|south {
				continue
			}
			x1 := x + 1
			for m(x1, y) == east|west {
				x1++
			}
			if x1 < x+3 || m(x1, y) != west|south {
				continue
			}
			y1 := y + 1
			for m(x, y1)&(north|south) == north|south {
				y1++
			}
			if y1 == y+1 || m(x, y1)&(north|east) != north|east || m(x1, y1)&(north|west) != north|west {
				continue
			}
			for row := y + 1; row < y1; row++ {
				if m(x1, row) != 0 || a.r(x1, row) != ' ' {
					continue
				}
				for _, d := range []int{-1, 1, -2, 2, -3, 3} {
					from := x1 + d
					if m(from, row) != north|south || from <= x+1 {
						continue
					}
					clear := true
					for k := min(from, x1) + 1; k < max(from, x1); k++ {
						clear = clear && a.r(k, row) == ' '
					}
					if !clear {
						continue
					}
					*c.at(x1, row), *c.at(from, row) = *c.at(from, row), Cell{}
					a.mask[row*c.W+x1], a.mask[row*c.W+from] = north|south, 0
					break
				}
			}
		}
	}
}

// boxes finds closed rectangles and colors them, inner ones on top.
func (a *art2) boxes() {
	c := a.c
	m := func(x, y int) uint8 {
		if x < 0 || y < 0 || x >= c.W || y >= c.H {
			return 0
		}
		return a.mask[y*c.W+x]
	}
	type box struct{ x0, y0, x1, y1 int }
	var found []box
	// A side may be broken by an arrowhead or a label that sits on it.
	side := func(ok func(i int) bool, from, to int) bool {
		miss := 0
		for i := from; i <= to; i++ {
			if !ok(i) {
				miss++
			}
		}
		return miss == 0 || miss*4 <= to-from+1 && miss <= 3
	}
	for y := range c.H {
		for x := range c.W {
			if m(x, y)&(east|south) != east|south {
				continue
			}
		search:
			for x1 := x + 2; x1 < c.W; x1++ {
				k := m(x1, y)
				if k&west == 0 && c.at(x1, y).Role != FrameTitle {
					// A title may interrupt the top: "┌─ name ─┐".
					rest := false
					for q := x1; q < c.W && q < x1+40; q++ {
						if m(q, y)&(west|south) == west|south {
							rest = true
							break
						}
						if m(q, y)&(east|south) == east|south {
							break
						}
					}
					if !rest {
						break
					}
					continue
				}
				if k&south == 0 {
					continue
				}
				for y1 := y + 1; y1 < c.H; y1++ {
					if m(x, y1)&north == 0 || m(x1, y1)&north == 0 {
						if c.at(x, y1).Role != Arrow && c.at(x1, y1).Role != Arrow {
							break
						}
						continue
					}
					if m(x, y1)&east != 0 && m(x1, y1)&west != 0 &&
						side(func(i int) bool { return m(i, y1)&(east|west) != 0 }, x+1, x1-1) {
						found = append(found, box{x, y, x1, y1})
						break search
					}
				}
			}
		}
	}
	inside := func(a, b box) bool {
		return a != b && a.x0 >= b.x0 && a.x1 <= b.x1 && a.y0 >= b.y0 && a.y1 <= b.y1
	}
	hue := int8(0)
	for _, outer := range []bool{true, false} {
		for _, b := range found {
			holds := false
			for _, o := range found {
				holds = holds || inside(o, b) && (o.x0 > b.x0 || o.x1 < b.x1)
			}
			if holds != outer {
				continue
			}
			role, tint := Border, int8(-1)
			if holds {
				role = Frame
			} else {
				hue = hue%Hues + 1
				tint = hue
			}
			for y := b.y0; y <= b.y1; y++ {
				for x := b.x0; x <= b.x1; x++ {
					p := c.at(x, y)
					p.Tint = tint
					edge := x == b.x0 || x == b.x1 || y == b.y0 || y == b.y1
					if !holds {
						p.Hue = hue
					}
					if edge && p.Role == Line {
						p.Role = role
					} else if edge && p.Role == Text && p.Ch != "" {
						p.Role = FrameTitle
					}
				}
			}
		}
	}
	// Text outside every box labels the lines around it.
	if len(found) > 0 {
		for i := range c.Cells {
			if p := &c.Cells[i]; p.Role == Text && p.Tint == 0 {
				p.Role = Label
			}
		}
	}
}

// tree tells names from the notes beside them in a listing of folders.
func (a *art2) tree(lines []string) {
	for y, l := range lines {
		x := 0
		rest := l
		if loc := regexp.MustCompile("^[\\s│├└╰─|+`┬-]*").FindStringIndex(l); loc != nil {
			x = width(l[:loc[1]])
			rest = l[loc[1]:]
		}
		name, note := rest, ""
		if i := strings.Index(rest, "  "); i > 0 {
			name, note = rest[:i], rest[i:]
		} else if i := strings.Index(rest, " #"); i > 0 {
			name, note = rest[:i], rest[i:]
		}
		role := Text
		if strings.HasSuffix(strings.TrimSpace(name), "/") {
			role = Strong
		}
		paint := func(s string, role Role) {
			for state := -1; s != ""; {
				var w int
				_, s, w, state = uniseg.FirstGraphemeClusterInString(s, state)
				if p := a.c.at(x, y); p.Role == Text || p.Role == Label {
					p.Role = role
				}
				x += max(w, 0)
			}
		}
		paint(name, role)
		paint(note, Muted)
	}
}
