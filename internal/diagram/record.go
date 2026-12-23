package diagram

import (
	"errors"
	"slices"
	"strings"
)

type record struct {
	port     string
	lines    []string
	kids     []*record
	vertical bool
}

func (r *record) setText(s string) {
	if s != "" {
		r.lines = wrapName(s, 28, 28)
	}
}

func (r *record) allText() string {
	out := strings.Join(r.lines, " ")
	for _, k := range r.kids {
		out = strings.TrimSpace(out + " " + k.allText())
	}
	return out
}

func parseRecord(s string, names dotNames) (*record, error) {
	root, rest, err := readFields(s, false, names, 0)
	if err == nil && rest != "" {
		err = errors.New("a record has a `}` too many")
	}
	return root, err
}

func readFields(s string, vertical bool, names dotNames, depth int) (*record, string, error) {
	if depth > maxNesting {
		return nil, "", errors.New("a record is nested too deeply to draw")
	}
	group := &record{vertical: vertical}
	field := &record{}
	var text strings.Builder
	spaced, inPort := false, false
	var port strings.Builder
	finish := func() {
		if len(field.kids) == 0 {
			field.setText(printable(dotEscapes(text.String(), names)))
		}
		group.kids = append(group.kids, field)
		field = &record{}
		text.Reset()
		spaced = false
	}
	write := func(part string) {
		if inPort {
			port.WriteString(part)
			return
		}
		if spaced && text.Len() > 0 {
			text.WriteByte(' ')
		}
		spaced = false
		text.WriteString(part)
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s):
			i++
			if strings.IndexByte("{}|<> ", s[i]) >= 0 {
				write(s[i : i+1])
			} else {
				write(s[i-1 : i+1])
			}
		case c == ' ' || c == '\t' || c == '\n':
			spaced = true
		case c == '<':
			inPort = true
			port.Reset()
		case c == '>' && inPort:
			inPort, field.port, spaced = false, strings.TrimSpace(port.String()), false
		case c == '|':
			finish()
		case c == '{':
			inner, rest, err := readFields(s[i+1:], !vertical, names, depth+1)
			if err != nil {
				return nil, "", err
			}
			inner.port = field.port
			field = inner
			s, i = rest, -1
		case c == '}':
			if depth == 0 {
				return group, s[i:], nil
			}
			finish()
			return group, s[i+1:], nil
		default:
			write(s[i : i+1])
		}
	}
	if depth > 0 {
		return nil, "", errors.New("a record has a `{` that is not closed")
	}
	finish()
	return group, "", nil
}

func (r *record) size() (w, h int) {
	if len(r.kids) == 0 {
		return max(maxWidth(r.lines), 1) + 2, max(len(r.lines), 1)
	}
	for i, k := range r.kids {
		kw, kh := k.size()
		gap := min(i, 1)
		if r.vertical {
			w, h = max(w, kw), h+kh+gap
		} else {
			w, h = w+kw+gap, max(h, kh)
		}
	}
	return w, h
}

func (r *record) each(area rect, visit func(*record, rect)) {
	visit(r, area)
	if len(r.kids) == 0 {
		return
	}
	w, h := r.size()
	spare := area.x1 - area.x0 - 1 - w
	if r.vertical {
		spare = area.y1 - area.y0 - 1 - h
	}
	spare = max(spare, 0)
	at := area.y0
	if !r.vertical {
		at = area.x0
	}
	for i, k := range r.kids {
		kw, kh := k.size()
		share := spare / len(r.kids)
		if i < spare%len(r.kids) {
			share++
		}
		if r.vertical {
			k.each(rect{area.x0, at, area.x1, at + kh + share + 1}, visit)
			at += kh + share + 1
		} else {
			k.each(rect{at, area.y0, at + kw + share + 1, area.y1}, visit)
			at += kw + share + 1
		}
	}
}

type recordBox struct {
	root          *record
	rounded, html bool
}

func (r *record) orient(vertical bool) {
	r.vertical = vertical
	for _, k := range r.kids {
		k.orient(!vertical)
	}
}

func (b *recordBox) face(across bool) {
	if !b.html {
		b.root.orient(across)
	}
}

func (b *recordBox) writeLoop(text string) {
	leaf := &record{}
	leaf.setText(text)
	b.root = &record{vertical: true, kids: []*record{b.root, leaf}}
	b.html = true
}

func (b *recordBox) size() (int, int) {
	w, h := b.root.size()
	return w + 2, h + 2
}

func (b *recordBox) port(name string, w, h int) (x, y int, ok bool) {
	b.root.each(rect{0, 0, w - 1, h - 1}, func(r *record, area rect) {
		if !ok && r.port == name && name != "" {
			x, y, ok = (area.x0+area.x1)/2, (area.y0+area.y1)/2, true
		}
	})
	return x, y, ok
}

func (b *recordBox) paint(c *Canvas, n *node, x0, y0, x1, y1 int) {
	c.tint(x0, y0, x1, y1, n.hue, n.bg)
	w := x1 - x0 + 1
	masks := make([]uint8, w*(y1-y0+1))
	mark := func(x, y int, mask uint8) { masks[(y-y0)*w+x-x0] |= mask }
	b.root.each(rect{x0, y0, x1, y1}, func(r *record, area rect) {
		for x := area.x0; x < area.x1; x++ {
			mark(x, area.y0, east)
			mark(x+1, area.y0, west)
			mark(x, area.y1, east)
			mark(x+1, area.y1, west)
		}
		for y := area.y0; y < area.y1; y++ {
			mark(area.x0, y, south)
			mark(area.x0, y+1, north)
			mark(area.x1, y, south)
			mark(area.x1, y+1, north)
		}
		top := area.y0 + 1 + (area.y1-area.y0-1-len(r.lines))/2
		for i, line := range r.lines {
			c.text(area.x0+(area.x1-area.x0+1-width(line))/2, top+i, line, Text, n.hue)
		}
	})
	corners := map[uint8]string{east | south: "╭", west | south: "╮", north | east: "╰", north | west: "╯"}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			mask := masks[(y-y0)*w+x-x0]
			if mask == 0 {
				continue
			}
			if x >= 0 && y >= 0 && x < c.W && y < c.H {
				for _, wire := range c.wires[y*c.W+x] {
					mask |= wire.mask
				}
			}
			text := glyph(mask, solid)
			onEdge := (x == x0 || x == x1) && (y == y0 || y == y1)
			if b.rounded && onEdge && slices.Contains([]uint8{east | south, west | south, north | east, north | west}, mask) {
				text = corners[mask]
			}
			c.put(x, y, text, Border, n.hue)
		}
	}
	if n.borderColor != 0 {
		c.colorBorder(x0, y0, x1, y1, n.borderColor)
	}
}
