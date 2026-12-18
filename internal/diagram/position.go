package diagram

import "slices"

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
