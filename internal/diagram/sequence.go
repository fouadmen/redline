package diagram

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type actor struct {
	id, label string
	person    bool
	lines     []string
	x         int
	w         int
	hue       int8
	active    int
}

type stepKind uint8

const (
	message stepKind = iota
	noteStep
	open
	split
	shut
)

type step struct {
	kind       stepKind
	from, to   *actor
	text       string
	lines      []string
	dashed     bool
	head       string
	both       bool
	up, down   bool
	frame      string
	first, end int
	depth      int
}

var (
	reActor   = regexp.MustCompile(`^(?:create\s+)?(participant|actor)\s+(.+?)(?:\s+as\s+(.+))?$`)
	reMessage = regexp.MustCompile(`^(.+?)\s*(<<-->>|<<->>|-->>|->>|--x|-x|--\)|-\)|-->|->)\s*([+-]?)\s*([^:]+?)\s*(?::\s*(.*))?$`)
	reSeqNote = regexp.MustCompile(`(?i)^note\s+(left of|right of|over)\s+([^:]+?)\s*:\s*(.*)$`)
)

type sequence struct {
	actors []*actor
	byID   map[string]*actor
	steps  []step
}

func (s *sequence) actor(id string) *actor {
	id = strings.TrimSpace(id)
	a := s.byID[id]
	if a == nil {
		a = &actor{id: id, label: id, hue: int8(len(s.actors)%Hues) + 1}
		s.byID[id] = a
		s.actors = append(s.actors, a)
	}
	return a
}

func drawSequence(lines []string, maxW int) (*Canvas, error) {
	s := &sequence{byID: map[string]*actor{}}
	depth, number, counting := 0, 0, false
	var frames []int
	for _, l := range lines {
		l = strings.TrimSuffix(l, ";")
		word, rest, _ := strings.Cut(l, " ")
		switch strings.ToLower(word) {
		case "participant", "actor", "create":
			if m := reActor.FindStringSubmatch(l); m != nil {
				id, _, _ := strings.Cut(m[2], "@{")
				a := s.actor(id)
				a.person = m[1] == "actor"
				if m[3] != "" {
					a.label = label(m[3])
				}
			}
			continue
		case "autonumber":
			counting = true
			continue
		case "activate":
			s.steps = append(s.steps, step{kind: message, to: s.actor(rest), up: true})
			continue
		case "deactivate":
			s.steps = append(s.steps, step{kind: message, from: s.actor(rest), down: true})
			continue
		case "loop", "alt", "opt", "par", "critical", "break", "rect":
			frames = append(frames, len(s.steps))
			name := strings.ToLower(word)
			if name == "rect" {
				name, rest = "", ""
			}
			s.steps = append(s.steps, step{kind: open, frame: name, text: label(rest), depth: depth, first: 1 << 30, end: -1})
			depth++
			continue
		case "else", "and", "option":
			s.steps = append(s.steps, step{kind: split, text: label(rest), depth: depth - 1})
			continue
		case "end":
			if depth > 0 {
				depth--
				s.steps = append(s.steps, step{kind: shut, depth: depth, first: frames[len(frames)-1]})
				frames = frames[:len(frames)-1]
			}
			continue
		case "box", "title", "title:", "acctitle:", "accdescr:", "links", "link", "destroy", "properties":
			continue
		}
		if m := reSeqNote.FindStringSubmatch(l); m != nil {
			st := step{kind: noteStep, text: label(m[3]), depth: depth}
			for i, id := range strings.Split(m[2], ",") {
				if a := s.actor(id); i == 0 {
					st.from, st.to = a, a
				} else {
					st.to = a
				}
			}
			st.frame = strings.ToLower(m[1])
			s.steps = append(s.steps, st)
			continue
		}
		m := reMessage.FindStringSubmatch(l)
		if m == nil {
			return nil, fmt.Errorf("can't read %q", l)
		}
		st := step{kind: message, from: s.actor(m[1]), to: s.actor(m[4]), text: label(m[5]), depth: depth, up: m[3] == "+", down: m[3] == "-"}
		st.dashed = strings.Contains(m[2], "--")
		st.both = strings.HasPrefix(m[2], "<<")
		switch {
		case strings.HasSuffix(m[2], ">>"):
			st.head = "arrow"
		case strings.HasSuffix(m[2], "x"):
			st.head = "cross"
		case strings.HasSuffix(m[2], ")"):
			st.head = "open"
		}
		if counting {
			number++
			st.text = fmt.Sprintf("%d. %s", number, st.text)
		}
		s.steps = append(s.steps, st)
	}
	if len(s.actors) == 0 {
		return nil, fmt.Errorf("this diagram is empty")
	}
	index := func(a *actor) int { return slices.Index(s.actors, a) }
	for i := range s.steps {
		if s.steps[i].kind != shut {
			continue
		}
		o := &s.steps[s.steps[i].first]
		for _, st := range s.steps[s.steps[i].first+1 : i] {
			for _, a := range []*actor{st.from, st.to} {
				if a != nil {
					o.first, o.end = min(o.first, index(a)), max(o.end, index(a))
				}
			}
			if st.kind == message && st.from != nil && st.from == st.to {
				o.end = max(o.end, min(index(st.from)+1, len(s.actors)-1))
			}
		}
		if o.end < 0 {
			o.first, o.end = 0, 0
		}
	}

	var best *Canvas
	for _, wrap := range []int{44, 34, 26, 20, 15, 11} {
		c := s.lay(wrap)
		if best == nil || c.W < best.W {
			best = c
		}
		if c.W <= maxW {
			break
		}
	}
	return best, nil
}

func (s *sequence) lay(wrap int) *Canvas {
	tall := s.measureActors(wrap)
	depth := s.frameDepth()
	w := s.positionActors(wrap, depth)
	h := 2 * (tall + 3)
	for i := range s.steps {
		gap, rows := s.stepRows(i)
		h += gap + rows
	}
	c := newCanvas(w, h)
	s.drawActors(c, 0, tall)
	for _, a := range s.actors {
		c.put(a.x, tall+1, "┬", Border, a.hue)
	}

	frames := s.drawSteps(c, tall+2)
	footer := h - tall - 2
	s.drawActors(c, footer, tall)
	for _, a := range s.actors {
		a.active = 0
		c.put(a.x, footer, "┴", Border, a.hue)
	}
	for _, f := range frames {
		s.drawFrame(c, f, depth)
	}
	return c
}

func (s *sequence) measureActors(wrap int) int {
	tall := 1
	for _, a := range s.actors {
		a.lines = wrapText(a.label, max(min(wrap, 22), 9))
		a.w = maxWidth(a.lines) + 4
		a.w += 1 - a.w%2
		a.active = 0
		tall = max(tall, len(a.lines))
	}
	return tall
}

func (s *sequence) frameDepth() int {
	deepest := 0
	for _, st := range s.steps {
		deepest = max(deepest, st.depth+1)
	}
	if !slices.ContainsFunc(s.steps, func(st step) bool { return st.kind == open }) {
		deepest = 0
	}
	return deepest
}

func (s *sequence) positionActors(wrap, deepest int) int {
	index := func(a *actor) int { return slices.Index(s.actors, a) }
	n := len(s.actors)
	dist := make([]int, n)
	for i := range n - 1 {
		dist[i] = s.actors[i].w/2 + s.actors[i+1].w/2 + 3
	}
	left, right := s.actors[0].w/2+deepest*2, s.actors[n-1].w/2+deepest*2
	ensureSpace := func(first, last, needed int) {
		gaps := dist[first:last]
		for _, gap := range gaps {
			needed -= gap
		}
		for i := range needed {
			gaps[i%len(gaps)]++
		}
	}
	for i := range s.steps {
		st := &s.steps[i]
		switch {
		case st.kind == message && st.from != nil && st.to != nil && st.from != st.to:
			a, b := index(st.from), index(st.to)
			a, b = min(a, b), max(a, b)
			st.lines = wrapText(st.text, wrap+(b-a-1)*8)
			ensureSpace(a, b, maxWidth(st.lines)+4)
		case st.kind == message && st.from != nil && st.from == st.to:
			st.lines = wrapText(st.text, wrap)
			if a := index(st.from); a+1 < n {
				ensureSpace(a, a+1, maxWidth(st.lines)+7)
			} else {
				right = max(right, maxWidth(st.lines)+6+deepest*2)
			}
		case st.kind == noteStep:
			a, b := index(st.from), index(st.to)
			a, b = min(a, b), max(a, b)
			st.lines = wrapText(st.text, wrap+(b-a)*10)
			w := maxWidth(st.lines) + 4
			switch st.frame {
			case "left of":
				if a == 0 {
					left = max(left, w+2)
				} else {
					ensureSpace(a-1, a, w+3)
				}
			case "right of":
				if b == n-1 {
					right = max(right, w+2)
				} else {
					ensureSpace(b, b+1, w+3)
				}
			default:
				if a < b {
					ensureSpace(a, b, w-4)
				} else {
					half := w/2 + 1
					if a == 0 {
						left = max(left, half+deepest*2)
					} else {
						ensureSpace(a-1, a, half+2)
					}
					if a == n-1 {
						right = max(right, half+deepest*2)
					} else {
						ensureSpace(a, a+1, half+2)
					}
				}
			}
		}
	}
	x := left
	for i, a := range s.actors {
		a.x = x
		x += dist[i]
	}
	return s.actors[n-1].x + right + 1
}

func (st step) height() int {
	switch st.kind {
	case message:
		if st.from == nil || st.to == nil {
			return 0
		}
		if st.from == st.to {
			return len(st.lines) + 2
		}
		if st.text == "" {
			return 2
		}
		return len(st.lines) + 1
	case noteStep:
		return len(st.lines) + 2
	case open, split:
		return 2
	}
	return 1
}

func (s *sequence) stepRows(i int) (gap, rows int) {
	st := s.steps[i]
	rows = st.height()
	followsMessage := i > 0 && s.steps[i-1].kind == message
	if st.kind == noteStep || st.kind == message && rows > 0 && followsMessage {
		gap = 1
	}
	return gap, rows
}

func (s *sequence) drawActors(c *Canvas, y, tall int) {
	for _, a := range s.actors {
		x0 := a.x - a.w/2
		c.tint(x0, y, x0+a.w-1, y+tall+1, a.hue, 0)
		glyphs := "┌┐└┘─│"
		if a.person {
			glyphs = "╭╮╰╯─│"
		}
		c.box(x0, y, x0+a.w-1, y+tall+1, glyphs, Border, a.hue)
		for k, l := range a.lines {
			c.text(x0+(a.w-width(l))/2, y+1+k+(tall-len(a.lines))/2, l, Strong, a.hue)
		}
	}
}

func (s *sequence) drawLifelines(c *Canvas, y0, y1 int) {
	for y := y0; y < y1; y++ {
		for _, a := range s.actors {
			if a.active > 0 {
				c.put(a.x, y, "┃", Border, a.hue)
			} else {
				c.put(a.x, y, "┆", Line, a.hue)
			}
		}
	}
}

type sequenceFrame struct {
	st   step
	y    int
	cuts []int
	text []string
}

func (s *sequence) drawSteps(c *Canvas, y int) []sequenceFrame {
	var stack, frames []sequenceFrame
	s.drawLifelines(c, y, y+1)
	y++
	for i, st := range s.steps {
		gap, rows := s.stepRows(i)
		s.drawLifelines(c, y, y+gap+rows)
		y += gap
		switch st.kind {
		case message:
			st.drawMessage(c, y, rows)
		case noteStep:
			st.drawNote(c, y, rows)
		case open:
			stack = append(stack, sequenceFrame{st: st, y: y})
		case split:
			if k := len(stack) - 1; k >= 0 {
				stack[k].cuts = append(stack[k].cuts, y)
				stack[k].text = append(stack[k].text, st.text)
			}
		case shut:
			if k := len(stack) - 1; k >= 0 {
				f := stack[k]
				f.st.depth = st.depth
				stack = stack[:k]
				f.cuts = append(f.cuts, y)
				frames = append(frames, f)
			}
		}
		y += rows
	}
	s.drawLifelines(c, y, y+1)
	return frames
}

func (st step) updateActivation() {
	if st.up && st.to != nil {
		st.to.active++
	}
	if st.down && st.from != nil {
		st.from.active = max(st.from.active-1, 0)
	}
}

func (st step) drawMessage(c *Canvas, y, rows int) {
	if rows == 0 {
		st.updateActivation()
		return
	}
	kind := solid
	if st.dashed {
		kind = dotted
	}
	dash := glyph(east|west, kind)
	if st.from == st.to {
		st.drawSelfMessage(c, y, dash)
		return
	}
	a, b := st.from.x, st.to.x
	at := y + rows - 1
	lo, hi := min(a, b), max(a, b)
	for k, l := range st.lines {
		if width(l)+2 < hi-lo-1 {
			l = " " + l + " "
		}
		c.text(lo+(hi-lo+1-width(l))/2, y+k, l, Label, st.from.hue)
	}
	for x := lo + 1; x < hi; x++ {
		c.put(x, at, dash, Line, st.from.hue)
	}
	out, tip, back := "├", "▶", "◀"
	if a > b {
		out, tip, back = "┤", "◀", "▶"
	}
	c.put(a, at, out, Line, st.from.hue)
	c.put(b, at, "┆", Line, st.to.hue)
	d := sign(b - a)
	switch st.head {
	case "arrow":
		c.put(b-d, at, tip, Arrow, st.from.hue)
	case "cross":
		c.put(b-d, at, "✕", Arrow, st.from.hue)
	case "open":
		c.put(b-d, at, map[int]string{1: "▷", -1: "◁"}[d], Arrow, st.from.hue)
	}
	if st.both {
		c.put(a+d, at, back, Arrow, st.from.hue)
	}
	st.updateActivation()
	if st.to.active > 0 {
		c.put(b, at, "┃", Border, st.to.hue)
	}
}

func (st step) drawSelfMessage(c *Canvas, y int, dash string) {
	x := st.from.x
	for k, l := range st.lines {
		c.text(x+4, y+k, l, Label, st.from.hue)
	}
	top := y + len(st.lines)
	c.put(x, top, "├", Line, st.from.hue)
	c.put(x+1, top, dash, Line, st.from.hue)
	c.put(x+2, top, dash, Line, st.from.hue)
	c.put(x+3, top, "╮", Line, st.from.hue)
	c.put(x+1, top+1, "◀", Arrow, st.from.hue)
	c.put(x+2, top+1, dash, Line, st.from.hue)
	c.put(x+3, top+1, "╯", Line, st.from.hue)
}

func (st step) drawNote(c *Canvas, y, rows int) {
	w := maxWidth(st.lines) + 4
	a, b := min(st.from.x, st.to.x), max(st.from.x, st.to.x)
	x0 := (a+b)/2 - w/2
	switch st.frame {
	case "left of":
		x0 = a - w - 1
	case "right of":
		x0 = b + 2
	default:
		if a < b && w < b-a+5 {
			x0, w = a-2, b-a+5
		}
	}
	x0 = max(x0, 0)
	for yy := y; yy < y+rows; yy++ {
		for x := x0; x < x0+w; x++ {
			c.put(x, yy, "", Blank, 0)
		}
	}
	c.tint(x0, y, x0+w-1, y+rows-1, Hues+1, 0)
	c.box(x0, y, x0+w-1, y+rows-1, "╭╮╰╯─│", Border, Hues+1)
	for k, l := range st.lines {
		c.text(x0+(w-width(l))/2, y+1+k, l, Text, Hues+1)
	}
}

func (s *sequence) drawFrame(c *Canvas, f sequenceFrame, deepest int) {
	in := (deepest - 1 - f.st.depth) * 2
	a, b := s.actors[f.st.first], s.actors[f.st.end]
	x0, x1 := max(a.x-a.w/2-in, 0), min(b.x+b.w/2+in, c.W-1)
	if f.st.end == len(s.actors)-1 {
		x1 = max(x1, min(c.W-1-f.st.depth*2, c.W-1))
	}
	y1 := f.cuts[len(f.cuts)-1]
	side := func(y int, l, r string) {
		c.put(x0, y, l, Frame, 0)
		c.put(x1, y, r, Frame, 0)
	}
	bar := func(y int, ch, l, r string) {
		for x := x0 + 1; x < x1; x++ {
			if p := c.at(x, y); p.Role == Blank || p.Role == Line || p.Role == Border {
				c.put(x, y, ch, Frame, 0)
			}
		}
		side(y, l, r)
	}
	for yy := f.y + 1; yy < y1; yy++ {
		side(yy, "│", "│")
	}
	bar(f.y, "─", "╭", "╮")
	bar(y1, "─", "╰", "╯")
	title := strings.TrimSpace(f.st.frame + "  " + f.st.text)
	if title != "" {
		c.text(x0+2, f.y, " "+cut(title, max(x1-x0-5, 1))+" ", FrameTitle, 0)
	}
	for k, yy := range f.cuts[:len(f.cuts)-1] {
		bar(yy, "╌", "├", "┤")
		text := f.text[k]
		if text == "" {
			text = "else"
		}
		c.text(x0+2, yy, " "+cut(text, max(x1-x0-5, 1))+" ", FrameTitle, 0)
	}
}
