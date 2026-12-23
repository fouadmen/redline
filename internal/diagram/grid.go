package diagram

import (
	"slices"
)

const (
	turnCost    = 5
	sharedCost  = 16
	insideCost  = 4
	maxLattice  = 40000
	unreachable = int32(1) << 30
)

type rect struct{ x0, y0, x1, y1 int }

func (r rect) holds(x, y int) bool { return x >= r.x0 && x <= r.x1 && y >= r.y0 && y <= r.y1 }

func (r rect) within(o rect) bool {
	return r.x0 >= o.x0 && r.x1 <= o.x1 && r.y0 >= o.y0 && r.y1 <= o.y1
}

type point struct{ x, y int }

type sides uint8

const anySide = sides(north | east | south | west)

type router struct {
	groups     []rect
	blocked    []bool
	xs, ys     []int
	cost, prev []int32
	used       map[point]bool
	heap       []uint64
}

func lines(rects []rect, size int, ends func(rect) (int, int)) []int {
	out := []int{0, size - 1}
	for _, r := range rects {
		a, b := ends(r)
		out = append(out, a-1, (a+b)/2, b+1)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return slices.DeleteFunc(out, func(v int) bool { return v < 0 || v >= size })
}

func newRouter(w, h int, walls, groups []rect) *router {
	all := append(slices.Clone(walls), groups...)
	r := &router{groups: groups, used: map[point]bool{}}
	r.xs = lines(all, w, func(b rect) (int, int) { return b.x0, b.x1 })
	r.ys = lines(all, h, func(b rect) (int, int) { return b.y0, b.y1 })
	if len(r.xs)*len(r.ys) > maxLattice {
		panic(tooBigError{})
	}
	r.cost = make([]int32, len(r.xs)*len(r.ys)*4)
	r.prev = make([]int32, len(r.cost))
	r.blocked = make([]bool, len(r.xs)*len(r.ys))
	for _, wall := range walls {
		left, _ := slices.BinarySearch(r.xs, wall.x0)
		top, _ := slices.BinarySearch(r.ys, wall.y0)
		for j := top; j < len(r.ys) && r.ys[j] <= wall.y1; j++ {
			for i := left; i < len(r.xs) && r.xs[i] <= wall.x1; i++ {
				r.blocked[j*len(r.xs)+i] = true
			}
		}
	}
	return r
}

func (r *router) push(cost int32, state int) {
	r.heap = append(r.heap, uint64(cost)<<32|uint64(state))
	for i := len(r.heap) - 1; i > 0; {
		up := (i - 1) / 2
		if r.heap[up] <= r.heap[i] {
			break
		}
		r.heap[up], r.heap[i] = r.heap[i], r.heap[up]
		i = up
	}
}

func (r *router) pop() (int32, int) {
	top := r.heap[0]
	last := len(r.heap) - 1
	r.heap[0] = r.heap[last]
	r.heap = r.heap[:last]
	for i := 0; ; {
		least := i
		for _, k := range [2]int{2*i + 1, 2*i + 2} {
			if k < last && r.heap[k] < r.heap[least] {
				least = k
			}
		}
		if least == i {
			return int32(top >> 32), int(uint32(top))
		}
		r.heap[i], r.heap[least] = r.heap[least], r.heap[i]
		i = least
	}
}

var headings = [4]struct {
	dx, dy int
	side   sides
}{{0, -1, sides(north)}, {1, 0, sides(east)}, {0, 1, sides(south)}, {-1, 0, sides(west)}}

func doorstep(box rect, heading int) point {
	switch heading {
	case 0:
		return point{(box.x0 + box.x1) / 2, box.y0 - 1}
	case 1:
		return point{box.x1 + 1, (box.y0 + box.y1) / 2}
	case 2:
		return point{(box.x0 + box.x1) / 2, box.y1 + 1}
	}
	return point{box.x0 - 1, (box.y0 + box.y1) / 2}
}

func (r *router) penalty(i, j int, from, to rect) (cost int32, blocked bool) {
	p := point{r.xs[i], r.ys[j]}
	if r.blocked[j*len(r.xs)+i] || from.holds(p.x, p.y) || to.holds(p.x, p.y) {
		return 0, true
	}
	for _, g := range r.groups {
		if g.holds(p.x, p.y) && !from.within(g) && !to.within(g) {
			cost += insideCost
		}
	}
	if r.used[p] {
		cost += sharedCost
	}
	return cost, false
}

func (r *router) route(from, to rect, fromSides, toSides sides) []point {
	for i := range r.cost {
		r.cost[i], r.prev[i] = unreachable, -1
	}
	r.heap = r.heap[:0]
	columns := len(r.xs)
	state := func(i, j, heading int) int { return (j*columns+i)*4 + heading }
	var goals [4]int
	var penalties [4]int32
	for heading := range headings {
		goals[heading] = -1
		p := doorstep(to, heading)
		if i, j, ok := r.locate(p); ok && toSides&headings[heading].side != 0 {
			goals[heading] = state(i, j, (heading+2)%4)
			if r.used[p] {
				penalties[heading] = sharedCost
			}
		}
		p = doorstep(from, heading)
		if i, j, ok := r.locate(p); ok && fromSides&headings[heading].side != 0 {
			if extra, blocked := r.penalty(i, j, from, to); !blocked {
				r.cost[state(i, j, heading)] = extra
				r.push(extra, state(i, j, heading))
			}
		}
	}
	best, bestCost := -1, unreachable
	for len(r.heap) > 0 {
		cost, at := r.pop()
		if cost > r.cost[at] || cost >= bestCost {
			continue
		}
		cell, heading := at/4, at%4
		i, j := cell%columns, cell/columns
		for h, goal := range goals {
			if goal >= 0 && goal/4 == cell {
				total := cost + penalties[h]
				if heading != (h+2)%4 {
					total += turnCost
				}
				if total < bestCost {
					best, bestCost = at, total
				}
			}
		}
		for next, d := range headings {
			ni, nj := i+d.dx, j+d.dy
			if ni < 0 || nj < 0 || ni >= columns || nj >= len(r.ys) || next == (heading+2)%4 {
				continue
			}
			p := point{r.xs[ni], r.ys[nj]}
			extra, blocked := r.penalty(ni, nj, from, to)
			if blocked {
				continue
			}
			total := cost + extra + int32(abs(p.x-r.xs[i])+abs(p.y-r.ys[j]))
			if next != heading {
				total += turnCost
			}
			if to := state(ni, nj, next); total < r.cost[to] {
				r.cost[to], r.prev[to] = total, int32(at)
				r.push(total, to)
			}
		}
	}
	if best < 0 {
		return nil
	}
	var path []point
	for at := best; at >= 0; at = int(r.prev[at]) {
		cell := at / 4
		p := point{r.xs[cell%columns], r.ys[cell/columns]}
		r.used[p] = true
		path = append(path, p)
	}
	slices.Reverse(path)
	return corners(path)
}

func (r *router) locate(p point) (i, j int, ok bool) {
	i, inX := slices.BinarySearch(r.xs, p.x)
	j, inY := slices.BinarySearch(r.ys, p.y)
	return i, j, inX && inY
}

func corners(path []point) []point {
	out := path[:1]
	for i := 1; i < len(path); i++ {
		last := out[len(out)-1]
		if i+1 < len(path) && (last.x == path[i].x && path[i].x == path[i+1].x || last.y == path[i].y && path[i].y == path[i+1].y) {
			continue
		}
		out = append(out, path[i])
	}
	return out
}

func abs(v int) int { return max(v, -v) }

type gridLink struct {
	from, to           rect
	fromSides, toSides sides
	head, tail         string
	label              string
	kind               lineKind
	color              uint32
	hue                int8
}

type routed struct {
	gridLink
	path []point
}

func (c *Canvas) wireUp(r *router, links []gridLink) (done []routed, unrouted []gridLink) {
	for n, l := range links {
		path := r.route(l.from, l.to, l.fromSides, l.toSides)
		if path == nil {
			unrouted = append(unrouted, l)
			continue
		}
		way := wire{src: n + 1, kind: l.kind, hue: l.hue, lineColor: l.color}
		from := path[0]
		if l.tail == "" {
			from = onBorder(l.from, from)
		}
		for _, p := range path {
			c.line(from.x, from.y, p.x, p.y, way)
			from = p
		}
		if l.head == "" {
			to := onBorder(l.to, from)
			c.line(from.x, from.y, to.x, to.y, way)
		}
		done = append(done, routed{l, path})
	}
	c.settle()
	return done, unrouted
}

func onBorder(box rect, doorstep point) point {
	return point{min(max(doorstep.x, box.x0), box.x1), min(max(doorstep.y, box.y0), box.y1)}
}

func arrowTip(head string, p point, box rect) string {
	switch head {
	case "circle":
		return "●"
	case "cross":
		return "✕"
	case "arrow":
		switch {
		case p.y < box.y0:
			return "▼"
		case p.y > box.y1:
			return "▲"
		case p.x < box.x0:
			return "▶"
		}
		return "◀"
	}
	return ""
}

func (c *Canvas) arrowTips(l routed) {
	ends := [2]struct {
		head string
		at   point
		box  rect
	}{{l.tail, l.path[0], l.from}, {l.head, l.path[len(l.path)-1], l.to}}
	for _, end := range ends {
		if tip := arrowTip(end.head, end.at, end.box); tip != "" {
			c.put(end.at.x, end.at.y, tip, Arrow, l.hue)
			c.at(end.at.x, end.at.y).Bg = l.color
		}
	}
}

func (c *Canvas) free(x, y, w int, walls []rect) bool {
	if x < 0 || y < 0 || x+w > c.W || y >= c.H {
		return false
	}
	for i := x; i < x+w; i++ {
		role := c.at(i, y).Role
		if role == Arrow || role == Label || role == FrameTitle || slices.ContainsFunc(walls, func(r rect) bool { return r.holds(i, y) }) {
			return false
		}
	}
	return true
}

func (c *Canvas) labelPath(l routed, walls []rect) bool {
	if l.label == "" {
		return true
	}
	text := " " + l.label + " "
	w := width(text)
	best, room := point{}, -1
	for i := 1; i < len(l.path); i++ {
		a, b := l.path[i-1], l.path[i]
		if a.y == b.y {
			span := abs(b.x-a.x) - 1
			at := point{min(a.x, b.x) + 1 + (span-w)/2, a.y}
			if span > w && span > room && c.free(at.x, at.y, w, walls) {
				best, room = at, span
			}
		}
	}
	for i := 1; i < len(l.path) && room < 0; i++ {
		a, b := l.path[i-1], l.path[i]
		mid := point{(a.x + b.x) / 2, (a.y + b.y) / 2}
		for _, at := range [...]point{{mid.x - w/2, mid.y}, {mid.x + 1, mid.y}, {mid.x - w, mid.y}, {mid.x - w/2, mid.y - 1}} {
			if c.free(at.x, at.y, w, walls) {
				best, room = at, 0
				break
			}
		}
	}
	if room < 0 {
		return false
	}
	c.text(best.x, best.y, text, Label, l.hue)
	return true
}
