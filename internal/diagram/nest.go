package diagram

import (
	"cmp"
	"slices"
)

type boxedGroup struct {
	title string
	art   *Canvas
}

func (b *boxedGroup) size() (int, int) {
	return max(b.art.W+4, width(b.title)+6), b.art.H + 2
}

func (b *boxedGroup) paint(c *Canvas, _ *node, x0, y0, x1, y1 int) {
	frame := rect{x0, y0, x1, y1}
	c.openFrame(frame, 0)
	c.copyFrom(b.art, x0+(x1-x0+1-b.art.W)/2, y0+(y1-y0+1-b.art.H)/2, GroupTint)
	c.closeFrame(frame, b.title)
}

func (c *Canvas) openFrame(r rect, background uint32) {
	c.tint(r.x0, r.y0, r.x1, r.y1, GroupTint, background)
	c.box(r.x0, r.y0, r.x1, r.y1, "╭╮╰╯─│", Frame, 0)
}

func (c *Canvas) closeFrame(r rect, title string) {
	c.addJunctions(r.x0, r.y0, r.x1, r.y1, Frame, 0)
	if title != "" {
		c.frameTitle(r.x0, r.x1, r.y0, title)
	}
}

func crossed(p Cell) bool { return p.Role == Line || p.Role == Arrow || p.Ch == "┴" || p.Ch == "┬" }

func (c *Canvas) frameTitle(x0, x1, y int, title string) {
	text := " " + cut(title, x1-x0-3) + " "
	w, at := width(text), x0+2
	for x := x0 + 2; x+w <= x1; x++ {
		if !slices.ContainsFunc(c.Row(y)[x:x+w], crossed) {
			at = x
			break
		}
	}
	c.text(at, y, text, FrameTitle, 0)
}

func (c *Canvas) copyFrom(src *Canvas, x, y int, background int8) {
	for row := range src.H {
		for col, cell := range src.Row(row) {
			if cell.Tint == NoTint && cell.Bg == 0 {
				cell.Tint = background
			}
			*c.at(x+col, y+row) = cell
		}
	}
}

func nesting(c *cluster) int {
	n := 0
	for ; c != nil; c = c.parent {
		n++
	}
	return n
}

func (g *graph) dirOf(c *cluster) string {
	for ; c != nil; c = c.parent {
		if c.ownDir != "" {
			return c.ownDir
		}
	}
	return g.dir
}

func (g *graph) nodeNaming(c *cluster) *node {
	n := g.byID[c.id]
	if n == nil || n.shape != square || n.label != n.id || n.content != nil || within(n.cl, c) || !slices.Contains(g.nodes, n) {
		return nil
	}
	return n
}

func (g *graph) nodesWithin(c *cluster) ([]*node, map[*node]bool) {
	var list []*node
	in := map[*node]bool{}
	for _, n := range g.nodes {
		if within(n.cl, c) {
			list, in[n] = append(list, n), true
		}
	}
	return list, in
}

func (g *graph) groupsWithin(c *cluster) []*cluster {
	var out []*cluster
	for _, k := range g.clusters {
		if k != c && within(k, c) {
			out = append(out, k)
		}
	}
	return out
}

func (g *graph) boxGroups(maxW int) {
	deepestFirst := slices.Clone(g.clusters)
	slices.SortStableFunc(deepestFirst, func(a, b *cluster) int { return cmp.Compare(nesting(b), nesting(a)) })
	for _, c := range deepestFirst {
		g.boxGroup(c, maxW)
	}
}

func (g *graph) needsOwnLayout(c *cluster, ref *node) bool {
	return ref != nil || c.concurrent || c.ownDir != "" && c.ownDir != g.dirOf(c.parent)
}

func (g *graph) linkedAcross(in map[*node]bool, ref *node) bool {
	return slices.ContainsFunc(g.edges, func(e *edge) bool {
		if ref != nil && (e.from == ref || e.to == ref) {
			return in[e.from] || in[e.to]
		}
		return in[e.from] != in[e.to]
	})
}

func (g *graph) boxGroup(c *cluster, maxW int) {
	ref := g.nodeNaming(c)
	if !g.needsOwnLayout(c, ref) {
		return
	}
	nodes, in := g.nodesWithin(c)
	if len(nodes) == 0 || g.linkedAcross(in, ref) {
		return
	}
	inner := g.groupsWithin(c)
	sub := g.detach(c, nodes, in, inner)
	room := widestInsideBox(maxW)
	art := sub.draw(room)
	if c.concurrent && c.ownDir == "" && art != nil && art.H > 24 {
		art = shorterTurned(*sub, art, room)
	}
	if art != nil {
		box := g.replaceGroup(c, ref, nodes, inner)
		box.label, box.content = c.title, &boxedGroup{title: c.title, art: art}
	}
}

func widestInsideBox(maxW int) int {
	oddWidth := (maxW - 1) | 1
	return oddWidth - 4
}

func (g *graph) detach(c *cluster, nodes []*node, in map[*node]bool, inner []*cluster) *graph {
	sub := &graph{dir: g.dirOf(c), byID: g.byID, edgesNameGroups: true, nodes: slices.Clone(nodes), clusters: inner}
	for _, n := range nodes {
		if n.hue == 0 {
			n.hue = int8(slices.Index(g.nodes, n)%Hues) + 1
		}
		if n.cl == c {
			n.cl = nil
		}
	}
	for _, e := range g.edges {
		if in[e.from] && in[e.to] {
			sub.edges = append(sub.edges, e)
		}
	}
	for _, k := range inner {
		if k.parent == c {
			k.parent = nil
		}
	}
	return sub
}

func shorterTurned(turned graph, art *Canvas, maxW int) *Canvas {
	turned.dir = turn(turned.dir)
	if other := turned.draw(maxW); other != nil && other.W <= maxW && other.H < art.H {
		return other
	}
	return art
}

func turn(dir string) string {
	if dir == "LR" || dir == "RL" {
		return "TB"
	}
	return "LR"
}

func (g *graph) replaceGroup(c *cluster, ref *node, gone []*node, inner []*cluster) *node {
	out := map[*node]bool{}
	for _, n := range gone {
		out[n] = true
	}
	box := ref
	if box == nil {
		box = &node{id: "\x00group " + c.id}
		g.nodes = slices.Insert(g.nodes, slices.IndexFunc(g.nodes, func(n *node) bool { return out[n] }), box)
	}
	g.nodes = slices.DeleteFunc(g.nodes, func(n *node) bool { return out[n] })
	g.edges = slices.DeleteFunc(g.edges, func(e *edge) bool { return out[e.from] && out[e.to] })
	g.clusters = slices.DeleteFunc(g.clusters, func(k *cluster) bool { return k == c || slices.Contains(inner, k) })
	for _, k := range g.clusters {
		k.nodes = slices.DeleteFunc(k.nodes, func(n *node) bool { return out[n] || n == box })
		k.kids = slices.DeleteFunc(k.kids, func(kid *cluster) bool { return kid == c })
	}
	if box.cl = c.parent; box.cl != nil {
		box.cl.nodes = append(box.cl.nodes, box)
	}
	return box
}

func (g *graph) collapseGroup(id string) {
	i := slices.IndexFunc(g.clusters, func(c *cluster) bool { return c.id == id })
	if i < 0 {
		return
	}
	c := g.clusters[i]
	nodes, in := g.nodesWithin(c)
	if len(nodes) == 0 {
		return
	}
	ref := g.nodeNaming(c)
	g.edges = slices.DeleteFunc(g.edges, func(e *edge) bool { return in[e.from] && in[e.to] })
	box := g.replaceGroup(c, ref, nodes, g.groupsWithin(c))
	box.label, box.shape = c.title, double
	for _, e := range g.edges {
		if in[e.from] {
			e.from = box
		}
		if in[e.to] {
			e.to = box
		}
	}
}

func (g *graph) moveGroupEdgesInside() {
	moved := map[*node]*node{}
	for _, c := range g.clusters {
		n := g.byID[c.id]
		if n == nil || moved[n] != nil || n.shape != square || n.label != n.id || n.content != nil {
			continue
		}
		if inner := firstNode(c, func(k *node) bool { return k != n && moved[k] == nil }); inner != nil {
			moved[n] = inner
		}
	}
	if len(moved) == 0 {
		return
	}
	target := func(n *node) *node {
		for moved[n] != nil {
			n = moved[n]
		}
		return n
	}
	for _, e := range g.edges {
		e.from, e.to = target(e.from), target(e.to)
	}
	wasMoved := func(n *node) bool { return moved[n] != nil }
	g.nodes = slices.DeleteFunc(g.nodes, wasMoved)
	for _, c := range g.clusters {
		c.nodes = slices.DeleteFunc(c.nodes, wasMoved)
	}
}
