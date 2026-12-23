package diagram

import (
	"regexp"
	"slices"
	"strings"
)

type actor struct {
	id, label, kind                   string
	person, created, destroyed, alive bool
	box                               *actorBox
	lines                             []string
	x                                 int
	w                                 int
	hue                               int8
	active                            int
}

type actorBox struct {
	title string
	color uint32
}

type stepKind uint8

const (
	message stepKind = iota
	noteStep
	frameOpen
	split
	shut
)

type step struct {
	arrow
	kind                 stepKind
	from, to             *actor
	text                 string
	lines                []string
	up, down             bool
	fromCentre, toCentre bool
	frame                string
	first, end           int
	depth                int
	creates, destroys    *actor
	left, right          int
}

var reSeqNote = regexp.MustCompile(`(?i)^note\s+(left of|right of|over)\s+([^:]+?)\s*:\s*(.*)$`)

type sequence struct {
	title  string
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
	s, err := parseSequence(lines)
	if err != nil {
		return nil, err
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
	return titled(best, s.title, maxW), nil
}

func (s *sequence) lay(wrap int) *Canvas {
	tall := s.measureActors(wrap)
	depth := s.frameDepth()
	w := s.positionActors(wrap, depth)
	w = s.placeFrames(depth, w)
	boxes := s.boxSpans()
	pad := 0
	if len(boxes) > 0 {
		pad = 1
	}
	h := 2 * (tall + 3 + pad)
	for i := range s.steps {
		gap, rows := s.stepRows(i)
		h += gap + rows
	}
	c := newCanvas(w, h)
	for _, b := range boxes {
		s.drawBox(c, b)
	}
	footer := h - tall - 2 - pad
	for _, a := range s.actors {
		a.alive, a.active = !a.created, 0
		if a.alive {
			s.drawActor(c, a, pad, tall)
			c.put(a.x, pad+tall+1, "┬", Border, a.hue)
		}
	}
	frames := s.drawSteps(c, pad+tall+2)
	for _, a := range s.actors {
		a.active = 0
		if !a.destroyed {
			s.drawActor(c, a, footer, tall)
			c.put(a.x, footer, "┴", Border, a.hue)
		}
	}
	for _, f := range frames {
		s.drawFrame(c, f)
	}
	return c
}

type boxSpan struct {
	box              *actorBox
	first, last, pad int
}

func (s *sequence) boxSpans() []boxSpan {
	var out []boxSpan
	for i, a := range s.actors {
		if a.box == nil {
			continue
		}
		if k := slices.IndexFunc(out, func(b boxSpan) bool { return b.box == a.box }); k >= 0 {
			out[k].last = i
		} else {
			out = append(out, boxSpan{a.box, i, i, 2})
		}
	}
	for i, b := range out {
		inner := s.actors[b.first].w/2 + s.actors[b.last].w/2
		for k := b.first; k < b.last; k++ {
			inner += s.actors[k].w/2 + s.actors[k+1].w/2 + 3
		}
		out[i].pad = max(b.pad, (width(b.box.title)+6-inner+1)/2)
	}
	return out
}

func (s *sequence) drawBox(c *Canvas, b boxSpan) {
	a, z := s.actors[b.first], s.actors[b.last]
	x0, x1 := max(a.x-a.w/2-b.pad, 0), min(z.x+z.w/2+b.pad, c.W-1)
	c.box(x0, 0, x1, c.H-1, "╭╮╰╯─│", Frame, 0)
	if b.box.color != 0 {
		c.colorBorder(x0, 0, x1, c.H-1, b.box.color)
	}
	if b.box.title != "" {
		c.text(x0+2, 0, " "+cut(b.box.title, x1-x0-4)+" ", FrameTitle, 0)
	}
}

func frameTitleWidth(st step) int {
	return max(min(width(st.frame)+width(st.text)+8, 30), 18)
}

func (s *sequence) placeFrames(deepest, w int) int {
	type open struct{ at, need, inner int }
	var stack []open
	for i := range s.steps {
		if s.steps[i].kind == shut {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			st := &s.steps[top.at]
			in := (deepest - 1 - st.depth) * 2
			a, b := s.actors[st.first], s.actors[st.end]
			st.left = max(a.x-a.w/2-in, 0)
			st.right = min(b.x+b.w/2+in, w-1)
			if st.end == len(s.actors)-1 {
				st.right = max(st.right, w-1-st.depth*2)
			}
			st.right = max(st.right, st.left+top.need, top.inner+2)
			w = max(w, st.right+1)
			if len(stack) > 0 {
				stack[len(stack)-1].inner = max(stack[len(stack)-1].inner, st.right)
			}
		}
		switch st := s.steps[i]; {
		case st.kind == frameOpen:
			stack = append(stack, open{at: i, need: frameTitleWidth(st)})
		case st.kind == split && len(stack) > 0:
			stack[len(stack)-1].need = max(stack[len(stack)-1].need, frameTitleWidth(st))
		}
	}
	for i := range s.steps {
		st := &s.steps[i]
		if st.kind != frameOpen {
			continue
		}
		room := max(st.right-st.left-4, 8)
		prefix := ""
		if st.frame != "" {
			prefix = st.frame + "  "
		}
		textRoom := max(room-width(prefix), 8)
		st.lines = wrapName(st.text, textRoom, textRoom)
		st.lines[0] = strings.TrimSpace(prefix + st.lines[0])
		nested := 0
		for k := i + 1; k < len(s.steps) && nested >= 0; k++ {
			switch s.steps[k].kind {
			case frameOpen:
				nested++
			case shut:
				nested--
			case split:
				if nested == 0 {
					text := s.steps[k].text
					if text == "" {
						text = "else"
					}
					s.steps[k].lines = wrapName(text, room, room)
				}
			}
		}
	}
	return w
}

func (s *sequence) measureActors(wrap int) int {
	tall := 1
	for _, a := range s.actors {
		a.lines = wrapText(a.label, max(min(wrap, 22), 9))
		if a.kind != "" && a.kind != "participant" && a.kind != "actor" {
			a.lines = append(a.lines, "«"+a.kind+"»")
		}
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
	if !slices.ContainsFunc(s.steps, func(st step) bool { return st.kind == frameOpen }) {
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
	boxes := s.boxSpans()
	for _, b := range boxes {
		if b.first == 0 {
			left += b.pad
		} else {
			dist[b.first-1] += b.pad
		}
		if b.last == n-1 {
			right += b.pad
		} else {
			dist[b.last] += b.pad
		}
	}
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
			room := maxWidth(st.lines) + 4
			if st.creates != nil {
				room += st.creates.w / 2
			}
			ensureSpace(a, b, room)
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
		rows := len(st.lines) + 1
		if st.from == st.to {
			rows++
		}
		if st.creates != nil {
			rows = len(st.lines) + len(st.creates.lines) + 1
		}
		if st.destroys != nil {
			rows++
		}
		return rows
	case noteStep:
		return len(st.lines) + 2
	case frameOpen, split:
		return len(st.lines) + 1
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

func (s *sequence) drawActor(c *Canvas, a *actor, y, tall int) {
	x0 := a.x - a.w/2
	c.tint(x0, y, x0+a.w-1, y+tall+1, a.hue, 0)
	glyphs := "┌┐└┘─│"
	if a.person {
		glyphs = "╭╮╰╯─│"
	}
	c.box(x0, y, x0+a.w-1, y+tall+1, glyphs, Border, a.hue)
	for k, l := range a.lines {
		role := Strong
		if strings.HasPrefix(l, "«") {
			role = Muted
		}
		c.text(x0+(a.w-width(l))/2, y+1+k+(tall-len(a.lines))/2, l, role, a.hue)
	}
}

func (s *sequence) drawLifelines(c *Canvas, y0, y1 int) {
	for y := y0; y < y1; y++ {
		for _, a := range s.actors {
			switch {
			case !a.alive:
			case a.active > 0:
				c.put(a.x, y, "┃", Border, a.hue)
			default:
				c.put(a.x, y, "┆", Line, a.hue)
			}
		}
	}
}

type sequenceFrame struct {
	st   step
	y    int
	cuts []int
	text [][]string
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
			if a := st.creates; a != nil {
				at := y + len(st.lines) - 1
				s.drawActor(c, a, at, len(a.lines))
				side := a.x - a.w/2
				if st.from.x > a.x {
					side = a.x + a.w/2
				}
				c.put(side, at+1, map[bool]string{true: "┤", false: "├"}[st.from.x < a.x], Border, a.hue)
				a.alive = true
				c.put(a.x, at+len(a.lines)+1, "┬", Border, a.hue)
			}
			if a := st.destroys; a != nil {
				a.alive = false
				c.put(a.x, y+rows-1, "✕", Arrow, a.hue)
			}
		case noteStep:
			st.drawNote(c, y, rows)
		case frameOpen:
			stack = append(stack, sequenceFrame{st: st, y: y})
		case split:
			if k := len(stack) - 1; k >= 0 {
				stack[k].cuts = append(stack[k].cuts, y)
				stack[k].text = append(stack[k].text, st.lines)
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

func (st step) tipGlyph(pointsRight bool) string {
	i := 0
	if pointsRight {
		i = 1
	}
	switch st.head {
	case "arrow":
		return [2]string{"◀", "▶"}[i]
	case "cross":
		return "✕"
	case "open":
		return [2]string{"◁", "▷"}[i]
	case "upper":
		return [2]string{"↼", "⇀"}[i]
	case "lower":
		return [2]string{"↽", "⇁"}[i]
	}
	return ""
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
	d := sign(b - a)
	if st.creates != nil {
		b -= d * (st.to.w / 2)
	}
	at := y + len(st.lines)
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
	out := "├"
	if a > b {
		out = "┤"
	}
	c.put(a, at, out, Line, st.from.hue)
	if st.creates == nil {
		c.put(b, at, "┆", Line, st.to.hue)
	}
	tipAt, pointsRight := b-d, d > 0
	if st.atSource {
		tipAt, pointsRight = a+d, d < 0
	}
	if tip := st.tipGlyph(pointsRight); tip != "" {
		c.put(tipAt, at, tip, Arrow, st.from.hue)
	}
	if st.both {
		c.put(a+d, at, st.tipGlyph(d < 0), Arrow, st.from.hue)
	}
	st.updateActivation()
	if st.to.active > 0 && st.creates == nil {
		c.put(b, at, "┃", Border, st.to.hue)
	}
	if st.fromCentre {
		c.put(a, at, "○", Arrow, st.from.hue)
	}
	if st.toCentre {
		c.put(b, at, "○", Arrow, st.to.hue)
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
	tip := st.tipGlyph(false)
	if tip == "" {
		tip = dash
	}
	c.put(x+1, top+1, tip, Arrow, st.from.hue)
	c.put(x+2, top+1, dash, Line, st.from.hue)
	c.put(x+3, top+1, "╯", Line, st.from.hue)
	if st.fromCentre || st.toCentre {
		c.put(x, top, "○", Arrow, st.from.hue)
	}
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

func (s *sequence) drawFrame(c *Canvas, f sequenceFrame) {
	x0, x1 := f.st.left, f.st.right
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
	title := func(y int, lines []string) {
		for k, line := range lines {
			if line != "" {
				c.text(x0+2, y+k, " "+line+" ", FrameTitle, 0)
			}
		}
	}
	for yy := f.y + 1; yy < y1; yy++ {
		side(yy, "│", "│")
	}
	bar(f.y, "─", "╭", "╮")
	bar(y1, "─", "╰", "╯")
	title(f.y, f.st.lines)
	for k, yy := range f.cuts[:len(f.cuts)-1] {
		bar(yy, "╌", "├", "┤")
		title(yy, f.text[k])
	}
}
