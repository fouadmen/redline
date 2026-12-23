package diagram

import (
	"cmp"
	"slices"
	"strings"
)

type gap struct {
	at                         int
	lead, ends, tracks, starts int
	trail                      int
	buses                      []*bus
}

type bus struct {
	from  int
	links []*link
	track int
}

func (b *bus) bends() bool {
	return slices.ContainsFunc(b.links, func(k *link) bool { return k.toP != b.from })
}

func (b *bus) reach() (lo, hi int) {
	lo, hi = b.from, b.from
	for _, k := range b.links {
		lo, hi = min(lo, k.toP), max(hi, k.toP)
	}
	return lo, hi
}

func (l *layout) pitch() int {
	if l.across {
		return 2
	}
	return 1
}

func depthEnd(c *cluster) int {
	d := 0
	for _, k := range c.kids {
		if k.n > 0 && k.max == c.max {
			d = max(d, depthEnd(k))
		}
	}
	return d + 1
}

func depthStart(c *cluster) int {
	d := 0
	for _, k := range c.kids {
		if k.n > 0 && k.min == c.min {
			d = max(d, depthStart(k))
		}
	}
	return d + 1
}

func (l *layout) route() {
	l.ports()
	n := len(l.ranks)
	l.rankLen, l.rankAt = make([]int, n), make([]int, n)
	for i, r := range l.ranks {
		l.rankLen[i] = 1
		for _, s := range r {
			l.rankLen[i] = max(l.rankLen[i], s.main)
		}
	}
	l.gaps = make([]gap, n+1)
	for i := range l.gaps {
		g := &l.gaps[i]
		for _, c := range l.g.clusters {
			if c.n == 0 {
				continue
			}
			if c.max == i-1 {
				g.ends = max(g.ends, depthEnd(c)*l.pitch())
			}
			if c.min == i {
				g.starts = max(g.starts, depthStart(c)*l.pitch())
			}
		}
		step := l.pitch()
		if i > 0 {
			l.tracks(g, l.ranks[i-1])
			switch {
			case slices.ContainsFunc(l.ranks[i-1], func(s *slot) bool { return s.n != nil }):
				g.lead = step
			case g.ends > 0 || l.across:
				g.lead = 1
			}
		}
		if i < n {
			switch {
			case slices.ContainsFunc(l.ranks[i], func(s *slot) bool { return s.n != nil }):
				g.trail = step
			case g.starts > 0 || l.across:
				g.trail = 1
			}
		}
		if i == 0 && g.starts == 0 {
			g.trail = 0
		}
		if i == n && g.ends == 0 {
			g.lead = 0
		}
	}
	if l.across {
		for _, c := range l.g.clusters {
			if c.n == 0 || c.title == "" {
				continue
			}
			have := 2
			for r := c.min; r <= c.max; r++ {
				have += l.rankLen[r]
				if r > c.min {
					have += l.gaps[r].len(l)
				}
			}
			if need := width(c.title) + 3; need > have {
				l.rankLen[c.min] += need - have
			}
		}
	}
	at := 0
	for i := range l.gaps {
		l.gaps[i].at = at
		at += l.gaps[i].len(l)
		if i < n {
			l.rankAt[i] = at
			at += l.rankLen[i]
		}
	}
	l.total = at
}

func (g *gap) len(l *layout) int {
	return g.lead + g.ends + g.tracks*l.pitch() + g.starts + g.trail
}

func (k *link) headAt(atEnd bool) string {
	if atEnd != k.e.back {
		return k.e.head
	}
	return k.e.tail
}

func (l *layout) ports() {
	mid := l.center
	inner := func(s *slot) (int, int) {
		lo, hi := l.start(s)+1, l.start(s)+s.size-2
		if s.size > 8 && !l.across {
			lo, hi = lo+1, hi-1
		}
		if lo > hi || s.n == nil || s.n.shape == start || s.n.shape == end {
			return mid(s), mid(s)
		}
		return lo, hi
	}
	for _, k := range l.links {
		k.fromP, k.toP = mid(k.from), mid(k.to)
	}
	straight := map[*link]bool{}
	for _, k := range l.links {
		if len(k.from.out) != 1 || len(k.to.in) != 1 {
			continue
		}
		a0, a1 := inner(k.from)
		b0, b1 := inner(k.to)
		lo, hi := max(a0, b0), min(a1, b1)
		if lo > hi {
			continue
		}
		p := mid(k.to)
		if k.from.size < k.to.size {
			p = mid(k.from)
		}
		k.fromP = min(max(p, lo), hi)
		k.toP = k.fromP
		straight[k] = true
	}
	spread := func(s *slot, ks []*link, atEnd bool) {
		if s.n == nil || len(ks) == 0 {
			return
		}
		lo, hi := inner(s)
		type seat struct {
			ks   []*link
			want int
		}
		var seats []seat
		var trunk []*link
		for _, k := range ks {
			if straight[k] {
				return
			}
			if !atEnd && k.headAt(false) == "" {
				trunk = append(trunk, k)
				continue
			}
			other := k.fromP
			if !atEnd {
				other = k.toP
			}
			quarter := s.size / 4
			want := min(max(other, mid(s)-quarter), mid(s)+quarter)
			if other >= lo && other <= hi {
				want = other
			}
			seats = append(seats, seat{[]*link{k}, want})
		}
		if len(trunk) > 0 {
			want := mid(s)
			for _, k := range trunk {
				if d := k.toP - want; d >= -2 && d <= 2 && k.toP >= lo && k.toP <= hi {
					want = k.toP
					break
				}
			}
			seats = append(seats, seat{trunk, want})
		}
		slices.SortStableFunc(seats, func(a, b seat) int { return cmp.Compare(a.want, b.want) })
		step := 2
		if (len(seats)-1)*step > hi-lo {
			step = 1
		}
		if len(seats)-1 > hi-lo {
			for i := range seats {
				seats[i].want = mid(s)
			}
		} else {
			for i := range seats {
				at := max(seats[i].want, lo+i*step)
				if i > 0 {
					at = max(at, seats[i-1].want+step)
				}
				seats[i].want = at
			}
			for i := len(seats) - 1; i >= 0; i-- {
				at := min(seats[i].want, hi-(len(seats)-1-i)*step)
				if i+1 < len(seats) {
					at = min(at, seats[i+1].want-step)
				}
				seats[i].want = at
			}
		}
		for _, seat := range seats {
			for _, k := range seat.ks {
				if atEnd {
					k.toP = seat.want
				} else {
					k.fromP = seat.want
				}
			}
		}
	}
	for _, r := range l.ranks {
		for _, s := range r {
			spread(s, s.out, false)
		}
	}
	for _, r := range l.ranks {
		for _, s := range r {
			spread(s, s.in, true)
		}
	}
	l.aimAtPorts()
}

func (l *layout) aimAtPorts() {
	for _, k := range l.links {
		fromPort, toPort := k.e.fromPort, k.e.toPort
		if k.e.back {
			fromPort, toPort = toPort, fromPort
		}
		if at, ok := l.portSpot(k.from, fromPort); ok {
			k.fromP = at
		}
		if at, ok := l.portSpot(k.to, toPort); ok {
			k.toP = at
		}
	}
}

func (l *layout) portSpot(s *slot, name string) (int, bool) {
	if name == "" || s.n == nil {
		return 0, false
	}
	content, ok := s.n.content.(portFinder)
	if !ok {
		return 0, false
	}
	w, h := s.size, s.main
	if l.across {
		w, h = h, w
	}
	x, y, ok := content.port(name, w, h)
	if l.across {
		x = y
	}
	return l.start(s) + x, ok
}

func (l *layout) tracks(g *gap, r []*slot) {
	byPort := map[int]*bus{}
	for _, s := range r {
		for _, k := range s.out {
			b := byPort[k.fromP]
			if b == nil {
				b = &bus{from: k.fromP}
				byPort[k.fromP] = b
				g.buses = append(g.buses, b)
			}
			b.links = append(b.links, k)
		}
	}
	var bent []*bus
	for _, b := range g.buses {
		if b.bends() {
			bent = append(bent, b)
		}
	}
	slices.SortStableFunc(bent, func(a, b *bus) int { return cmp.Compare(a.from, b.from) })
	assign := func() int {
		n := 0
		for i, b := range bent {
			b.track = 0
			lo, hi := b.reach()
			for _, o := range bent[:i] {
				if olo, ohi := o.reach(); lo <= ohi+1 && olo <= hi+1 {
					b.track = max(b.track, o.track+1)
				}
			}
			n = max(n, b.track+1)
		}
		return n
	}
	cost := func() int {
		n := assign()
		for _, a := range bent {
			lo, hi := a.reach()
			for _, b := range g.buses {
				if a == b {
					continue
				}
				track := b.track
				if !b.bends() {
					track = -1
				}
				if b.from > lo && b.from < hi && (track > a.track || track < 0) {
					n += 4
				}
				if b.from == lo && track > a.track || b.from == hi && track > a.track {
					n += 50
				}
				for _, k := range b.links {
					if k.toP > lo && k.toP < hi && track >= 0 && track < a.track {
						n += 4
					}
				}
				for _, k := range a.links {
					if k.toP == b.from && k.toP != a.from && track >= a.track {
						n += 50
					}
				}
			}
		}
		return n
	}
	best := cost()
	passes := 6
	if len(bent) > 12 {
		passes = 0
	}
	for range passes {
		better := false
		for i := range bent {
			for j := i + 1; j < len(bent); j++ {
				bent[i], bent[j] = bent[j], bent[i]
				if c := cost(); c < best {
					best, better = c, true
				} else {
					bent[i], bent[j] = bent[j], bent[i]
				}
			}
		}
		if !better {
			break
		}
	}
	g.tracks = assign()
}

func (l *layout) xy(main, cross int) (int, int) {
	switch l.dir {
	case "LR":
		return main, cross
	case "RL":
		return l.total - 1 - main, cross
	case "BT":
		return cross, l.total - 1 - main
	}
	return cross, main
}

func (l *layout) rect(m0, c0, m1, c1 int) (x0, y0, x1, y1 int) {
	ax, ay := l.xy(m0, c0)
	bx, by := l.xy(m1, c1)
	return min(ax, bx), min(ay, by), max(ax, bx), max(ay, by)
}

func (l *layout) span(s *slot) (int, int) {
	at := l.rankAt[s.rank]
	if s.n == nil && !s.label {
		return at, at + l.rankLen[s.rank] - 1
	}
	at += (l.rankLen[s.rank] - s.main) / 2
	return at, at + s.main - 1
}

func (l *layout) paint() *Canvas {
	w, h := l.breadth, l.total
	if l.across {
		w, h = h, w
	}
	c := newCanvas(w, h)

	type title struct {
		x0, x1, y int
		text      string
	}
	var titles []title
	for _, k := range l.g.clusters {
		if k.n == 0 {
			continue
		}
		before, after := l.gaps[k.min], l.gaps[k.max+1]
		m0 := l.rankAt[k.min] - before.trail - depthStart(k)*l.pitch() + l.pitch() - 1
		m1 := l.rankAt[k.max] + l.rankLen[k.max] - 1 + after.lead + (depthEnd(k)-1)*l.pitch() + 1
		x0, y0, x1, y1 := l.rect(m0, l.pos[k.left], m1, l.pos[k.right])
		if k.bg != 0 {
			c.tint(x0, y0, x1, y1, 1, k.bg)
		} else {
			c.tint(x0, y0, x1, y1, GroupTint, 0)
		}
		frame := "╭╮╰╯─│"
		if k.dashed {
			frame = "╭╮╰╯╌╎"
		}
		c.box(x0, y0, x1, y1, frame, Frame, 0)
		if k.title != "" {
			titles = append(titles, title{x0, x1, y0, k.title})
		}
	}

	port := map[[2]int]int{}
	number := func(a, b int) int {
		key := [2]int{a, b}
		if port[key] == 0 {
			port[key] = len(port) + 1
		}
		return port[key]
	}
	source, target := map[*edge]int{}, map[*edge]int{}
	for _, k := range l.links {
		if k.from.n != nil {
			source[k.e] = number(k.from.positionIndex, k.fromP)
		}
		if k.to.n != nil {
			target[k.e] = number(-1-k.to.positionIndex, k.toP)
		}
	}
	type tip struct {
		main, cross int
		end         bool
		head        string
		hue         int8
		color       uint32
	}
	var tips []tip
	for i := 1; i < len(l.gaps); i++ {
		g := l.gaps[i]
		for _, b := range g.buses {
			for _, k := range b.links {
				if k.e.hidden {
					continue
				}
				_, from := l.span(k.from)
				if k.from.n == nil && !k.from.label {
					from = l.rankAt[k.from.rank]
				}
				to, _ := l.span(k.to)
				hue := k.e.from.hue
				w := wire{src: source[k.e], kind: k.e.kind, hue: hue, lineColor: k.e.lineColor}
				last := w
				if k.to.n != nil {
					last.dst = target[k.e]
				}
				if h := k.headAt(true); k.to.n != nil && h != "" {
					to--
					tips = append(tips, tip{to, k.toP, true, h, hue, k.e.lineColor})
				}
				if h := k.headAt(false); k.from.n != nil && h != "" {
					from++
					tips = append(tips, tip{from, k.fromP, false, h, hue, k.e.lineColor})
				}
				draw := func(w wire, m0, c0, m1, c1 int) {
					x0, y0 := l.xy(m0, c0)
					x1, y1 := l.xy(m1, c1)
					c.line(x0, y0, x1, y1, w)
				}
				if k.fromP == k.toP {
					draw(last, from, k.fromP, to, k.toP)
					continue
				}
				t := g.at + g.lead + g.ends + b.track*l.pitch()
				draw(w, from, k.fromP, t, k.fromP)
				draw(w, t, k.fromP, t, k.toP)
				draw(last, t, k.toP, to, k.toP)
			}
		}
	}
	c.settle()
	for _, t := range titles {
		c.frameTitle(t.x0, t.x1, t.y, t.text)
	}
	for _, t := range tips {
		x, y := l.xy(t.main, t.cross)
		c.put(x, y, l.tipGlyph(t.head, t.end), Arrow, t.hue)
		if t.color != 0 {
			c.at(x, y).Bg = t.color
		}
	}

	for _, r := range l.ranks {
		for _, s := range r {
			m0, m1 := l.span(s)
			switch {
			case s.n != nil:
				x0, y0, x1, y1 := l.rect(m0, l.start(s), m1, l.start(s)+s.size-1)
				c.node(s.n, x0, y0, x1, y1)
			case s.label && !s.e.hidden:
				x0, y0, x1, y1 := l.rect(m0, l.start(s), m1, l.start(s)+s.size-1)
				lines := l.labelLinesFacingEnds(s.e)
				y0 += (y1 - y0 + 1 - len(lines)) / 2
				for k, line := range lines {
					at := x0 + (x1-x0+1-width(line))/2
					for i := range c.text(at, y0+k, line, Label, s.e.from.hue) {
						if s.e.lineColor != 0 {
							c.at(at+i, y0+k).Bg = s.e.lineColor
						}
					}
				}
			}
		}
	}
	return c
}

func (l *layout) tipGlyph(head string, atEnd bool) string {
	switch head {
	case "circle":
		return "●"
	case "ring":
		return "○"
	case "contains":
		return "⊕"
	case "cross":
		return "✕"
	case "diamond":
		return "◆"
	case "hollow":
		return "◇"
	}
	dir := map[string]int{"TB": 0, "LR": 1, "BT": 2, "RL": 3}[l.dir]
	if !atEnd {
		dir = (dir + 2) % 4
	}
	if head == "triangle" {
		return []string{"▽", "▷", "△", "◁"}[dir]
	}
	return []string{"▼", "▶", "▲", "◀"}[dir]
}

func cut(s string, w int) string {
	if width(s) <= w {
		return s
	}
	out := ""
	for _, r := range s {
		if width(out+string(r)) > w-1 {
			break
		}
		out += string(r)
	}
	return out + "…"
}

func (c *Canvas) colorBorder(x0, y0, x1, y1 int, color uint32) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if x == x0 || x == x1 || y == y0 || y == y1 {
				p := c.at(x, y)
				p.Tint, p.Bg = NoTint, color
			}
		}
	}
}

func (c *Canvas) addJunctions(x0, y0, x1, y1 int, role Role, hue int8) {
	for x := x0 + 1; x < x1; x++ {
		if c.touches(x, y1, south) {
			c.put(x, y1, "┬", role, hue)
		}
		if c.touches(x, y0, north) {
			c.put(x, y0, "┴", role, hue)
		}
	}
	for y := y0 + 1; y < y1; y++ {
		if c.touches(x1, y, east) {
			c.put(x1, y, "├", role, hue)
		}
		if c.touches(x0, y, west) {
			c.put(x0, y, "┤", role, hue)
		}
	}
}

func (c *Canvas) node(n *node, x0, y0, x1, y1 int) {
	if n.shape == unseen {
		return
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			p := c.at(x, y)
			p.Ch, p.Role, p.Cont = "", Blank, false
		}
	}
	if n.content != nil {
		n.content.paint(c, n, x0, y0, x1, y1)
		return
	}
	mid := (x0 + x1) / 2
	if n.shape == borderless {
		c.lines(n, x0, x1, y0+(y1-y0+1-len(n.lines))/2)
		return
	}
	if n.shape == start || n.shape == end {
		c.put(mid, (y0+y1)/2, map[shape]string{start: "●", end: "◉"}[n.shape], Strong, n.hue)
		return
	}
	glyphs := map[shape]string{round: "╭╮╰╯─│", circle: "╭╮╰╯─│", store: "╭╮╰╯─│", diamond: "╱╲╲╱─│", double: "╓╖╙╜─║", note: "┌┐└┘┄┆", openSided: "───── "}[n.shape]
	if glyphs == "" {
		glyphs = "┌┐└┘─│"
	}
	glyphs = cmp.Or(n.glyphs, glyphs)
	c.tint(x0, y0, x1, y1, n.hue, n.bg)
	c.box(x0, y0, x1, y1, glyphs, Border, n.hue)
	c.addJunctions(x0, y0, x1, y1, Border, n.hue)
	if n.borderColor != 0 {
		c.colorBorder(x0, y0, x1, y1, n.borderColor)
	}
	if n.fg != 0 {
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				c.at(x, y).Fg = n.fg
			}
		}
	}
	if n.shape == table {
		c.table(n, x0, y0, x1)
		return
	}
	y := y0 + (y1-y0+1-len(n.lines))/2
	if n.shape == store {
		for x := x0 + 1; x < x1; x++ {
			c.put(x, y0+1, "─", Border, n.hue)
		}
		c.put(x0, y0+1, "├", Border, n.hue)
		c.put(x1, y0+1, "┤", Border, n.hue)
		y = y0 + 2 + (y1-y0-2-len(n.lines))/2
	}
	if n.shape == circle && y1-y0 == 2 {
		c.put(x0, y0+1, "(", Border, n.hue)
		c.put(x1, y0+1, ")", Border, n.hue)
	}
	c.lines(n, x0, x1, y)
}

func (c *Canvas) lines(n *node, x0, x1, y int) {
	for k, line := range n.lines {
		c.text(x0+(x1-x0+1-width(line))/2, y+k, line, Text, n.hue)
	}
}

func (c *Canvas) table(n *node, x0, y0, x1 int) {
	titles := strings.Split(n.label, "\n")
	for k, title := range titles {
		title = cut(title, x1-x0-1)
		role := Strong
		if strings.HasPrefix(title, "«") && len(titles) > 1 {
			role = Muted
		}
		c.text(x0+(x1-x0+1-width(title))/2, y0+1+k, title, role, n.hue)
	}
	a, b, _ := tableColumns(n)
	rule := func(y int) {
		c.put(x0, y, "├", Border, n.hue)
		c.put(x1, y, "┤", Border, n.hue)
		for x := x0 + 1; x < x1; x++ {
			c.put(x, y, "─", Border, n.hue)
		}
	}
	body := y0 + 1 + len(titles)
	if len(n.rows) > 0 {
		rule(body)
	}
	for k, r := range n.rows {
		y := body + 1 + k
		if r.rule {
			rule(y)
			continue
		}
		x := x0 + 2
		if a > 0 {
			c.text(x, y, r.lead, Muted, n.hue)
			x += a + 2
		}
		c.text(x, y, r.text, Text, n.hue)
		c.text(x+b+2, y, r.tail, Strong, n.hue)
	}
}
