package diagram

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

const (
	mostAxes           = 40
	mostCurves         = 12
	mostRings          = 32
	smallestRadarSpoke = 16
	largestRadarSpoke  = 36
)

type radarCurve struct {
	name    string
	entries []string
	values  []float64
}

type radarChart struct {
	title            string
	axisNames, axes  []string
	curves           []radarCurve
	min, max         float64
	maxGiven, legend bool
	polygon          bool
	rings            int
}

func parseRadar(src string) (*radarChart, error) {
	front, lines, err := frontMatterAndLines(src)
	if err != nil {
		return nil, err
	}
	r := &radarChart{title: frontTitle(front), legend: true, rings: 5}
	if len(lines) == 0 {
		return nil, errors.New("this chart is empty")
	}
	if header := strings.TrimRight(lines[0].text, ":;"); header != "radar" && header != "radar-beta" {
		return nil, cantRead(lines[0].text)
	}
	for i := 1; i < len(lines); i++ {
		if last, found, err := skipAccessible(lines, i); err != nil {
			return nil, err
		} else if found {
			i = last
			continue
		}
		l, last := joinUntilClosed(lines, i, "{", "}")
		i = last
		if err := r.read(uncomment(l)); err != nil {
			return nil, err
		}
		if len(r.axes) > mostAxes || len(r.curves) > mostCurves {
			return nil, errTooBig
		}
	}
	return r, r.settle()
}

var radarKeywords = []string{"title", "axis", "curve", "showLegend", "max", "min", "graticule", "ticks"}

func (r *radarChart) read(l string) error {
	word, rest := firstWord(l)
	keyword := keywordIn(word, radarKeywords)
	switch keyword {
	case "":
		return cantRead(l)
	case "title":
		r.title = chartLabel(rest)
		return nil
	}
	for _, item := range splitOutside(l, ',') {
		item = strings.TrimSpace(item)
		if w, after := firstWord(item); strings.EqualFold(w, keyword) {
			item = after
		}
		if !r.readItem(keyword, item) {
			return cantRead(l)
		}
	}
	return nil
}

func (r *radarChart) readItem(keyword, item string) bool {
	if word, rest := firstWord(item); keyword != "axis" && keyword != "curve" {
		if other := keywordIn(word, radarKeywords); other != "" {
			keyword, item = other, rest
		}
	}
	switch keyword {
	case "axis":
		name, label, ok := radarName(item)
		r.axisNames, r.axes = append(r.axisNames, name), append(r.axes, label)
		return ok
	case "curve":
		return r.readCurve(item)
	case "showLegend":
		r.legend = item == "true"
		return item == "true" || item == "false"
	case "graticule":
		r.polygon = item == "polygon"
		return item == "circle" || item == "polygon"
	}
	v, ok := finiteNumber(item)
	switch keyword {
	case "max":
		r.max, r.maxGiven = v, true
	case "min":
		r.min = v
	case "ticks":
		r.rings = int(max(min(v, mostRings), 0))
		return ok && v >= 0
	default:
		return false
	}
	return ok
}

func radarName(s string) (name, label string, ok bool) {
	name, quoted, bracketed := strings.Cut(s, "[")
	name = strings.TrimSpace(name)
	ok = name != "" && !strings.ContainsAny(name, " \t\"'{}]")
	if !bracketed {
		return name, name, ok
	}
	quoted, closed := strings.CutSuffix(strings.TrimSpace(quoted), "]")
	quoted = strings.TrimSpace(quoted)
	if len(quoted) < 2 || !closed || quoted[0] != '"' && quoted[0] != '\'' || quoted[len(quoted)-1] != quoted[0] {
		return name, name, false
	}
	return name, chartLabel(quoted[1 : len(quoted)-1]), ok
}

func (r *radarChart) readCurve(s string) bool {
	open := strings.IndexByte(s, '{')
	if open < 0 || !strings.HasSuffix(s, "}") {
		return false
	}
	_, label, ok := radarName(strings.TrimSpace(s[:open]))
	curve := radarCurve{name: label}
	for _, entry := range splitOutside(s[open+1:len(s)-1], ',') {
		curve.entries = append(curve.entries, strings.TrimSpace(entry))
	}
	r.curves = append(r.curves, curve)
	return ok
}

func (r *radarChart) settle() error {
	if len(r.axes) == 0 {
		return errors.New("this chart has no axes")
	}
	largest := math.Inf(-1)
	for i := range r.curves {
		c := &r.curves[i]
		if err := r.placeValues(c); err != nil {
			return err
		}
		for _, v := range c.values {
			largest = max(largest, v)
		}
	}
	if !r.maxGiven {
		r.max = largest
		if len(r.curves) == 0 {
			r.max = r.min + 1
		}
	}
	if !(r.max > r.min) {
		return errors.New("max must be above min")
	}
	return nil
}

func (r *radarChart) placeValues(c *radarCurve) error {
	if len(c.entries) != len(r.axes) {
		return fmt.Errorf("curve %.60q needs one value for each axis", c.name)
	}
	c.values = make([]float64, len(r.axes))
	named := strings.Contains(c.entries[0], ":")
	var placed uint64
	for i, entry := range c.entries {
		at, value := i, entry
		if name, v, ok := strings.Cut(entry, ":"); ok != named {
			return cantRead(entry)
		} else if named {
			at, value = -1, v
			for j, axis := range r.axisNames {
				if axis == strings.TrimSpace(name) && placed&(1<<j) == 0 {
					at = j
					break
				}
			}
		}
		v, ok := finiteNumber(value)
		if !ok || at < 0 {
			return cantRead(entry)
		}
		c.values[at], placed = v, placed|1<<at
	}
	return nil
}

const braille = "⠀⠁⠂⠃⠄⠅⠆⠇⠈⠉⠊⠋⠌⠍⠎⠏⠐⠑⠒⠓⠔⠕⠖⠗⠘⠙⠚⠛⠜⠝⠞⠟⠠⠡⠢⠣⠤⠥⠦⠧⠨⠩⠪⠫⠬⠭⠮⠯⠰⠱⠲⠳⠴⠵⠶⠷⠸⠹⠺⠻⠼⠽⠾⠿⡀⡁⡂⡃⡄⡅⡆⡇⡈⡉⡊⡋⡌⡍⡎⡏⡐⡑⡒⡓⡔⡕⡖⡗⡘⡙⡚⡛⡜⡝⡞⡟⡠⡡⡢⡣⡤⡥⡦⡧⡨⡩⡪⡫⡬⡭⡮⡯⡰⡱⡲⡳⡴⡵⡶⡷⡸⡹⡺⡻⡼⡽⡾⡿⢀⢁⢂⢃⢄⢅⢆⢇⢈⢉⢊⢋⢌⢍⢎⢏⢐⢑⢒⢓⢔⢕⢖⢗⢘⢙⢚⢛⢜⢝⢞⢟⢠⢡⢢⢣⢤⢥⢦⢧⢨⢩⢪⢫⢬⢭⢮⢯⢰⢱⢲⢳⢴⢵⢶⢷⢸⢹⢺⢻⢼⢽⢾⢿⣀⣁⣂⣃⣄⣅⣆⣇⣈⣉⣊⣋⣌⣍⣎⣏⣐⣑⣒⣓⣔⣕⣖⣗⣘⣙⣚⣛⣜⣝⣞⣟⣠⣡⣢⣣⣤⣥⣦⣧⣨⣩⣪⣫⣬⣭⣮⣯⣰⣱⣲⣳⣴⣵⣶⣷⣸⣹⣺⣻⣼⣽⣾⣿"

type dots struct {
	w, h int
	bits []uint8
	hue  []int8
}

func newDots(w, h int) *dots {
	return &dots{w, h, make([]uint8, w*h), make([]int8, w*h)}
}

func (d *dots) set(x, y int, hue int8) {
	if x < 0 || y < 0 || x >= d.w*2 || y >= d.h*4 {
		return
	}
	i := y/4*d.w + x/2
	d.bits[i] |= [2][4]uint8{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}[x%2][y%4]
	d.hue[i] = hue
}

type dashes struct{ on, off int }

func (d *dots) line(x0, y0, x1, y1 float64, hue int8, pattern dashes) {
	n := max(int(math.Ceil(max(math.Abs(x1-x0), math.Abs(y1-y0)))), 1)
	for i := 0; i <= n; i++ {
		if i%(pattern.on+pattern.off) < pattern.on {
			t := float64(i) / float64(n)
			d.set(int(math.Round(x0+t*(x1-x0))), int(math.Round(y0+t*(y1-y0))), hue)
		}
	}
}

func (d *dots) paint(c *Canvas, x, y int, role Role) {
	for i, b := range d.bits {
		if b != 0 {
			c.put(x+i%d.w, y+i/d.w, braille[int(b)*3:int(b)*3+3], role, d.hue[i])
		}
	}
}

type radarShape struct {
	spoke, n int
}

func (s radarShape) w() int { return s.spoke + 1 }
func (s radarShape) h() int { return s.spoke/2 + 1 }

func (s radarShape) direction(axis int) (x, y float64) {
	angle := 2*math.Pi*float64(axis)/float64(s.n) - math.Pi/2
	return math.Cos(angle), math.Sin(angle)
}

func (s radarShape) dot(axis int, share float64) (x, y float64) {
	dx, dy := s.direction(axis)
	r := float64(s.spoke)
	return r + dx*r*share, r + dy*r*share
}

type radarLabel struct {
	x, y  int
	lines []string
}

func (l radarLabel) overlaps(o radarLabel) bool {
	return l.x < o.x+maxWidth(o.lines)+1 && o.x < l.x+maxWidth(l.lines)+1 && l.y < o.y+len(o.lines) && o.y < l.y+len(l.lines)
}

func (s radarShape) labels(axes []string, w int) []radarLabel {
	labels := make([]radarLabel, len(axes))
	for i, name := range axes {
		l := radarLabel{lines: wrap(name, w)}
		dx, dy := s.direction(i)
		px, py := s.dot(i, 1)
		col, row, wide := int(px)/2, int(py)/4, maxWidth(l.lines)
		step := 1
		switch {
		case dx > 0.3:
			l.x, l.y = col+2, row-(len(l.lines)-1)/2
		case dx < -0.3:
			l.x, l.y = col-1-wide, row-(len(l.lines)-1)/2
		case dy < 0:
			l.x, l.y, step = col-(wide-1)/2, row-len(l.lines), -1
		default:
			l.x, l.y = col-(wide-1)/2, row+1
		}
		for moved := true; moved; {
			moved = false
			for _, other := range labels[:i] {
				if l.overlaps(other) {
					l.y, moved = l.y+step, true
				}
			}
		}
		labels[i] = l
	}
	return labels
}

type radarDrawing struct {
	shape     radarShape
	labels    []radarLabel
	left, top int
	w, h      int
}

func (r *radarChart) layShape(maxW int) radarDrawing {
	widest, word := 0, 0
	for _, a := range r.axes {
		widest, word = max(widest, widestLine(a)), max(word, longestWord(a))
	}
	labelW := min(widest, max(maxW/5, min(word, maxW/3), 6))
	spoke := max(min(maxW-2*labelW-4, largestRadarSpoke), smallestRadarSpoke) / 4 * 4
	d := radarDrawing{shape: radarShape{spoke, len(r.axes)}}
	d.labels = d.shape.labels(r.axes, labelW)
	right, bottom := d.shape.w(), d.shape.h()
	for _, l := range d.labels {
		d.left, d.top = max(d.left, -l.x), max(d.top, -l.y)
		right, bottom = max(right, l.x+maxWidth(l.lines)), max(bottom, l.y+len(l.lines))
	}
	d.w, d.h = d.left+right, d.top+bottom
	return d
}

var curveDashes = []dashes{{1, 0}, {5, 3}, {1, 2}, {9, 2}}

var spokeDashes, rimDashes, innerDashes = dashes{1, 3}, dashes{1, 2}, dashes{1, 5}

func (s radarShape) drawRing(d *dots, share float64, polygon bool, pattern dashes) {
	sides := s.n
	if !polygon || sides < 3 {
		sides = 64
	}
	ring := radarShape{s.spoke, sides}
	for side := range sides {
		x0, y0 := ring.dot(side, share)
		x1, y1 := ring.dot((side+1)%sides, share)
		d.line(x0, y0, x1, y1, 0, pattern)
	}
}

func (r *radarChart) share(v float64) float64 { return max(0, min((v-r.min)/(r.max-r.min), 1)) }

func (r *radarChart) vertexCell(s radarShape, curve, axis int) (x, y int) {
	dx, dy := s.dot(axis, r.share(r.curves[curve].values[axis]))
	return int(math.Round(dx)) / 2, int(math.Round(dy)) / 4
}

func (r *radarChart) curvesMeet(s radarShape) bool {
	taken := map[[2]int]bool{}
	for i := range r.curves {
		for axis := range s.n {
			x, y := r.vertexCell(s, i, axis)
			if taken[[2]int{x, y}] {
				return true
			}
			taken[[2]int{x, y}] = true
		}
	}
	return false
}

func (r *radarChart) drawShape(c *Canvas, d radarDrawing) {
	s := d.shape
	grid, curves := newDots(s.w(), s.h()), newDots(s.w(), s.h())
	for axis := range s.n {
		x, y := s.dot(axis, 1)
		grid.line(float64(s.spoke), float64(s.spoke), x, y, 0, spokeDashes)
	}
	if r.rings > 0 {
		s.drawRing(grid, 1, r.polygon, rimDashes)
	}
	if r.rings > 1 {
		s.drawRing(grid, float64(r.rings/2)/float64(r.rings), r.polygon, innerDashes)
	}
	for i, curve := range r.curves {
		for axis, v := range curve.values {
			x0, y0 := s.dot(axis, r.share(v))
			x1, y1 := s.dot((axis+1)%s.n, r.share(curve.values[(axis+1)%s.n]))
			curves.line(x0, y0, x1, y1, hueAt(i), curveDashes[i%len(curveDashes)])
		}
	}
	grid.paint(c, d.left, d.top, Frame)
	curves.paint(c, d.left, d.top, Arrow)
	for i := range r.curves {
		for axis := range s.n {
			x, y := r.vertexCell(s, i, axis)
			p := c.at(d.left+x, d.top+y)
			mark, hue := seriesMarks[i%len(seriesMarks)], hueAt(i)
			if p.Role == Strong {
				mark, hue = "◎", 0
			}
			p.Ch, p.Role, p.Hue = mark, Strong, hue
		}
	}
	for _, l := range d.labels {
		for i, line := range l.lines {
			c.text(d.left+l.x, d.top+l.y+i, line, Text, 0)
		}
	}
}

type radarTable struct {
	names   [][]string
	nameW   int
	columns []int
	heads   [][]string
	w, h    int
}

func (r *radarChart) table(maxW int) (radarTable, bool) {
	t := radarTable{columns: make([]int, len(r.curves)), heads: make([][]string, len(r.curves))}
	for _, a := range r.axes {
		t.nameW = max(t.nameW, widestLine(a))
	}
	t.nameW = min(t.nameW, max(maxW/3, 8))
	t.w = t.nameW
	headRows := 1
	for i, c := range r.curves {
		widest := max(longestWord(c.name)+2, 4)
		for _, v := range c.values {
			widest = max(widest, len(shortNumber(v)))
		}
		room := max(widest, (maxW-t.nameW)/len(r.curves)-2)
		t.heads[i] = wrap(c.name, room-2)
		t.columns[i] = max(widest, maxWidth(t.heads[i])+2)
		headRows = max(headRows, len(t.heads[i]))
		t.w += t.columns[i] + 2
	}
	t.h = headRows
	for _, a := range r.axes {
		t.names = append(t.names, wrap(a, t.nameW))
		t.h += len(t.names[len(t.names)-1])
	}
	return t, t.w <= maxW
}

func (r *radarChart) drawTable(c *Canvas, t radarTable, top int) {
	x, headRows := t.nameW, t.h
	for _, lines := range t.names {
		headRows -= len(lines)
	}
	for i, head := range t.heads {
		x += 2 + t.columns[i]
		from := x - maxWidth(head)
		c.put(from-2, top, seriesMarks[i%len(seriesMarks)], Arrow, hueAt(i))
		for row, l := range head {
			c.text(from, top+row, l, Strong, hueAt(i))
		}
	}
	y := top + headRows
	for axis, lines := range t.names {
		for row, l := range lines {
			c.text(0, y+row, l, Muted, 0)
		}
		x := t.nameW
		for i, curve := range r.curves {
			x += 2 + t.columns[i]
			v := shortNumber(curve.values[axis])
			c.text(x-len(v), y, v, Text, 0)
		}
		y += len(lines)
	}
}

func (r *radarChart) valueLists() []string {
	lists := make([]string, len(r.curves))
	for i, c := range r.curves {
		var b strings.Builder
		b.WriteString(c.name + ":")
		for axis, v := range c.values {
			if axis > 0 {
				b.WriteByte(',')
			}
			b.WriteString(" " + r.axes[axis] + " " + shortNumber(v))
		}
		lists[i] = b.String()
	}
	return lists
}

func drawRadar(src string, maxW int) (*Canvas, error) {
	r, err := parseRadar(src)
	if err != nil {
		return nil, err
	}
	d := r.layShape(maxW)
	scale := shortNumber(r.min) + " at the center, " + shortNumber(r.max) + " at the rim"
	if r.curvesMeet(d.shape) {
		scale += ", ◎ where curves meet"
	}
	caption := wrap(scale, maxW)
	var table radarTable
	var keys []key
	fits := false
	if r.legend && len(r.curves) > 0 {
		if table, fits = r.table(maxW); !fits {
			for i, list := range r.valueLists() {
				keys = append(keys, key{seriesMarks[i%len(seriesMarks)], hueAt(i), list})
			}
		}
	}
	w, h := max(d.w, maxWidth(caption)), d.h+1+len(caption)
	if fits {
		w, h = max(w, table.w), h+1+table.h
	}
	whole, c, err := newPage(r.title, keys, w, h, maxW)
	if err != nil {
		return nil, err
	}
	r.drawShape(c, d)
	for i, l := range caption {
		c.text(0, d.h+1+i, l, Muted, 0)
	}
	if fits {
		r.drawTable(c, table, d.h+2+len(caption))
	}
	return whole, nil
}
