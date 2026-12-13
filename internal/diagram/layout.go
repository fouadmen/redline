package diagram

import (
	"cmp"
	"slices"
)

type shape uint8

const (
	square shape = iota
	round
	diamond
	store  // a database
	double // a subroutine
	circle
	start // where a state machine starts
	end
	table // an entity or a class, with rows
	note
)

// row is a line of a table node. rule draws a line across instead.
type row struct {
	lead, text, tail string // such as a type, a name, and a key
	rule             bool
}

type node struct {
	id      string
	label   string
	shape   shape
	rows    []row
	cl      *cluster
	classes []string
	fg, bg  uint32
	hue     int8

	lines      []string
	main, size int // extent along the ranks, and across them
	rank       int
	out, in    []*edge
}

type edge struct {
	from, to   *node
	label      string
	kind       lineKind
	head, tail string // arrowheads: "" none, "arrow", "circle", "cross", "triangle", "diamond", "hollow"
	length     int
	hidden     bool
	back       bool // reversed to break a cycle
	lines      []string
}

type cluster struct {
	id, title string
	parent    *cluster
	kids      []*cluster
	nodes     []*node

	min, max    int // ranks
	left, right int // variables
	n           int
}

type graph struct {
	dir      string
	nodes    []*node
	byID     map[string]*node
	edges    []*edge
	clusters []*cluster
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

// slot is a place in a rank: a node, a stretch of a long edge, the label of an
// edge, or a placeholder that keeps a group's column open.
type slot struct {
	n          *node
	e          *edge // for a stretch or a label
	label      bool
	main, size int
	rank       int
	cl         *cluster
	v, off     int // it sits at pos[v] + off
	bary       float64
	in, out    []*link
}

// link joins slots of neighboring ranks. e may run against it.
type link struct {
	from, to *slot
	e        *edge
	fromP    int // ports, in absolute coordinates
	toP      int
}

// style of one try at a layout.
type try struct {
	dir  string
	wrap int // longest line in a node
	gap  int
	most int // widest rank, or 0

	pinned bool // pack to one side, to save room
}

// draw lays the graph out so it fits in maxW columns, if it can. Parts that
// aren't connected go side by side.
func (g *graph) draw(maxW int) *Canvas {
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

// parts splits the graph into pieces with no edge between them.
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
			byRoot[r] = &graph{dir: g.dir}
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

// pack puts canvases into columns, each in the shortest one that has room.
func pack(cs []*Canvas, maxW int) *Canvas {
	const gapX, gapY = 4, 1
	order := make([]int, len(cs))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(cs[b].W, cs[a].W) })
	width := max(maxW, cs[order[0]].W)
	floor := make([]int, width+gapX) // the first free row of each column
	type spot struct{ x, y int }
	spots := make([]spot, len(cs))
	w, h := 0, 0
	for _, i := range order {
		c := cs[i]
		best := spot{0, 1 << 30}
		for x := 0; x+c.W <= width; x++ {
			if x > 0 && floor[x-1] == floor[x] && x+c.W < width { // only next to a step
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
	for _, most := range []int{maxW, maxW * 3 / 4, maxW / 2} { // break up wide rows
		tries = append(tries, try{dir: "TB", wrap: 22, gap: 2, most: most})
	}
	var best *Canvas
	for i, t := range tries {
		if len(g.nodes) > 60 && i > 0 && t.most != maxW {
			continue // narrower text won't save this one
		}
		c := g.lay(t)
		if c.W > maxW && len(g.nodes) <= 60 {
			t.pinned = true
			if c2 := g.lay(t); c2.W < c.W {
				c = c2
			}
		}
		if c.W <= maxW {
			// A long thin strip is hard to take in. See if the other way is shorter.
			if i < 4 && c.H > 60 && c.H > c.W {
				for _, t2 := range tries[4:8] {
					if c2 := g.lay(t2); c2.W <= maxW && c2.H*3 < c.H*2 {
						return c2
					}
				}
			}
			return c
		}
		// When nothing fits, the reader moves around in it, so keep it readable.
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
	across bool // ranks run left to right

	ranks   [][]*slot
	slotOf  map[*node]*slot
	links   []*link
	pos     []int // of each variable, across the ranks
	size    []int
	cons    []constraint
	rankAt  []int // where each rank starts, along the ranks
	rankLen []int
	gaps    []gap
	total   int // along the ranks
	breadth int
}

type constraint struct{ a, b, d int } // pos[b] >= pos[a] + d

func (l *layout) measure() {
	arrive := map[*node]int{} // lines that need a place of their own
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
		switch n.shape {
		case start, end:
			n.lines = nil
			w, h = 3, 1
		case table:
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
			}
		}
		if k := arrive[n]; k > 1 && !l.across && n.shape != start && n.shape != end {
			w = max(w, min(k, 6)*2+3)
		}
		if w%2 == 0 { // an odd width has a middle to connect to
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
	}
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
	w = max(w, width(n.label)) + 4
	if len(n.rows) == 0 {
		return w, 3
	}
	return w, len(n.rows) + 4
}

func tableColumns(n *node) (a, b, c int) {
	for _, r := range n.rows {
		a, b, c = max(a, width(r.lead)), max(b, width(r.text)), max(c, width(r.tail))
	}
	return a, b, c
}

// rank gives every node a rank, so that edges point forward.
func (l *layout) rank() {
	g := l.g
	for _, e := range g.edges {
		if e.from != e.to {
			e.from.out = append(e.from.out, e)
			e.to.in = append(e.to.in, e)
		}
	}
	// Turn around the edges that close a cycle.
	state := map[*node]int{}
	var visit func(*node)
	visit = func(n *node) {
		state[n] = 1
		for _, e := range n.out {
			switch state[e.to] {
			case 0:
				visit(e.to)
			case 1:
				e.back = true
			}
		}
		state[n] = 2
	}
	for _, n := range g.nodes {
		if state[n] == 0 && len(n.in) == 0 {
			visit(n)
		}
	}
	for _, n := range g.nodes {
		if state[n] == 0 {
			visit(n)
		}
	}
	// Longest path from the start.
	ends := func(e *edge) (*node, *node) {
		if e.back {
			return e.to, e.from
		}
		return e.from, e.to
	}
	degree := map[*node]int{}
	for _, e := range g.edges {
		if e.from != e.to {
			_, b := ends(e)
			degree[b]++
		}
	}
	var queue []*node
	for _, n := range g.nodes {
		n.rank = 0
		if degree[n] == 0 {
			queue = append(queue, n)
		}
	}
	topo := []*node{}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		topo = append(topo, n)
		for _, e := range append(slices.Clone(n.out), n.in...) {
			if a, b := ends(e); a == n {
				b.rank = max(b.rank, n.rank+span(e))
				if degree[b]--; degree[b] == 0 {
					queue = append(queue, b)
				}
			}
		}
	}
	// Pull nodes forward that could sit closer to what they lead to.
	for _, n := range slices.Backward(topo) {
		low, has, pulled := 1<<30, false, 0
		for _, e := range append(slices.Clone(n.out), n.in...) {
			if a, b := ends(e); a == n {
				low, has = min(low, b.rank-span(e)), true
			} else {
				pulled++
			}
		}
		if has && pulled == 0 {
			n.rank = max(n.rank, low)
		}
	}
	if l.most == 0 {
		return
	}
	// Move what doesn't fit in a rank to the next one, leaves first.
	after := func(n *node) int {
		k := 0
		for _, e := range append(slices.Clone(n.out), n.in...) {
			if a, _ := ends(e); a == n {
				k++
			}
		}
		return k
	}
	for r := 0; r < 200; r++ {
		var row []*node
		more := false
		for _, n := range topo {
			if n.rank == r {
				row = append(row, n)
			}
			more = more || n.rank > r
		}
		if len(row) == 0 && !more {
			break
		}
		slices.SortStableFunc(row, func(a, b *node) int { return after(b) - after(a) })
		used := 0
		for i, n := range row {
			if used += n.size + l.gap; used > l.most && i > 0 {
				n.rank++
			}
		}
		for _, n := range topo {
			for _, e := range append(slices.Clone(n.out), n.in...) {
				if a, b := ends(e); a == n {
					b.rank = max(b.rank, n.rank+span(e))
				}
			}
		}
	}
}

// span is how many ranks an edge covers at least. A label gets its own rank.
func span(e *edge) int {
	n := max(e.length, 1)
	if len(e.lines) > 0 {
		n = max(n, 2)
	}
	return n
}

// expand fills the ranks with slots, and gives long edges one in each rank.
func (l *layout) expand() {
	g := l.g
	last := 0
	for _, n := range g.nodes {
		last = max(last, n.rank)
	}
	l.ranks = make([][]*slot, last+1)
	l.slotOf = map[*node]*slot{}
	add := func(s *slot) *slot {
		s.v = len(l.size)
		l.size = append(l.size, s.size)
		l.ranks[s.rank] = append(l.ranks[s.rank], s)
		return s
	}
	for _, c := range g.clusters {
		c.min, c.max, c.n = 1<<30, -1, 0
	}
	for _, n := range g.nodes {
		l.slotOf[n] = add(&slot{n: n, main: n.main, size: n.size, rank: n.rank, cl: n.cl})
		for c := n.cl; c != nil; c = c.parent {
			c.min, c.max, c.n = min(c.min, n.rank), max(c.max, n.rank), c.n+1
		}
	}
	join := func(a, b *slot, e *edge) {
		k := &link{from: a, to: b, e: e}
		a.out, b.in = append(a.out, k), append(b.in, k)
		l.links = append(l.links, k)
	}
	for _, e := range g.edges {
		if e.from == e.to {
			continue
		}
		a, b := l.slotOf[e.from], l.slotOf[e.to]
		if e.back {
			a, b = b, a
		}
		mid := a.rank + (b.rank-a.rank)/2
		if b.rank-a.rank > 2 && a.n.shape == diamond {
			mid = a.rank + 1 // the answer belongs next to the question
		}
		prev := a
		cl := common(a.cl, b.cl)
		for r := a.rank + 1; r < b.rank; r++ {
			s := &slot{e: e, rank: r, main: 1, size: 1, cl: cl}
			if len(e.lines) > 0 && r == mid {
				s.label = true
				s.main, s.size = len(e.lines), maxWidth(e.lines)+2
				if s.size%2 == 0 {
					s.size++
				}
				if l.across {
					s.main, s.size = maxWidth(e.lines)+2, len(e.lines)|1
				}
			}
			join(prev, add(s), e)
			prev = s
		}
		join(prev, b, e)
	}
	// Keep a group's column open in ranks where it has nothing.
	for _, c := range g.clusters {
		if c.n == 0 {
			continue
		}
		for r := c.min; r <= c.max; r++ {
			if !slices.ContainsFunc(l.ranks[r], func(s *slot) bool { return within(s.cl, c) }) {
				add(&slot{rank: r, cl: c, size: 1})
			}
		}
	}
	for _, c := range g.clusters {
		if c.n > 0 {
			c.left, c.right = len(l.size), len(l.size)+1
			l.size = append(l.size, 1, 1)
		}
	}
}

func within(c, of *cluster) bool {
	for ; c != nil; c = c.parent {
		if c == of {
			return true
		}
	}
	return false
}

func common(a, b *cluster) *cluster {
	for ; a != nil; a = a.parent {
		if within(b, a) {
			return a
		}
	}
	return nil
}

// order arranges each rank so that few edges cross, and groups stay together.
func (l *layout) order() {
	index := func() {
		for _, r := range l.ranks {
			for i, s := range r {
				s.bary = float64(i)
			}
		}
	}
	// Start from a walk along the edges, which keeps trees tidy.
	seen := map[*slot]int{}
	var walk func(*slot)
	walk = func(s *slot) {
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = len(seen)
		for _, k := range s.out {
			walk(k.to)
		}
	}
	for _, r := range l.ranks {
		for _, s := range r {
			walk(s)
		}
	}
	for _, r := range l.ranks {
		slices.SortStableFunc(r, func(a, b *slot) int { return seen[a] - seen[b] })
	}
	index()
	l.group()
	best, bestN := l.snapshot(), l.crossings()
	passes := 16
	if len(l.links) > 300 { // good enough, soon enough
		passes = 4
	}
	for pass := 0; pass < passes && bestN > 0; pass++ {
		for i := range l.ranks {
			r := l.ranks[i]
			if pass%2 == 1 {
				r = l.ranks[len(l.ranks)-1-i]
			}
			next := make([]float64, len(r))
			for j, s := range r {
				ks := s.in
				if pass%2 == 1 {
					ks = s.out
				}
				next[j] = s.bary
				if len(ks) > 0 {
					sum := 0.0
					for _, k := range ks {
						if pass%2 == 1 {
							sum += k.to.bary
						} else {
							sum += k.from.bary
						}
					}
					next[j] = sum / float64(len(ks))
				}
			}
			for j, s := range r {
				s.bary = next[j]
			}
			slices.SortStableFunc(r, func(a, b *slot) int { return cmp.Compare(a.bary, b.bary) })
			for j, s := range r {
				s.bary = float64(j)
			}
		}
		l.group()
		if n := l.crossings(); n < bestN {
			best, bestN = l.snapshot(), n
		}
	}
	l.ranks = best
	index()
	if len(l.links) <= 300 {
		l.swap()
	}
}

func (l *layout) snapshot() [][]*slot {
	out := make([][]*slot, len(l.ranks))
	for i, r := range l.ranks {
		out[i] = slices.Clone(r)
	}
	return out
}

// group makes groups contiguous, in the same order in every rank.
func (l *layout) group() {
	mean := map[*cluster]float64{}
	count := map[*cluster]float64{}
	for _, r := range l.ranks {
		for i, s := range r {
			at := (float64(i) + 0.5) / float64(len(r))
			for c := s.cl; c != nil; c = c.parent {
				mean[c] += at
				count[c]++
			}
		}
	}
	for c := range mean {
		mean[c] /= count[c]
	}
	for _, r := range l.ranks {
		at := map[*slot]float64{}
		for i, s := range r {
			at[s] = (float64(i) + 0.5) / float64(len(r))
		}
		slices.SortStableFunc(r, func(a, b *slot) int {
			// Compare the outermost groups the two don't share.
			top := common(a.cl, b.cl)
			ka, kb := at[a], at[b]
			ca, cb := below(a.cl, top), below(b.cl, top)
			if ca != nil {
				ka = mean[ca]
			}
			if cb != nil {
				kb = mean[cb]
			}
			if d := cmp.Compare(ka, kb); d != 0 || ca == cb {
				return d
			}
			return cmp.Compare(clusterIndex(l.g, ca), clusterIndex(l.g, cb))
		})
		for i, s := range r {
			s.bary = float64(i)
		}
	}
}

func below(c, top *cluster) *cluster {
	for c != nil && c.parent != top {
		c = c.parent
	}
	return c
}

func clusterIndex(g *graph, c *cluster) int { return slices.Index(g.clusters, c) }

func (l *layout) crossings() int {
	n := 0
	for i := 1; i < len(l.ranks); i++ {
		n += crossingsInto(l.ranks[i])
	}
	return n
}

// crossingsInto counts crossings between a rank and the one before it.
func crossingsInto(r []*slot) int {
	var ends []float64 // of links, by where they arrive
	n := 0
	for _, s := range r {
		from := len(ends)
		for _, k := range s.in {
			for _, e := range ends[:from] {
				if e > k.from.bary {
					n++
				}
			}
			ends = append(ends, k.from.bary)
		}
	}
	return n
}

// swap exchanges neighbors while that removes crossings.
func (l *layout) swap() {
	around := func(i int) int {
		n := crossingsInto(l.ranks[i])
		if i+1 < len(l.ranks) {
			n += crossingsInto(l.ranks[i+1])
		}
		return n
	}
	for range 4 {
		better := false
		for i, r := range l.ranks {
			for j := 0; j+1 < len(r); j++ {
				if r[j].cl != r[j+1].cl {
					continue
				}
				before := around(i)
				flip := func() {
					r[j], r[j+1] = r[j+1], r[j]
					r[j].bary, r[j+1].bary = float64(j), float64(j+1)
				}
				if flip(); around(i) < before {
					better = true
				} else {
					flip()
				}
			}
		}
		if !better {
			return
		}
	}
}

// token is a slot, or the outline of a group, in the order of a rank.
type token struct {
	v    int
	edge bool // an outline
	s    *slot
}

// tokens writes a rank as a row of slots and group outlines.
func tokens(r []*slot) []token {
	var row []token
	var open []*cluster
	for _, s := range r {
		var chain []*cluster
		for c := s.cl; c != nil; c = c.parent {
			chain = append([]*cluster{c}, chain...)
		}
		keep := 0
		for keep < len(open) && keep < len(chain) && open[keep] == chain[keep] {
			keep++
		}
		for k := len(open) - 1; k >= keep; k-- {
			row = append(row, token{v: open[k].right, edge: true})
		}
		open = open[:keep]
		for _, c := range chain[keep:] {
			row = append(row, token{v: c.left, edge: true})
			open = append(open, c)
		}
		row = append(row, token{v: s.v, s: s})
	}
	for k := len(open) - 1; k >= 0; k-- {
		row = append(row, token{v: open[k].right, edge: true})
	}
	return row
}

// place finds each slot's position across the ranks.
func (l *layout) place() {
	side := 1 // between a group's outline and what it holds
	if !l.across {
		side = 2
	}
	for _, r := range l.ranks {
		row := tokens(r)
		for i := 1; i < len(row); i++ {
			a, b := row[i-1], row[i]
			gap := l.gap
			switch {
			case a.edge || b.edge:
				gap = side
			case l.across:
				gap = 1
			}
			if a.s != nil && b.s != nil && a.s.n == nil && b.s.n == nil && !a.s.label && !b.s.label {
				gap = 1
			}
			size, offA, offB := 1, 0, 0
			if a.s != nil {
				size, offA = a.s.size, a.s.off
			}
			if b.s != nil {
				offB = b.s.off
			}
			l.cons = append(l.cons, constraint{a.v, b.v, offA + size + gap - offB})
		}
	}
	for _, c := range l.g.clusters {
		if c.n > 0 && !l.across && c.title != "" { // the title must fit the outline
			l.cons = append(l.cons, constraint{c.left, c.right, width(c.title) + 5})
		}
	}

	// Start with everything as far left as it goes, then let each variable
	// drift to where its neighbors want it.
	n := len(l.size)
	l.pos = make([]int, n)
	before, after := make([][]constraint, n), make([][]constraint, n)
	for _, k := range l.cons {
		before[k.b] = append(before[k.b], k)
		after[k.a] = append(after[k.a], k)
	}
	topo := l.sorted(before, after)
	for _, v := range topo {
		for _, k := range before[v] {
			l.pos[v] = max(l.pos[v], l.pos[k.a]+k.d)
		}
	}
	slots := make([][]*slot, n)
	for _, r := range l.ranks {
		for _, s := range r {
			slots[s.v] = append(slots[s.v], s)
		}
	}
	lefts, rights := map[int]bool{}, map[int]bool{}
	for _, c := range l.g.clusters {
		if c.n > 0 {
			lefts[c.left], rights[c.right] = true, true
		}
	}
	var at []int
	want := func(v int) (int, bool) {
		switch {
		case lefts[v] || rights[v]: // hug the content, and center it under a long title
			left, right := v, v+1
			if rights[v] {
				left, right = v-1, v
			}
			low, high, least := 1<<30, -1, 0
			for _, k := range after[left] {
				if k.b == right {
					least = max(least, k.d)
					continue
				}
				low = min(low, l.pos[k.b]-k.d)
			}
			for _, k := range before[right] {
				if k.a != left {
					high = max(high, l.pos[k.a]+k.d)
				}
			}
			if low == 1<<30 || high < 0 {
				return 0, false
			}
			spare := max(least-(high-low), 0)
			if v == left {
				return low - spare/2, true
			}
			return high + (spare - spare/2), true
		}
		// The middle of everything it connects to. What the reader follows
		// first, the direct way forward, counts for more.
		at = at[:0]
		pull := func(s, o *slot, k *link) {
			if o.v == v {
				return
			}
			n := 3
			if k.e.back || k.e.hidden {
				n = 1
			} else if s.n != nil && o.n == nil && !o.label {
				n = 2
			}
			for range n {
				at = append(at, l.center(o)-s.off-s.size/2)
			}
		}
		for _, s := range slots[v] {
			for _, k := range s.in {
				pull(s, k.from, k)
			}
			for _, k := range s.out {
				pull(s, k.to, k)
			}
		}
		if len(at) == 0 {
			return l.pos[v], false
		}
		slices.Sort(at)
		mid := at[len(at)/2]
		if len(at)%2 == 0 {
			mid = (at[len(at)/2-1] + at[len(at)/2]) / 2
		}
		return mid, true
	}
	// Lines that run backwards make room for the ones the reader follows first.
	minor := func(v int) bool {
		for _, s := range slots[v] {
			if s.e == nil || !s.e.back {
				return false
			}
		}
		return len(slots[v]) > 0
	}
	settle := 60
	if n > 1500 {
		settle = 12
	}
	for pass := range settle {
		for i := range topo {
			v := topo[i]
			if pass%2 == 0 {
				v = topo[len(topo)-1-i]
			}
			to, ok := want(v)
			if !ok {
				continue
			}
			if minor(v) {
				for _, k := range before[v] {
					if t, ok := want(k.a); ok && !minor(k.a) && t+k.d > to && t+k.d-to < 40 {
						to = t + k.d
					}
				}
				for _, k := range after[v] {
					if t, ok := want(k.b); ok && !minor(k.b) && t-k.d < to && to-t+k.d < 40 {
						to = t - k.d
					}
				}
			}
			low, high := -1<<30, 1<<30
			if l.pinned {
				low = 0
			}
			for _, k := range before[v] {
				low = max(low, l.pos[k.a]+k.d)
			}
			for _, k := range after[v] {
				high = min(high, l.pos[k.b]-k.d)
			}
			l.pos[v] = max(min(to, high), low)
		}
	}
	low := 1 << 30
	for _, r := range l.ranks {
		for _, s := range r {
			low = min(low, l.start(s))
		}
	}
	for v := range lefts {
		low = min(low, l.pos[v])
	}
	for v := range l.pos {
		l.pos[v] -= low
	}
	for _, r := range l.ranks {
		for _, s := range r {
			l.breadth = max(l.breadth, l.start(s)+s.size)
		}
	}
	for v := range rights {
		l.breadth = max(l.breadth, l.pos[v]+1)
	}
}

func (l *layout) start(s *slot) int  { return l.pos[s.v] + s.off }
func (l *layout) center(s *slot) int { return l.start(s) + s.size/2 }

// straighten makes the stretches of a long edge share one variable, so that it
// runs in one line. Where that contradicts the order of a rank, it stays as is.
func (l *layout) straighten() {
	chains := map[*edge][]*slot{}
	var order []*edge
	for _, r := range l.ranks {
		for _, s := range r {
			if s.e != nil {
				if chains[s.e] == nil {
					order = append(order, s.e)
				}
				chains[s.e] = append(chains[s.e], s)
			}
		}
	}
	// The order of each rank says which variable must be left of which.
	next := map[int]map[int]int{}
	link := func(a, b, n int) {
		if next[a] == nil {
			next[a] = map[int]int{}
		}
		if next[a][b] += n; next[a][b] == 0 {
			delete(next[a], b)
		}
	}
	rows := make([][]token, len(l.ranks))
	at := map[*slot]int{}
	for k, r := range l.ranks {
		rows[k] = tokens(r)
		for i, t := range rows[k] {
			if t.s != nil {
				at[t.s] = i
			}
			if i > 0 {
				link(rows[k][i-1].v, t.v, 1)
			}
		}
	}
	move := func(s *slot, v int) {
		r, i := rows[s.rank], at[s]
		if i > 0 {
			link(r[i-1].v, s.v, -1)
			link(r[i-1].v, v, 1)
		}
		if i+1 < len(r) {
			link(s.v, r[i+1].v, -1)
			link(v, r[i+1].v, 1)
		}
		s.v, r[i].v = v, v
	}
	reaches := func(from, to int) bool { // along the order, without the first step
		seen := map[int]bool{}
		stack := []int{from}
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for o := range next[v] {
				if o == to {
					return true
				}
				if !seen[o] {
					seen[o] = true
					stack = append(stack, o)
				}
			}
		}
		return false
	}
	for _, e := range order {
		head := chains[e][0]
		wide := 0
		for _, s := range chains[e] {
			wide = max(wide, s.size/2)
		}
		for _, s := range chains[e][1:] {
			was := s.v
			if reaches(head.v, s.v) || reaches(s.v, head.v) {
				head = s
				continue
			}
			move(s, head.v)
			if reaches(head.v, head.v) {
				move(s, was)
				head = s
			}
		}
		for _, s := range chains[e] {
			s.off = wide - s.size/2
		}
	}
}

func (l *layout) sorted(before, after [][]constraint) []int {
	n := len(l.size)
	degree := make([]int, n)
	var queue, out []int
	for v := range n {
		if degree[v] = len(before[v]); degree[v] == 0 {
			queue = append(queue, v)
		}
	}
	done := make([]bool, n)
	for len(out) < n {
		if len(queue) == 0 { // groups that can't be told apart: break the knot
			for v := range n {
				if !done[v] {
					queue = append(queue, v)
					break
				}
			}
		}
		v := queue[0]
		queue = queue[1:]
		if done[v] {
			continue
		}
		done[v] = true
		out = append(out, v)
		for _, k := range after[v] {
			if degree[k.b]--; degree[k.b] == 0 {
				queue = append(queue, k.b)
			}
		}
	}
	return out
}
