package diagram

import (
	"errors"
	"math"
	"slices"
	"strings"
)

const (
	maxQuadrantPoints  = 200
	widestQuadrantPlot = 73
	numberedMarks      = "123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

type quadrantPoint struct {
	name string
	x, y float64
}

type quadrantChart struct {
	title                    string
	left, right, bottom, top string
	quadrants                [4]string
	points                   []quadrantPoint
}

func parseQuadrant(src string) (*quadrantChart, error) {
	front, lines, err := frontMatterAndLines(src)
	if err != nil {
		return nil, err
	}
	q := &quadrantChart{title: frontTitle(front)}
	if len(lines) == 0 || strings.TrimRight(lines[0].text, ";:") != "quadrantChart" {
		return nil, errors.New("a quadrant chart starts with a line that says quadrantChart")
	}
	for i := 1; i < len(lines); i++ {
		if last, found, err := skipAccessible(lines, i); err != nil {
			return nil, err
		} else if found {
			i = last
			continue
		}
		if word, rest := firstWord(lines[i].text); strings.EqualFold(word, "title") {
			q.title = chartLabel(rest)
			continue
		}
		for _, statement := range splitOutside(lines[i].text, ';') {
			if err := q.read(strings.TrimSpace(statement)); err != nil {
				return nil, err
			}
		}
	}
	return q, nil
}

var quadrantKeywords = []string{"x-axis", "y-axis", "quadrant-1", "quadrant-2", "quadrant-3", "quadrant-4", "classDef"}

func (q *quadrantChart) read(statement string) error {
	if statement == "" {
		return nil
	}
	word, rest := firstWord(statement)
	switch keyword := keywordIn(word, quadrantKeywords); {
	case keyword == "x-axis" && rest != "":
		q.left, q.right = axisEnds(rest)
	case keyword == "y-axis" && rest != "":
		q.bottom, q.top = axisEnds(rest)
	case keyword == "classDef":
		_, styles := firstWord(rest)
		if !validPointStyles(styles) {
			return cantRead(statement)
		}
	case strings.HasPrefix(keyword, "quadrant-") && rest != "":
		q.quadrants[keyword[len(keyword)-1]-'1'] = chartLabel(rest)
	default:
		return q.readPoint(statement)
	}
	return nil
}

func axisEnds(s string) (from, to string) {
	if i := arrowOutsideQuotes(s); i >= 0 {
		return chartLabel(strings.TrimRight(s[:i], "-")), chartLabel(s[i+3:])
	}
	return chartLabel(s), ""
}

func validPointStyles(styles string) bool {
	if strings.TrimSpace(styles) == "" {
		return true
	}
	for style := range strings.SplitSeq(styles, ",") {
		key, value, _ := strings.Cut(style, ":")
		switch strings.TrimSpace(key) {
		case "radius", "color", "stroke-color", "stroke-width":
			if strings.TrimSpace(value) == "" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (q *quadrantChart) readPoint(statement string) error {
	open := strings.LastIndexByte(statement, '[')
	if open < 0 {
		return cantRead(statement)
	}
	name, hasColon := strings.CutSuffix(strings.TrimSpace(statement[:open]), ":")
	inside, styles, closed := strings.Cut(statement[open+1:], "]")
	xText, yText, two := strings.Cut(inside, ",")
	x, xOK := finiteNumber(xText)
	y, yOK := finiteNumber(yText)
	name, _, _ = strings.Cut(name, ":::")
	name = chartLabel(name)
	switch {
	case !hasColon || !closed || !two || !xOK || !yOK || name == "" || !validPointStyles(styles):
		return cantRead(statement)
	case x < 0 || x > 1 || y < 0 || y > 1:
		return errors.New("points must lie between 0 and 1")
	case len(q.points) == maxQuadrantPoints:
		return errTooBig
	}
	q.points = append(q.points, quadrantPoint{name, x, y})
	return nil
}

type cellUse uint8

const (
	freeCell cellUse = iota
	ruledCell
	writtenCell
)

type quadrantPlot struct {
	w, h int
	used []cellUse
}

func newQuadrantPlot(maxW int) *quadrantPlot {
	w := max(min(maxW, widestQuadrantPlot), 21)
	w -= 1 - w%2
	h := max(min(w*3/10, 23), 13)
	h += 1 - h%2
	p := &quadrantPlot{w: w, h: h, used: make([]cellUse, w*h)}
	for y := range h {
		for x := range w {
			if y == 0 || y == h-1 || y == h/2 || x == 0 || x == w-1 || x == w/2 {
				p.used[y*w+x] = ruledCell
			}
		}
	}
	return p
}

func (p *quadrantPlot) quadrantWidth() int { return p.w/2 - 1 }

func (p *quadrantPlot) quadrantCorner(quadrant int) (x, y int) {
	x, y = 1, 1
	if quadrant == 0 || quadrant == 3 {
		x = p.w/2 + 1
	}
	if quadrant >= 2 {
		y = p.h/2 + 1
	}
	return x, y
}

func (p *quadrantPlot) fits(x, y, w int) bool {
	if x < 1 || y < 0 || x+w >= p.w || y >= p.h {
		return false
	}
	row := p.used[y*p.w : (y+1)*p.w]
	for i := x; i < x+w; i++ {
		if row[i] != freeCell {
			return false
		}
	}
	return row[x-1] != writtenCell && row[x+w] != writtenCell
}

func (p *quadrantPlot) write(x, y, w int) {
	for i := x; i < x+w; i++ {
		p.used[y*p.w+i] = writtenCell
	}
}

type quadrantMark struct {
	x, y   int
	names  string
	symbol string
}

func (p *quadrantPlot) placeMarks(points []quadrantPoint) []quadrantMark {
	marks := make([]quadrantMark, 0, len(points))
	for _, pt := range points {
		x := 1 + int(math.Round(pt.x*float64(p.w-3)))
		y := 1 + int(math.Round((1-pt.y)*float64(p.h-3)))
		if at := slices.IndexFunc(marks, func(m quadrantMark) bool { return m.x == x && m.y == y }); at >= 0 {
			marks[at].names += ", " + pt.name
			continue
		}
		marks = append(marks, quadrantMark{x, y, pt.name, "●"})
		p.write(x, y, 1)
	}
	return marks
}

func (p *quadrantPlot) placeQuadrantName(quadrant int, name string, centred bool) (texts []placedText, ok bool) {
	lines := wrap(name, p.quadrantWidth()-2)
	left, top := p.quadrantCorner(quadrant)
	height := p.h/2 - 1
	if len(lines) > height {
		return nil, false
	}
	first := top
	if centred {
		first = top + (height-len(lines))/2
	}
rows:
	for try := range height - len(lines) + 1 {
		y := top + (first-top+try)%(height-len(lines)+1)
		for i, l := range lines {
			if !p.fits(left+(p.quadrantWidth()-width(l))/2, y+i, width(l)) {
				continue rows
			}
		}
		texts = make([]placedText, len(lines))
		for i, l := range lines {
			x := left + (p.quadrantWidth()-width(l))/2
			texts[i] = placedText{x, y + i, l, Strong, quadrantHue(quadrant)}
			p.write(x, y+i, width(l))
		}
		return texts, true
	}
	return nil, false
}

func (p *quadrantPlot) placeBeside(m quadrantMark) (placedText, bool) {
	w := width(m.names)
	for _, at := range [...][2]int{
		{m.x + 2, m.y}, {m.x - 1 - w, m.y}, {m.x - w/2, m.y - 1}, {m.x - w/2, m.y + 1},
		{m.x + 1, m.y - 1}, {m.x + 1, m.y + 1}, {m.x - w, m.y - 1}, {m.x - w, m.y + 1},
	} {
		if p.fits(at[0], at[1], w) {
			p.write(at[0], at[1], w)
			return placedText{at[0], at[1], m.names, Text, 0}, true
		}
	}
	return placedText{}, false
}

func quadrantHue(quadrant int) int8 { return [...]int8{2, 1, 4, 3}[quadrant] }

func (p *quadrantPlot) quadrantAt(x, y int) int {
	switch {
	case y < p.h/2 && x >= p.w/2:
		return 0
	case y < p.h/2:
		return 1
	case x < p.w/2:
		return 2
	}
	return 3
}

func drawQuadrant(src string, maxW int) (*Canvas, error) {
	q, err := parseQuadrant(src)
	if err != nil {
		return nil, err
	}
	room := max(maxW/5, longestWord(q.top), longestWord(q.bottom))
	upper, lower := gutterLines(q.top, room), gutterLines(q.bottom, room)
	gutter := max(maxWidth(upper), maxWidth(lower))
	left := 0
	if gutter > 0 {
		left = gutter + 1
	}
	p := newQuadrantPlot(maxW - left)
	marks := p.placeMarks(q.points)
	var texts []placedText
	var keys []key
	for i, name := range q.quadrants {
		if name == "" {
			continue
		}
		if placed, ok := p.placeQuadrantName(i, name, len(q.points) == 0); ok {
			texts = append(texts, placed...)
		} else {
			keys = append(keys, key{[...]string{"↗", "↖", "↙", "↘"}[i], quadrantHue(i), name})
		}
	}
	numbered := 0
	for i := range marks {
		if t, ok := p.placeBeside(marks[i]); ok {
			texts = append(texts, t)
			continue
		}
		if numbered == len(numberedMarks) {
			return nil, errors.New("this chart has too many points to name")
		}
		marks[i].symbol = numberedMarks[numbered : numbered+1]
		keys = append(keys, key{marks[i].symbol, quadrantHue(p.quadrantAt(marks[i].x, marks[i].y)), marks[i].names})
		numbered++
	}
	below := func(name string) []string {
		if name == "" {
			return nil
		}
		return wrap(name, p.quadrantWidth())
	}
	fromX, toX := below(q.left), below(q.right)
	whole, c, err := newPage(q.title, keys, left+p.w, p.h+max(len(fromX), len(toX)), maxW)
	if err != nil {
		return nil, err
	}
	p.draw(c, left)
	for _, t := range texts {
		c.text(left+t.x, t.y, t.text, t.role, t.hue)
	}
	for _, m := range marks {
		c.put(left+m.x, m.y, m.symbol, Arrow, quadrantHue(p.quadrantAt(m.x, m.y)))
	}
	for i, l := range fromX {
		c.center(left+1, p.h+i, p.quadrantWidth(), l, Label, 0)
	}
	for i, l := range toX {
		c.center(left+p.w/2+1, p.h+i, p.quadrantWidth(), l, Label, 0)
	}
	drawGutter(c, upper, gutter, p.h/4)
	drawGutter(c, lower, gutter, p.h*3/4)
	return whole, nil
}

func gutterLines(name string, room int) []string {
	if name == "" {
		return nil
	}
	return wrap(name, min(widestLine(name), room))
}

func drawGutter(c *Canvas, lines []string, gutter, middle int) {
	for i, l := range lines {
		c.text(gutter-width(l), middle-(len(lines)-1)/2+i, l, Label, 0)
	}
}

func junction(x, y, w, h int) string {
	row, col := 1, 1
	switch y {
	case 0:
		row = 0
	case h - 1:
		row = 2
	}
	switch x {
	case 0:
		col = 0
	case w - 1:
		col = 2
	}
	switch {
	case (y == 0 || y == h-1 || y == h/2) && (x == 0 || x == w-1 || x == w/2):
		return [3][3]string{{"╭", "┬", "╮"}, {"├", "┼", "┤"}, {"╰", "┴", "╯"}}[row][col]
	case y == 0 || y == h-1 || y == h/2:
		return "─"
	}
	return "│"
}

func (p *quadrantPlot) draw(c *Canvas, left int) {
	for quadrant := range 4 {
		x, y := p.quadrantCorner(quadrant)
		c.tint(left+x, y, left+x+p.quadrantWidth()-1, y+p.h/2-2, quadrantHue(quadrant), 0)
	}
	for y := range p.h {
		for x := range p.w {
			if y == 0 || y == p.h-1 || y == p.h/2 || x == 0 || x == p.w-1 || x == p.w/2 {
				c.put(left+x, y, junction(x, y, p.w, p.h), Frame, 0)
			}
		}
	}
}
