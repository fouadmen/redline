package diagram

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const maxServices = 100

type part struct {
	id, icon, title      string
	group, junction      bool
	in                   *part
	kids                 []*part
	lines                []string
	col, row, w, h       int
	colW, rowH           []int
	contentW, contentH   int
	gapAfterColumn, gapY int
	box                  rect
}

type archEnd struct {
	part    *part
	side    int
	arrow   bool
	ofGroup bool
}

type archEdge struct {
	from, to archEnd
	label    string
}

type architecture struct {
	title  string
	root   *part
	byID   map[string]*part
	edges  []archEdge
	aligns [][]*part
	column []bool
	widest int
}

const sideLetters = "TRBL"

func (a *architecture) declare(kind, rest string) error {
	length := strings.IndexFunc(rest, func(r rune) bool { return r != '-' && !isWord(r) })
	if length < 0 {
		length = len(rest)
	}
	p := &part{id: rest[:length], group: kind == "group", junction: kind == "junction"}
	rest = strings.TrimSpace(rest[length:])
	if icon, ok := strings.CutPrefix(rest, "("); ok && !p.junction {
		name, after, closed := strings.Cut(icon, ")")
		if !closed {
			return fmt.Errorf("can't read the icon of %q", p.id)
		}
		p.icon, rest = name[strings.LastIndexByte(name, ':')+1:], strings.TrimSpace(after)
	}
	if text, ok := strings.CutPrefix(rest, `"`); ok && kind == "service" {
		name, after, closed := strings.Cut(text, `"`)
		if !closed {
			return fmt.Errorf("a quote is not closed for %q", p.id)
		}
		p.icon, rest = label(name), strings.TrimSpace(after)
	}
	if inside, ok := strings.CutPrefix(rest, "["); ok && !p.junction {
		closing := closingBracket(inside)
		if closing < 0 {
			return fmt.Errorf("can't read the label of %q", p.id)
		}
		p.title, rest = label(strings.Trim(inside[:closing], `'`)), strings.TrimSpace(inside[closing+1:])
	}
	parent := a.root
	if name, ok := strings.CutPrefix(rest, "in "); ok {
		parent = a.byID[strings.TrimSpace(name)]
		if parent == nil || !parent.group {
			return fmt.Errorf("there is no group %q", strings.TrimSpace(name))
		}
		rest = ""
	}
	switch {
	case p.id == "" || rest != "":
		return fmt.Errorf("can't read the %s %q", kind, p.id)
	case a.byID[p.id] != nil:
		return fmt.Errorf("%q is declared twice", p.id)
	case len(a.byID) >= maxServices:
		return errors.New("this diagram is too big to draw")
	}
	depth := 0
	for up := parent; up != nil; up = up.in {
		depth++
	}
	if depth > maxNesting {
		return errors.New("these groups are nested too deeply to draw")
	}
	if p.title == "" && !p.junction {
		p.title = p.id
	}
	p.in, a.byID[p.id] = parent, p
	parent.kids = append(parent.kids, p)
	return nil
}

func closingBracket(s string) int {
	quoted := false
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '"':
			quoted = !quoted
		case s[i] == ']' && !quoted:
			return i
		}
	}
	return -1
}

func (a *architecture) end(id, side string) (archEnd, error) {
	id, ofGroup := strings.CutSuffix(strings.TrimSpace(id), "{group}")
	p := a.byID[id]
	at := strings.Index(sideLetters, strings.TrimSpace(side))
	switch {
	case p == nil || p.group:
		return archEnd{}, fmt.Errorf("there is no service %q", id)
	case at < 0 || len(strings.TrimSpace(side)) != 1:
		return archEnd{}, fmt.Errorf("a side is L, R, T or B, not %q", side)
	case ofGroup && p.in == a.root:
		return archEnd{}, fmt.Errorf("%q is not in a group", id)
	}
	return archEnd{part: p, side: at, ofGroup: ofGroup}, nil
}

func (a *architecture) edge(line string) error {
	left, right, plain := strings.Cut(line, "--")
	text := ""
	if before, after, ok := strings.Cut(line, "-["); ok {
		inside, rest, closed := strings.Cut(after, "]-")
		if !closed {
			return fmt.Errorf("can't read %q", line)
		}
		left, right, text, plain = before, rest, label(inside), true
	}
	if !plain {
		return fmt.Errorf("can't read %q", line)
	}
	left, right = strings.TrimSpace(left), strings.TrimSpace(right)
	trimmed := strings.TrimRight(left, "<>")
	tail := trimmed != left
	id, side, ok := strings.Cut(trimmed, ":")
	other := strings.TrimLeft(right, "<>")
	head := other != right
	farSide, farID, okFar := strings.Cut(other, ":")
	if !ok || !okFar {
		return fmt.Errorf("can't read %q", line)
	}
	from, err := a.end(id, side)
	if err != nil {
		return err
	}
	to, err := a.end(farID, farSide)
	if err != nil {
		return err
	}
	from.arrow, to.arrow = tail, head
	if len(a.edges) >= 2*maxServices {
		return errors.New("this diagram is too big to draw")
	}
	a.edges = append(a.edges, archEdge{from, to, text})
	return nil
}

func (a *architecture) statement(l string) error {
	word, rest, _ := strings.Cut(l, " ")
	rest = strings.TrimSpace(rest)
	switch word {
	case "group", "service", "junction":
		return a.declare(word, rest)
	case "title":
		a.title = label(rest)
		return nil
	case "align":
		fields := strings.Fields(rest)
		if len(fields) < 3 || fields[0] != "row" && fields[0] != "column" {
			return fmt.Errorf("can't read %q", l)
		}
		var members []*part
		for _, id := range fields[1:] {
			p := a.byID[id]
			if p == nil || p.group {
				return fmt.Errorf("there is no service %q to align", id)
			}
			members = append(members, p)
		}
		a.aligns, a.column = append(a.aligns, members), append(a.column, fields[0] == "column")
		return nil
	}
	return a.edge(l)
}

func parseArchitecture(lines []string) (*architecture, error) {
	a := &architecture{root: &part{group: true}, byID: map[string]*part{}}
	for i, l := range lines {
		if i == 0 {
			_, l, _ = strings.Cut(l, " ")
		}
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if err := a.statement(l); err != nil {
			return nil, err
		}
	}
	if len(a.root.kids) == 0 {
		return nil, errors.New("this diagram is empty")
	}
	return a, nil
}

func childOf(group, p *part) *part {
	for ; p != nil; p = p.in {
		if p.in == group {
			return p
		}
	}
	return nil
}

var steps = [4]point{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

func offset(from, to int) point {
	d := steps[from]
	if from%2 != to%2 {
		d = point{d.x - steps[to].x, d.y - steps[to].y}
	}
	return d
}

type spots map[point]*part

func (s spots) place(p *part, want, direction point) {
	for k := 0; ; k++ {
		for _, side := range [...]int{0, 1, -1, 2, -2} {
			at := point{want.x + k*direction.x + side*abs(direction.y), want.y + k*direction.y + side*abs(direction.x)}
			if s[at] == nil {
				s[at], p.col, p.row = p, at.x, at.y
				return
			}
		}
	}
}

type neighbour struct {
	to    *part
	delta point
}

func (a *architecture) neighbours(g *part) map[*part][]neighbour {
	out := map[*part][]neighbour{}
	for _, e := range a.edges {
		from, to := childOf(g, e.from.part), childOf(g, e.to.part)
		if from == nil || to == nil || from == to {
			continue
		}
		out[from] = append(out[from], neighbour{to, offset(e.from.side, e.to.side)})
		out[to] = append(out[to], neighbour{from, offset(e.to.side, e.from.side)})
	}
	return out
}

func (a *architecture) arrange(g *part) {
	near := a.neighbours(g)
	taken := spots{}
	placed := map[*part]bool{}
	for _, first := range g.kids {
		if placed[first] {
			continue
		}
		right := 0
		for at := range taken {
			right = max(right, at.x+1)
		}
		taken.place(first, point{right, 0}, point{1, 0})
		placed[first] = true
		for queue := []*part{first}; len(queue) > 0; queue = queue[1:] {
			p := queue[0]
			for _, n := range near[p] {
				if placed[n.to] {
					continue
				}
				taken.place(n.to, point{p.col + n.delta.x, p.row + n.delta.y}, n.delta)
				placed[n.to] = true
				queue = append(queue, n.to)
			}
		}
	}
	a.align(g)
	a.centre(g, near)
}

func (a *architecture) aligned(p *part) bool {
	return slices.ContainsFunc(a.aligns, func(members []*part) bool {
		return slices.ContainsFunc(members, func(m *part) bool { return childOf(p.in, m) == p })
	})
}

func (a *architecture) centre(g *part, near map[*part][]neighbour) {
	for _, p := range g.kids {
		links := near[p]
		if len(links) < 2 || a.aligned(p) {
			continue
		}
		var cols, rows []int
		for _, n := range links {
			if n.delta.x == 0 {
				cols = append(cols, n.to.col)
			}
			if n.delta.y == 0 {
				rows = append(rows, n.to.row)
			}
		}
		col, row := p.col, p.row
		switch len(links) {
		case len(cols):
			col = median(cols)
		case len(rows):
			row = median(rows)
		}
		if !slices.ContainsFunc(g.kids, func(o *part) bool { return o != p && o.col == col && o.row == row }) {
			p.col, p.row = col, row
		}
	}
}

func median(values []int) int {
	slices.Sort(values)
	return values[len(values)/2]
}

func (a *architecture) align(g *part) {
	for i, members := range a.aligns {
		var line []*part
		for _, m := range members {
			if c := childOf(g, m); c != nil && !slices.Contains(line, c) {
				line = append(line, c)
			}
		}
		for k := 1; k < len(line); k++ {
			before, p := line[k-1], line[k]
			if a.column[i] {
				p.col, p.row = before.col, max(p.row, before.row+1)
			} else {
				p.row, p.col = before.row, max(p.col, before.col+1)
			}
			for slices.ContainsFunc(g.kids, func(o *part) bool { return o != p && o.col == p.col && o.row == p.row }) {
				if a.column[i] {
					p.row++
				} else {
					p.col++
				}
			}
		}
	}
}

func ranks(kids []*part, of func(*part) *int) int {
	var used []int
	for _, k := range kids {
		used = append(used, *of(k))
	}
	slices.Sort(used)
	used = slices.Compact(used)
	for _, k := range kids {
		*of(k), _ = slices.BinarySearch(used, *of(k))
	}
	return len(used)
}

func (a *architecture) measure(p *part, wrap int) {
	switch {
	case p.junction:
		p.w, p.h = 3, 1
		return
	case !p.group:
		p.w, p.h = a.widest, len(p.lines)+2
		if p.icon == "database" || p.icon == "disk" {
			p.h++
		}
		return
	}
	for _, k := range p.kids {
		a.measure(k, wrap)
	}
	a.arrange(p)
	cols, rows := ranks(p.kids, func(k *part) *int { return &k.col }), ranks(p.kids, func(k *part) *int { return &k.row })
	p.colW, p.rowH = make([]int, cols), make([]int, rows)
	for _, k := range p.kids {
		p.colW[k.col], p.rowH[k.row] = max(p.colW[k.col], k.w), max(p.rowH[k.row], k.h)
	}
	p.gapAfterColumn, p.gapY = 4, 2
	for _, e := range a.edges {
		from, to := childOf(p, e.from.part), childOf(p, e.to.part)
		switch {
		case from == nil || to == nil || from == to || e.label == "":
		case from.row == to.row:
			p.gapAfterColumn = max(p.gapAfterColumn, width(e.label)+5)
		default:
			p.gapY = 4
		}
	}
	gapsX, gapsY := same(p.gapAfterColumn, cols), same(p.gapY, rows)
	p.contentW, p.contentH = total(p.colW, gapsX, 0, cols), total(p.rowH, gapsY, 0, rows)
	p.w, p.h = p.contentW, p.contentH
	if p != a.root {
		p.w, p.h = max(p.w+4, width(p.caption())+6), p.h+4
	}
}

func same(v, n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func (p *part) caption() string {
	if p.icon == "" {
		return p.title
	}
	return p.title + " «" + p.icon + "»"
}

func (a *architecture) place(p *part, box rect) {
	p.box = box
	if !p.group {
		if p.junction {
			x, y := (box.x0+box.x1)/2, (box.y0+box.y1)/2
			p.box = rect{x, y, x, y}
		}
		return
	}
	x0 := box.x0 + (box.x1-box.x0+1-p.contentW)/2
	y0 := box.y0 + (box.y1-box.y0+1-p.contentH)/2
	gapsX, gapsY := same(p.gapAfterColumn, len(p.colW)), same(p.gapY, len(p.rowH))
	for _, k := range p.kids {
		x, y := x0+total(p.colW, gapsX, 0, k.col), y0+total(p.rowH, gapsY, 0, k.row)
		if k.col > 0 {
			x += p.gapAfterColumn
		}
		if k.row > 0 {
			y += p.gapY
		}
		cell := rect{x, y, x + p.colW[k.col] - 1, y + p.rowH[k.row] - 1}
		if !k.group && !k.junction {
			cell = rect{x + (p.colW[k.col]-k.w)/2, y, x + (p.colW[k.col]-k.w)/2 + k.w - 1, cell.y1}
		}
		a.place(k, cell)
	}
}

func (a *architecture) each(p *part, visit func(*part)) {
	for _, k := range p.kids {
		visit(k)
		a.each(k, visit)
	}
}

func (e archEnd) box() rect {
	if e.ofGroup {
		return e.part.in.box
	}
	return e.part.box
}

func (a *architecture) draw() *Canvas {
	w, h := a.root.w+2, a.root.h+2
	a.place(a.root, rect{1, 1, w - 2, h - 2})
	var walls, groups []rect
	a.each(a.root, func(p *part) {
		if p.group {
			groups = append(groups, p.box)
		} else {
			walls = append(walls, p.box)
		}
	})
	sideBits := [4]sides{sides(north), sides(east), sides(south), sides(west)}
	var links []gridLink
	var legend []string
	for _, e := range a.edges {
		l := gridLink{from: e.from.box(), to: e.to.box(), fromSides: sideBits[e.from.side], toSides: sideBits[e.to.side], label: e.label, hue: laneHue(0)}
		if e.from.arrow {
			l.tail = "arrow"
		}
		if e.to.arrow {
			l.head = "arrow"
		}
		links = append(links, l)
		if e.label != "" {
			legend = append(legend, wrapName(e.from.part.title+" → "+e.to.part.title+": "+e.label, w, w)...)
		}
	}
	c := newCanvas(w, h+len(legend))
	a.each(a.root, func(p *part) {
		if p.group {
			c.openFrame(p.box, 0)
		}
	})
	var placed []routed
	missed := 0
	if len(links) > 0 {
		r := newRouter(w, h, walls, groups)
		done, unrouted := c.wireUp(r, links)
		placed, missed = done, len(unrouted)
	}
	hue := 0
	a.each(a.root, func(p *part) {
		if !p.group && !p.junction {
			c.service(p, laneHue(hue))
			hue++
		}
	})
	for _, l := range placed {
		c.arrowTips(l)
	}
	a.each(a.root, func(p *part) {
		switch {
		case p.group:
			c.closeFrame(p.box, p.caption())
		case p.junction:
			c.junction(p.box.x0, p.box.y0)
		}
	})
	for _, l := range placed {
		if !c.labelPath(l, walls) {
			missed++
		}
	}
	if missed == 0 {
		return c.trimmed(h)
	}
	for k, line := range legend {
		c.text(0, h+k, line, Label, 0)
	}
	return c
}

func (c *Canvas) service(p *part, hue int8) {
	shapes := map[string]shape{"database": store, "disk": store, "cloud": round, "internet": round}
	c.node(&node{shape: shapes[p.icon], lines: p.lines, hue: hue}, p.box.x0, p.box.y0, p.box.x1, p.box.y1)
}

func (c *Canvas) junction(x, y int) {
	var mask uint8
	for i, side := range [...]struct{ dx, dy int }{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
		if c.at(x+side.dx, y+side.dy).Role == Arrow || c.touches(x+side.dx, y+side.dy, [...]uint8{south, west, north, east}[i]) {
			mask |= [...]uint8{north, east, south, west}[i]
		}
	}
	text := "●"
	if mask != 0 {
		text = glyph(mask, solid)
	}
	c.put(x, y, text, Line, laneHue(0))
}

func (a *architecture) wrapServices(wrap int) {
	a.widest = 0
	a.each(a.root, func(p *part) {
		if p.group || p.junction {
			return
		}
		p.lines = wrapText(p.title, wrap)
		if p.icon != "" {
			p.lines = append([]string{"«" + p.icon + "»"}, p.lines...)
		}
		a.widest = max(a.widest, maxWidth(p.lines)+4|1)
	})
}

func drawArchitecture(lines []string, maxW int) (*Canvas, error) {
	a, err := parseArchitecture(lines)
	if err != nil {
		return nil, err
	}
	for _, wrap := range []int{20, 14, 9} {
		a.wrapServices(wrap)
		a.measure(a.root, wrap)
		if a.root.w+2 <= maxW {
			break
		}
	}
	return titled(a.draw(), a.title, maxW), nil
}
