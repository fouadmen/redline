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
	store
	double
	circle
	start
	end
	table
	note
)

type row struct {
	lead, text, tail string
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
	main, size int
	rank       int
	out, in    []*edge
}

type edge struct {
	from, to   *node
	label      string
	kind       lineKind
	head, tail string
	length     int
	hidden     bool
	back       bool
	lines      []string
}

type cluster struct {
	id, title string
	parent    *cluster
	kids      []*cluster
	nodes     []*node

	min, max    int
	left, right int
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
			if i < 4 && c.H > 60 && c.H > c.W {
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

func (l *layout) rank() {
	g := l.g
	for _, e := range g.edges {
		if e.from != e.to {
			e.from.out = append(e.from.out, e)
			e.to.in = append(e.to.in, e)
		}
	}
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

func span(e *edge) int {
	n := max(e.length, 1)
	if len(e.lines) > 0 {
		n = max(n, 2)
	}
	return n
}

func nodeSlot(n *node) *slot {
	return &slot{n: n, main: n.main, size: n.size, rank: n.rank, cl: n.cl}
}

func groupSpacer(c *cluster, rank int) *slot {
	return &slot{rank: rank, cl: c, size: 1}
}

func edgeSlot(e *edge, c *cluster, rank int) *slot {
	return &slot{e: e, rank: rank, main: 1, size: 1, cl: c}
}

func (l *layout) labelSlot(e *edge, c *cluster, rank int) *slot {
	main, size := len(e.lines), maxWidth(e.lines)+2
	if l.across {
		main, size = size, main
	}
	oddSize := size | 1
	return &slot{e: e, cl: c, rank: rank, label: true, main: main, size: oddSize}
}

func (l *layout) expand() {
	g := l.g
	last := 0
	for _, n := range g.nodes {
		last = max(last, n.rank)
	}
	l.ranks = make([][]*slot, last+1)
	l.slotOf = map[*node]*slot{}
	add := func(s *slot) *slot {
		s.positionIndex = len(l.size)
		l.size = append(l.size, s.size)
		l.ranks[s.rank] = append(l.ranks[s.rank], s)
		return s
	}
	for _, c := range g.clusters {
		c.min, c.max, c.n = 1<<30, -1, 0
	}
	for _, n := range g.nodes {
		l.slotOf[n] = add(nodeSlot(n))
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
			mid = a.rank + 1
		}
		prev := a
		cl := common(a.cl, b.cl)
		for r := a.rank + 1; r < b.rank; r++ {
			var s *slot
			if len(e.lines) > 0 && r == mid {
				s = l.labelSlot(e, cl, r)
			} else {
				s = edgeSlot(e, cl, r)
			}
			join(prev, add(s), e)
			prev = s
		}
		join(prev, b, e)
	}
	for _, c := range g.clusters {
		if c.n == 0 {
			continue
		}
		for r := c.min; r <= c.max; r++ {
			if !slices.ContainsFunc(l.ranks[r], func(s *slot) bool { return within(s.cl, c) }) {
				add(groupSpacer(c, r))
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

func (l *layout) order() {
	index := func() {
		for _, r := range l.ranks {
			for i, s := range r {
				s.bary = float64(i)
			}
		}
	}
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
	if len(l.links) > 300 {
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

func crossingsInto(r []*slot) int {
	var ends []float64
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

type token struct {
	positionIndex int
	edge          bool
	s             *slot
}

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
			row = append(row, token{positionIndex: open[k].right, edge: true})
		}
		open = open[:keep]
		for _, c := range chain[keep:] {
			row = append(row, token{positionIndex: c.left, edge: true})
			open = append(open, c)
		}
		row = append(row, token{positionIndex: s.positionIndex, s: s})
	}
	for k := len(open) - 1; k >= 0; k-- {
		row = append(row, token{positionIndex: open[k].right, edge: true})
	}
	return row
}

func (l *layout) place() {
	before, after := l.spacingConstraints()
	topo := l.sorted(before, after)
	l.pos = make([]int, len(l.size))
	for _, v := range topo {
		for _, k := range before[v] {
			l.pos[v] = max(l.pos[v], l.pos[k.from]+k.distance)
		}
	}
	l.alignPositions(topo, before, after)
	l.normalizePositions()
}

func (l *layout) spacingConstraints() (before, after [][]constraint) {
	before = make([][]constraint, len(l.size))
	after = make([][]constraint, len(l.size))
	add := func(k constraint) {
		before[k.to] = append(before[k.to], k)
		after[k.from] = append(after[k.from], k)
	}
	side := 1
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
				size, offA = a.s.size, a.s.offset
			}
			if b.s != nil {
				offB = b.s.offset
			}
			add(constraint{a.positionIndex, b.positionIndex, offA + size + gap - offB})
		}
	}
	for _, c := range l.g.clusters {
		if c.n > 0 && !l.across && c.title != "" {
			add(constraint{c.left, c.right, width(c.title) + 5})
		}
	}

	return before, after
}

func (l *layout) clusterBoundary(c *cluster, v int, before, after [][]constraint) (int, bool) {
	left, right := c.left, c.right
	low, high, least := 1<<30, -1, 0
	for _, k := range after[left] {
		if k.to == right {
			least = max(least, k.distance)
			continue
		}
		low = min(low, l.pos[k.to]-k.distance)
	}
	for _, k := range before[right] {
		if k.from != left {
			high = max(high, l.pos[k.from]+k.distance)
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

func (l *layout) neighborTargets(targets []int, slots []*slot) []int {
	pull := func(s, o *slot, k *link) {
		if o.positionIndex == s.positionIndex {
			return
		}
		weight := 3
		if k.e.back || k.e.hidden {
			weight = 1
		} else if s.n != nil && o.n == nil && !o.label {
			weight = 2
		}
		for range weight {
			targets = append(targets, l.center(o)-s.offset-s.size/2)
		}
	}
	for _, s := range slots {
		for _, k := range s.in {
			pull(s, k.from, k)
		}
		for _, k := range s.out {
			pull(s, k.to, k)
		}
	}
	return targets
}

func onlyBackEdges(slots []*slot) bool {
	for _, s := range slots {
		if s.e == nil || !s.e.back {
			return false
		}
	}
	return len(slots) > 0
}

func (l *layout) alignPositions(topo []int, before, after [][]constraint) {
	n := len(l.size)
	slots := make([][]*slot, n)
	for _, r := range l.ranks {
		for _, s := range r {
			slots[s.positionIndex] = append(slots[s.positionIndex], s)
		}
	}
	boundaries := make(map[int]*cluster)
	for _, c := range l.g.clusters {
		if c.n > 0 {
			boundaries[c.left], boundaries[c.right] = c, c
		}
	}
	var targets []int
	preferredPosition := func(v int) (int, bool) {
		if c := boundaries[v]; c != nil {
			return l.clusterBoundary(c, v, before, after)
		}
		targets = l.neighborTargets(targets[:0], slots[v])
		if len(targets) == 0 {
			return 0, false
		}
		slices.Sort(targets)
		middle := len(targets) / 2
		if len(targets)%2 == 0 {
			return (targets[middle-1] + targets[middle]) / 2, true
		}
		return targets[middle], true
	}
	passes := 60
	if n > 1500 {
		passes = 12
	}
	for pass := range passes {
		for i := range topo {
			v := topo[i]
			if pass%2 == 0 {
				v = topo[len(topo)-1-i]
			}
			to, ok := preferredPosition(v)
			if !ok {
				continue
			}
			if onlyBackEdges(slots[v]) {
				const maxShift = 40
				for _, k := range before[v] {
					target, ok := preferredPosition(k.from)
					shift := target + k.distance - to
					if ok && !onlyBackEdges(slots[k.from]) && shift > 0 && shift < maxShift {
						to += shift
					}
				}
				for _, k := range after[v] {
					target, ok := preferredPosition(k.to)
					shift := to - (target - k.distance)
					if ok && !onlyBackEdges(slots[k.to]) && shift > 0 && shift < maxShift {
						to -= shift
					}
				}
			}
			l.pos[v] = l.clampPosition(to, before[v], after[v])
		}
	}
}

func (l *layout) clampPosition(to int, before, after []constraint) int {
	low, high := -1<<30, 1<<30
	if l.pinned {
		low = 0
	}
	for _, k := range before {
		low = max(low, l.pos[k.from]+k.distance)
	}
	for _, k := range after {
		high = min(high, l.pos[k.to]-k.distance)
	}
	return max(min(to, high), low)
}

func (l *layout) normalizePositions() {
	low := 1 << 30
	for _, r := range l.ranks {
		for _, s := range r {
			low = min(low, l.start(s))
		}
	}
	for _, c := range l.g.clusters {
		if c.n > 0 {
			low = min(low, l.pos[c.left])
		}
	}
	for v := range l.pos {
		l.pos[v] -= low
	}
	for _, r := range l.ranks {
		for _, s := range r {
			l.breadth = max(l.breadth, l.start(s)+s.size)
		}
	}
	for _, c := range l.g.clusters {
		if c.n > 0 {
			l.breadth = max(l.breadth, l.pos[c.right]+1)
		}
	}
}

func (l *layout) start(s *slot) int  { return l.pos[s.positionIndex] + s.offset }
func (l *layout) center(s *slot) int { return l.start(s) + s.size/2 }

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
				link(rows[k][i-1].positionIndex, t.positionIndex, 1)
			}
		}
	}
	move := func(s *slot, v int) {
		r, i := rows[s.rank], at[s]
		if i > 0 {
			link(r[i-1].positionIndex, s.positionIndex, -1)
			link(r[i-1].positionIndex, v, 1)
		}
		if i+1 < len(r) {
			link(s.positionIndex, r[i+1].positionIndex, -1)
			link(v, r[i+1].positionIndex, 1)
		}
		s.positionIndex, r[i].positionIndex = v, v
	}
	reaches := func(from, to int) bool {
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
			was := s.positionIndex
			if reaches(head.positionIndex, s.positionIndex) || reaches(s.positionIndex, head.positionIndex) {
				head = s
				continue
			}
			move(s, head.positionIndex)
			if reaches(head.positionIndex, head.positionIndex) {
				move(s, was)
				head = s
			}
		}
		for _, s := range chains[e] {
			s.offset = wide - s.size/2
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
		if len(queue) == 0 {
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
			if degree[k.to]--; degree[k.to] == 0 {
				queue = append(queue, k.to)
			}
		}
	}
	return out
}
