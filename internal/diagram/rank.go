package diagram

import "slices"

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
