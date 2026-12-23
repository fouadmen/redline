package diagram

import (
	"cmp"
	"slices"
	"strings"
)

type shape uint8

const (
	square shape = iota
	round
	diamond
	store
	double
	circle
	start
	end
	table
	note
	borderless
	openSided
	forkShape
	unseen
)

type row struct {
	lead, text, tail string
	rule             bool
}

type node struct {
	id          string
	label       string
	shape       shape
	rows        []row
	cl          *cluster
	classes     []string
	fg, bg      uint32
	borderColor uint32
	prose       []row
	glyphs      string
	hue         int8
	content     nodeContent

	lines      []string
	main, size int
	rank       int
	out, in    []*edge
}

type nodeContent interface {
	size() (w, h int)
	paint(c *Canvas, n *node, x0, y0, x1, y1 int)
}

type portFinder interface {
	port(name string, w, h int) (x, y int, ok bool)
}

type loopWriter interface{ writeLoop(text string) }

type turnable interface{ face(across bool) }

type edge struct {
	from, to         *node
	label            string
	kind             lineKind
	head, tail       string
	length           int
	hidden           bool
	back             bool
	lines            []string
	lineColor        uint32
	fromText, toText string
	fromPort, toPort string
}

type cluster struct {
	id, title  string
	bg         uint32
	parent     *cluster
	kids       []*cluster
	nodes      []*node
	ownDir     string
	dashed     bool
	concurrent bool

	min, max    int
	left, right int
	n           int
}

type graph struct {
	dir             string
	nodes           []*node
	byID            map[string]*node
	edges           []*edge
	clusters        []*cluster
	edgesNameGroups bool
	bulky           bool
}

func newGraph() *graph { return &graph{dir: "TB", byID: map[string]*node{}} }

func (g *graph) node(id string) *node {
	n := g.byID[id]
	if n == nil {
		n = &node{id: id, label: id}
		g.byID[id] = n
		g.nodes = append(g.nodes, n)
	}
	return n
}

type slot struct {
	n                     *node
	e                     *edge
	label                 bool
	main, size            int
	rank                  int
	cl                    *cluster
	positionIndex, offset int
	bary                  float64
	in, out               []*link
}

type link struct {
	from, to *slot
	e        *edge
	fromP    int
	toP      int
}

type try struct {
	dir  string
	wrap int
	gap  int
	most int

	pinned bool
}

func (g *graph) draw(maxW int) *Canvas {
	if g.edgesNameGroups {
		g.boxGroups(maxW)
		g.moveGroupEdgesInside()
	}
	g.writeLoopsInTheirNodes()
	parts := g.parts()
	if len(parts) == 0 {
		return nil
	}
	cs := make([]*Canvas, len(parts))
	for i, p := range parts {
		for _, n := range p.nodes {
			if n.hue == 0 {
				n.hue = int8(slices.Index(g.nodes, n)%Hues) + 1
			}
		}
		cs[i] = p.fit(maxW)
	}
	if len(cs) == 1 {
		return cs[0]
	}
	return pack(cs, maxW)
}

func (g *graph) writeLoopsInTheirNodes() {
	for _, e := range g.edges {
		n := e.from
		box, writable := n.content.(loopWriter)
		if n != e.to || e.hidden || n.content != nil && !writable || n.shape == start || n.shape == end {
			continue
		}
		text := "↻ " + strings.Join(strings.Fields(e.fromText+" "+e.label+" "+e.toText), " ")
		switch {
		case writable:
			box.writeLoop(strings.TrimSpace(text))
		case n.prose != nil:
			n.prose = append(n.prose, row{text: text})
		case n.shape == table:
			n.rows = append(n.rows, row{text: text})
		default:
			n.label += "\n" + strings.TrimSpace(text)
		}
		e.hidden = true
	}
}

func (g *graph) parts() []*graph {
	of := map[*node]int{}
	root := map[int]int{}
	find := func(i int) int {
		for root[i] != i {
			root[i] = root[root[i]]
			i = root[i]
		}
		return i
	}
	first := map[*cluster]int{}
	for i, n := range g.nodes {
		of[n], root[i] = i, i
		c := n.cl
		for c != nil && c.parent != nil {
			c = c.parent
		}
		if c != nil {
			if j, ok := first[c]; ok {
				root[find(i)] = find(j)
			} else {
				first[c] = i
			}
		}
	}
	for _, e := range g.edges {
		a, b := find(of[e.from]), find(of[e.to])
		root[max(a, b)] = min(a, b)
	}
	byRoot := map[int]*graph{}
	var out []*graph
	part := func(n *node) *graph {
		r := find(of[n])
		if byRoot[r] == nil {
			byRoot[r] = &graph{dir: g.dir, bulky: g.bulky}
			out = append(out, byRoot[r])
		}
		return byRoot[r]
	}
	for _, n := range g.nodes {
		p := part(n)
		p.nodes = append(p.nodes, n)
	}
	for _, e := range g.edges {
		p := part(e.from)
		p.edges = append(p.edges, e)
	}
	for _, c := range g.clusters {
		if n := firstNode(c, func(*node) bool { return true }); n != nil {
			p := part(n)
			p.clusters = append(p.clusters, c)
		}
	}
	return out
}

func pack(cs []*Canvas, maxW int) *Canvas {
	const gapX, gapY = 4, 1
	order := make([]int, len(cs))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(cs[b].W, cs[a].W) })
	width := max(maxW, cs[order[0]].W)
	floor := make([]int, width+gapX)
	type spot struct{ x, y int }
	spots := make([]spot, len(cs))
	w, h := 0, 0
	for _, i := range order {
		c := cs[i]
		best := spot{0, 1 << 30}
		for x := 0; x+c.W <= width; x++ {
			if x > 0 && floor[x-1] == floor[x] && x+c.W < width {
				continue
			}
			if y := slices.Max(floor[x : x+c.W+gapX]); y < best.y {
				best = spot{x, y}
			}
		}
		spots[i] = best
		for x := best.x; x < best.x+c.W+gapX; x++ {
			floor[x] = best.y + c.H + gapY
		}
		w, h = max(w, best.x+c.W), max(h, best.y+c.H)
	}
	out := newCanvas(w, h)
	for i, c := range cs {
		for y := range c.H {
			copy(out.Cells[(spots[i].y+y)*w+spots[i].x:], c.Row(y))
		}
	}
	return out
}

func (g *graph) fit(maxW int) *Canvas {
	other := map[string]string{"TB": "LR", "BT": "LR", "LR": "TB", "RL": "TB"}[g.dir]
	var tries []try
	for _, d := range []string{g.dir, other} {
		tries = append(tries, try{dir: d, wrap: 30, gap: 3}, try{dir: d, wrap: 22, gap: 2}, try{dir: d, wrap: 16, gap: 2}, try{dir: d, wrap: 11, gap: 1})
	}
	for _, most := range []int{maxW, maxW * 3 / 4, maxW / 2} {
		tries = append(tries, try{dir: "TB", wrap: 22, gap: 2, most: most})
	}
	if g.bulky {
		tries = []try{{dir: g.dir, wrap: 30, gap: 3}}
		for fifths := 5; fifths >= 2; fifths-- {
			tries = append(tries, try{dir: "TB", wrap: 22, gap: 2, most: maxW * fifths / 5})
		}
		tries = append(tries, try{dir: "TB", wrap: 16, gap: 1, most: maxW / 3}, try{dir: "LR", wrap: 16, gap: 2})
	}
	var best *Canvas
	for i, t := range tries {
		if len(g.nodes) > 60 && i > 0 && t.most != maxW {
			continue
		}
		c := g.lay(t)
		if c.W > maxW && len(g.nodes) <= 60 {
			t.pinned = true
			if c2 := g.lay(t); c2.W < c.W {
				c = c2
			}
		}
		if c.W <= maxW {
			if i < 4 && !g.bulky && c.H > 60 && c.H > c.W {
				for _, t2 := range tries[4:8] {
					if c2 := g.lay(t2); c2.W <= maxW && c2.H*3 < c.H*2 {
						return c2
					}
				}
			}
			return c
		}
		if best == nil || c.W < best.W && t.wrap >= 16 {
			best = c
		}
	}
	return best
}

func (g *graph) lay(t try) *Canvas {
	l := &layout{g: g, try: t, across: t.dir == "LR" || t.dir == "RL"}
	l.measure()
	l.rank()
	l.expand()
	l.order()
	if len(l.links) < 600 {
		l.straighten()
	}
	l.place()
	l.route()
	return l.paint()
}

type layout struct {
	g *graph
	try
	across bool

	ranks   [][]*slot
	slotOf  map[*node]*slot
	links   []*link
	pos     []int
	size    []int
	rankAt  []int
	rankLen []int
	gaps    []gap
	total   int
	breadth int
}

type constraint struct{ from, to, distance int }

func (l *layout) measure() {
	arrive := map[*node]int{}
	for _, e := range l.g.edges {
		if e.from != e.to {
			arrive[e.to]++
		}
	}
	for i, n := range l.g.nodes {
		if n.hue == 0 {
			n.hue = int8(i%Hues) + 1
		}
		w, h := 0, 0
		switch {
		case n.content != nil:
			n.lines = nil
			if turner, ok := n.content.(turnable); ok {
				turner.face(l.across)
			}
			w, h = n.content.size()
		case n.shape == start || n.shape == end:
			n.lines = nil
			w, h = 3, 1
		case n.shape == table:
			if n.prose != nil {
				n.rows = wrapRows(n.prose, max(l.wrap, 16))
			}
			w, h = tableSize(n)
		default:
			n.lines = wrapText(n.label, l.wrap)
			w, h = maxWidth(n.lines)+4, len(n.lines)+2
			switch n.shape {
			case diamond:
				w += 2
			case store:
				h++
			case double:
				w += 2
			case borderless:
				w, h = w-2, h-2
			}
		}
		if k := arrive[n]; k > 1 && !l.across && n.shape != start && n.shape != end {
			w = max(w, min(k, 6)*2+3)
		}
		if w%2 == 0 {
			w++
		}
		if l.across && h%2 == 0 && n.shape != table {
			h++
		}
		n.main, n.size = h, w
		if l.across {
			n.main, n.size = w, h
		}
		n.out, n.in = nil, nil
	}
	for _, e := range l.g.edges {
		e.back = false
		if e.lines = nil; e.label != "" {
			e.lines = wrapName(e.label, max(l.wrap*2/3, 10), 22)
		}
		switch {
		case e.fromText == "" && e.toText == "":
		case l.across && len(e.lines) < 2:
			e.lines = oneLine(e.fromText, e.label, e.toText)
		default:
			e.lines = stackEnds(e.fromText, e.lines, e.toText)
		}
	}
}

func oneLine(parts ...string) []string {
	return []string{strings.Join(strings.Fields(strings.Join(parts, " ")), " ")}
}

func stackEnds(top string, middle []string, bottom string) []string {
	var out []string
	if top != "" {
		out = append(out, top)
	}
	out = append(out, middle...)
	if bottom != "" {
		out = append(out, bottom)
	}
	return out
}

func (l *layout) labelLinesFacingEnds(e *edge) []string {
	drawnBackwards := e.back != (l.dir == "BT" || l.dir == "RL")
	if !drawnBackwards || e.fromText == "" && e.toText == "" {
		return e.lines
	}
	var middle []string
	if e.label != "" {
		middle = wrapName(e.label, max(l.wrap*2/3, 10), 22)
	}
	if l.across && len(middle) < 2 {
		return oneLine(e.toText, e.label, e.fromText)
	}
	return stackEnds(e.toText, middle, e.fromText)
}

func wrapRows(prose []row, w int) []row {
	keys := 0
	for _, r := range prose {
		keys = max(keys, width(r.lead))
	}
	if keys > 0 {
		w = max(w-keys-2, 14)
	}
	var out []row
	for _, r := range prose {
		for i, text := range wrapName(r.text, w, w) {
			lead := r.lead
			if i > 0 {
				lead = ""
			}
			out = append(out, row{lead: lead, text: text, rule: r.rule})
		}
	}
	return out
}

func tableSize(n *node) (w, h int) {
	a, b, c := tableColumns(n)
	w = a + b + c
	if a > 0 {
		w += 2
	}
	if c > 0 {
		w += 2
	}
	titles := strings.Count(n.label, "\n") + 1
	for title := range strings.SplitSeq(n.label, "\n") {
		w = max(w, width(title))
	}
	w += 4
	if len(n.rows) == 0 {
		return w, titles + 2
	}
	return w, len(n.rows) + titles + 3
}

func tableColumns(n *node) (a, b, c int) {
	for _, r := range n.rows {
		a, b, c = max(a, width(r.lead)), max(b, width(r.text)), max(c, width(r.tail))
	}
	return a, b, c
}
