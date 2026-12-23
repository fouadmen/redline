package diagram

import (
	"errors"
	"math"
	"strings"
)

const (
	maxXYValues      = 2000
	widestPlot       = 100
	widestBar        = 6
	mostLabelRows    = 3
	columnsPerXYTick = 10
	uprightTickGaps  = 5
)

var seriesMarks = []string{"●", "◆", "▲", "■", "○", "◇", "△", "□"}

type xySeries struct {
	line   bool
	name   string
	values []float64
	labels []string
}

type xyChart struct {
	title, xTitle, yTitle string
	sideways, showValues  bool
	categories            []string
	banded, ranged        bool
	xFrom, xTo            float64
	yFrom, yTo            float64
	yRanged               bool
	series                []xySeries
	count, bars           int
}

func parseXY(src string) (*xyChart, error) {
	front, lines, err := frontMatterAndLines(src)
	if err != nil {
		return nil, err
	}
	c := &xyChart{title: frontTitle(front), showValues: frontValue(front, "showDataLabel") == "true",
		sideways: frontValue(front, "chartOrientation") == "horizontal"}
	if len(lines) == 0 {
		return nil, errors.New("this chart is empty")
	}
	header, orientation := firstWord(strings.TrimRight(lines[0].text, ";"))
	switch {
	case header != "xychart" && header != "xychart-beta":
		return nil, cantRead(lines[0].text)
	case orientation == "horizontal" || orientation == "vertical":
		c.sideways = orientation == "horizontal"
	case orientation != "":
		return nil, cantRead(lines[0].text)
	}
	for i := 1; i < len(lines); i++ {
		if last, found, err := skipAccessible(lines, i); err != nil {
			return nil, err
		} else if found {
			i = last
			continue
		}
		l, last := joinUntilClosed(lines, i, "[", "]")
		i = last
		for _, statement := range splitOutside(l, ';') {
			if err := c.read(strings.TrimSpace(statement)); err != nil {
				return nil, err
			}
		}
	}
	return c, c.settle()
}

var xyKeywords = []string{"title", "x-axis", "y-axis", "bar", "line"}

func (c *xyChart) read(statement string) error {
	if statement == "" {
		return nil
	}
	word, rest := firstWord(statement)
	ok := rest != ""
	switch keywordIn(word, xyKeywords) {
	case "title":
		c.title = chartLabel(rest)
	case "x-axis":
		ok = ok && c.readX(rest)
	case "y-axis":
		ok = ok && c.readY(rest)
	case "bar":
		ok = ok && c.readSeries(rest, false)
	case "line":
		ok = ok && c.readSeries(rest, true)
	default:
		ok = false
	}
	if !ok {
		return cantRead(statement)
	}
	return nil
}

func titleAndRange(s string) (title string, from, to float64, ranged, ok bool) {
	arrow := arrowOutsideQuotes(s)
	if arrow < 0 {
		return chartLabel(s), 0, 0, false, true
	}
	left := strings.TrimSpace(s[:arrow])
	cut := strings.LastIndexAny(left, " \t")
	from, fromOK := finiteNumber(left[cut+1:])
	to, toOK := finiteNumber(s[arrow+3:])
	return chartLabel(left[:max(cut, 0)]), from, to, true, fromOK && toOK
}

func (c *xyChart) readX(s string) bool {
	if open := strings.IndexByte(s, '['); open >= 0 && strings.HasSuffix(s, "]") {
		c.xTitle = chartLabel(s[:open])
		c.categories, c.banded, c.ranged = c.categories[:0], true, false
		for _, category := range splitOutside(s[open+1:len(s)-1], ',') {
			c.categories = append(c.categories, chartLabel(category))
		}
		return len(c.categories) <= maxXYValues
	}
	title, from, to, ranged, ok := titleAndRange(s)
	c.xTitle = title
	if ranged {
		c.xFrom, c.xTo, c.ranged, c.banded = from, to, true, false
	}
	return ok
}

func (c *xyChart) readY(s string) bool {
	title, from, to, ranged, ok := titleAndRange(s)
	c.yTitle = title
	if ranged {
		c.yFrom, c.yTo, c.yRanged = from, to, true
	}
	return ok
}

func (c *xyChart) readSeries(s string, line bool) bool {
	open := strings.IndexByte(s, '[')
	if open < 0 || !strings.HasSuffix(s, "]") {
		return false
	}
	series := xySeries{line: line, name: chartLabel(s[:open])}
	for _, point := range splitOutside(s[open+1:len(s)-1], ',') {
		point = strings.TrimSpace(point)
		text := ""
		if quote := strings.IndexByte(point, '"'); quote >= 0 {
			if !strings.HasSuffix(point[quote+1:], `"`) {
				return false
			}
			point, text = point[:quote], chartLabel(point[quote:])
		}
		v, ok := finiteNumber(point)
		if !ok || math.Abs(v) > 1e300 {
			return false
		}
		series.values = append(series.values, v)
		if line && text != "" {
			for len(series.labels) < len(series.values)-1 {
				series.labels = append(series.labels, "")
			}
			series.labels = append(series.labels, text)
		}
	}
	c.series = append(c.series, series)
	return true
}

func (c *xyChart) settle() error {
	total := 0
	for _, s := range c.series {
		total += len(s.values)
		c.count = max(c.count, len(s.values))
		if !s.line {
			c.bars++
		}
	}
	switch {
	case c.count == 0:
		return errors.New("this chart has no values")
	case total > maxXYValues:
		return errTooBig
	case c.yRanged && c.yFrom >= c.yTo:
		return errors.New("the y-axis range must go from low to high")
	case c.banded && c.count > len(c.categories):
		return errors.New("there are more values than x-axis names")
	}
	if c.banded {
		c.count = len(c.categories)
		return nil
	}
	for _, s := range c.series {
		if len(s.values) != c.count {
			return errors.New("the series have different numbers of values")
		}
	}
	if !c.ranged {
		c.xFrom, c.xTo = 1, float64(c.count)
	}
	c.categories = make([]string, c.count)
	for i := range c.categories {
		at := c.xFrom
		if c.count > 1 {
			at += (c.xTo - c.xFrom) * float64(i) / float64(c.count-1)
		}
		c.categories[i] = shortNumber(at)
	}
	return nil
}

type xyScale struct {
	lo, hi, step float64
}

func (c *xyChart) scale(gaps int) xyScale {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, s := range c.series {
		for _, v := range s.values {
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	if c.yRanged {
		lo, hi = min(lo, c.yFrom), max(hi, c.yTo)
		return xyScale{lo, hi, tickStep(hi-lo, gaps)}
	}
	if c.bars > 0 || lo == hi {
		lo, hi = min(lo, 0), max(hi, 0)
	}
	if lo == hi {
		hi = 1
	}
	step := tickStep(hi-lo, gaps)
	return xyScale{math.Floor(lo/step+1e-9) * step, math.Ceil(hi/step-1e-9) * step, step}
}

func (s xyScale) share(v float64) float64 { return (v - s.lo) / (s.hi - s.lo) }

func (s xyScale) baseline() float64 { return max(s.lo, min(0, s.hi)) }

func (s xyScale) ticks() []float64 {
	first := math.Ceil(s.lo/s.step-1e-9) * s.step
	n := int(min(max((s.hi-first)/s.step+1e-9, 0), 50))
	out := make([]float64, n+1)
	for i := range out {
		out[i] = first + float64(i)*s.step
	}
	return out
}

func (c *xyChart) seriesHue(i int) int8 { return hueAt(i) }

func (c *xyChart) markOf(i int) string {
	if !c.series[i].line {
		return "■"
	}
	n := 0
	for _, s := range c.series[:i] {
		if s.line {
			n++
		}
	}
	return seriesMarks[n%len(seriesMarks)]
}

func (c *xyChart) keys() []key {
	var keys []key
	for i, s := range c.series {
		if s.name != "" {
			keys = append(keys, key{c.markOf(i), c.seriesHue(i), s.name})
		}
	}
	return keys
}

func drawXY(src string, maxW int) (*Canvas, error) {
	c, err := parseXY(src)
	if err != nil {
		return nil, err
	}
	if !c.sideways {
		if upright, fits := c.layUpright(maxW); fits {
			return c.drawUpright(upright, maxW)
		}
	}
	return c.drawSideways(maxW)
}

type xyUpright struct {
	scale                   xyScale
	ticks                   []float64
	tickText                []string
	h, left, slot, barWidth int
	barGap                  int
	names                   [][]string
	nameRows                int
	staggered               bool
	top, spare              int
	titleRows               []string
}

func (u *xyUpright) w() int { return u.left + u.slot*len(u.names) }

func (u *xyUpright) row(v float64) int {
	return u.top + max(0, min(u.h-1, u.h-1-int(math.Floor(u.scale.share(v)*float64(u.h)-1e-9))))
}

func (u *xyUpright) tickRow(v float64) int {
	return u.top + u.h - int(math.Round(u.scale.share(v)*float64(u.h)))
}

func (u *xyUpright) middle(i int) int { return u.left + i*u.slot + (u.slot-1)/2 }

func (u *xyUpright) barColumn(i, bar, bars int) int {
	group := bars*u.barWidth + (bars-1)*u.barGap
	return u.left + i*u.slot + (u.slot-group)/2 + bar*(u.barWidth+u.barGap)
}

func (c *xyChart) layUpright(maxW int) (*xyUpright, bool) {
	target := max(10, min(maxW/6, 16))
	u := &xyUpright{scale: c.scale(uprightTickGaps)}
	u.ticks = u.scale.ticks()
	for _, t := range u.ticks {
		text := shortNumber(t)
		u.tickText = append(u.tickText, text)
		u.left = max(u.left, len(text))
	}
	u.left += 2
	gaps := max(int(math.Round((u.scale.hi-u.scale.lo)/u.scale.step)), 1)
	u.h = gaps * max(int(math.Round(float64(target)/float64(gaps))), 2)

	widest, word := 0, 0
	for _, name := range c.categories {
		widest, word = max(widest, widestLine(name)), max(word, longestWord(name))
	}
	bars, pointLabel := max(c.bars, 1), 0
	for _, s := range c.series {
		for _, label := range s.labels {
			pointLabel = max(pointLabel, width(label))
		}
	}
	u.slot = min((min(maxW, widestPlot)-u.left)/c.count, max(widest+2, bars*4+2, pointLabel+2, 8))
	if u.slot < bars+1 || u.slot < 2 {
		return nil, false
	}
	if u.slot >= bars*3 {
		u.barGap = 1
	}
	u.barWidth = max(1, min((u.slot*2/3-u.barGap*(bars-1))/bars, widestBar))
	if !c.valuesFit(u) || !u.placeNames(c.categories, widest, word) {
		return nil, false
	}
	if c.showValues && c.bars > 0 || c.hasPointLabels() {
		u.spare = 1
	}
	if c.yTitle != "" {
		u.titleRows = wrap(c.yTitle, max(u.w(), min(maxW, width(c.yTitle))))
	}
	u.top = len(u.titleRows) + u.spare
	return u, true
}

func (c *xyChart) hasPointLabels() bool {
	for _, s := range c.series {
		if len(s.labels) > 0 {
			return true
		}
	}
	return false
}

func (c *xyChart) valuesFit(u *xyUpright) bool {
	for _, s := range c.series {
		for i, v := range s.values {
			if !s.line && c.showValues && width(shortNumber(v)) > u.barWidth+min(u.slot-u.barWidth*c.bars, 1) {
				return false
			}
			if i < len(s.labels) && width(s.labels[i]) >= u.slot {
				return false
			}
		}
	}
	return true
}

func (u *xyUpright) placeNames(categories []string, widest, word int) bool {
	u.names = make([][]string, len(categories))
	room := u.slot - 1
	if widest > room && word > room {
		if widest > 2*u.slot-1 {
			return false
		}
		u.staggered, room = true, 2*u.slot-1
	}
	for i, name := range categories {
		u.names[i] = wrap(name, room)
		u.nameRows = max(u.nameRows, len(u.names[i]))
	}
	if u.staggered {
		u.nameRows++
		return u.nameRows == 2
	}
	return u.nameRows <= mostLabelRows
}

func (u *xyUpright) nameColumn(i, w, maxW int) int {
	return max(min(u.middle(i)-(w-1)/2, maxW-w), 0)
}

func (c *xyChart) drawUpright(u *xyUpright, maxW int) (*Canvas, error) {
	h := u.top + u.h + 1 + u.nameRows
	var xTitle []string
	if c.xTitle != "" {
		xTitle = wrap(c.xTitle, u.w())
		h += len(xTitle)
	}
	w := max(u.w(), maxWidth(u.titleRows), maxWidth(xTitle))
	for i, lines := range u.names {
		for _, l := range lines {
			w = max(w, u.nameColumn(i, width(l), maxW)+width(l))
		}
	}
	whole, canvas, err := newPage(c.title, c.keys(), w, h, maxW)
	if err != nil {
		return nil, err
	}
	for y, l := range u.titleRows {
		canvas.text(0, y, l, Muted, 0)
	}
	c.drawUprightAxes(canvas, u)
	c.drawUprightBars(canvas, u)
	c.drawUprightLines(canvas, u)
	for i, lines := range u.names {
		top := u.top + u.h + 1
		if u.staggered {
			top += i % 2
		}
		for row, l := range lines {
			canvas.text(u.nameColumn(i, width(l), maxW), top+row, l, Text, 0)
		}
	}
	for row, l := range xTitle {
		canvas.center(u.left, h-len(xTitle)+row, u.w()-u.left, l, Muted, 0)
	}
	return whole, nil
}

func (c *xyChart) drawUprightAxes(canvas *Canvas, u *xyUpright) {
	axis, floor := u.left-1, u.top+u.h
	for y := u.top; y < floor; y++ {
		canvas.put(axis, y, "│", Frame, 0)
	}
	for x := u.left; x < u.w(); x++ {
		canvas.put(x, floor, "─", Frame, 0)
	}
	canvas.put(axis, floor, "└", Frame, 0)
	for i, t := range u.ticks {
		y := u.tickRow(t)
		canvas.text(axis-1-len(u.tickText[i]), y, u.tickText[i], Muted, 0)
		if y < floor {
			canvas.put(axis, y, "┤", Frame, 0)
			for x := u.left; x < u.w(); x++ {
				canvas.put(x, y, "┈", Frame, 0)
			}
		}
	}
	for i := range u.names {
		canvas.put(u.middle(i), floor, "┬", Frame, 0)
	}
}

func (c *xyChart) drawUprightBars(canvas *Canvas, u *xyUpright) {
	base := u.scale.baseline()
	floor := u.tickRow(base)
	bar := 0
	for n, s := range c.series {
		if s.line {
			continue
		}
		for i, v := range s.values {
			x := u.barColumn(i, bar, c.bars)
			cells := (u.scale.share(v) - u.scale.share(base)) * float64(u.h)
			for dx := range u.barWidth {
				canvas.upOrDown(x+dx, floor, cells, c.seriesHue(n))
			}
			if c.showValues {
				text := shortNumber(v)
				y := floor - int(math.Ceil(cells-1e-9)) - 1
				if cells < 0 {
					y = floor - 1
				}
				canvas.center(x, y, u.barWidth, text, Label, c.seriesHue(n))
			}
		}
		bar++
	}
}

func (c *Canvas) upOrDown(x, floor int, cells float64, hue int8) {
	if cells > 0 {
		for i, eighths := 0, max(int(math.Round(cells*8)), 1); eighths > 0; i, eighths = i+1, eighths-8 {
			c.put(x, floor-1-i, lowEighths[min(eighths, 8)-1], Arrow, hue)
		}
		return
	}
	if cells == 0 {
		return
	}
	for i, halves := 0, max(int(math.Round(-cells*2)), 1); halves > 0; i, halves = i+1, halves-2 {
		block := "█"
		if halves == 1 {
			block = "▀"
		}
		c.put(x, floor+i, block, Arrow, hue)
	}
}

func (c *Canvas) isOpen(x, y int) bool {
	p := c.at(x, y)
	return p.Ch == "" || p.Ch == "┈"
}

func (c *Canvas) thread(x0, y0, x1, y1 int, hue int8) {
	turn := (x0 + x1) / 2
	draw := func(x, y int, ch string) {
		if c.isOpen(x, y) {
			c.put(x, y, ch, Line, hue)
		}
	}
	for x := x0 + 1; x < turn; x++ {
		draw(x, y0, "─")
	}
	for x := turn + 1; x < x1; x++ {
		draw(x, y1, "─")
	}
	switch {
	case y0 == y1:
		draw(turn, y0, "─")
		return
	case y1 < y0:
		draw(turn, y0, "╯")
		draw(turn, y1, "╭")
	default:
		draw(turn, y0, "╮")
		draw(turn, y1, "╰")
	}
	for y := min(y0, y1) + 1; y < max(y0, y1); y++ {
		draw(turn, y, "│")
	}
}

func (c *xyChart) drawUprightLines(canvas *Canvas, u *xyUpright) {
	for n, s := range c.series {
		if !s.line {
			continue
		}
		for i := 1; i < len(s.values); i++ {
			canvas.thread(u.middle(i-1), u.row(s.values[i-1]), u.middle(i), u.row(s.values[i]), c.seriesHue(n))
		}
		for i, v := range s.values {
			canvas.put(u.middle(i), u.row(v), c.markOf(n), Arrow, c.seriesHue(n))
		}
	}
	for n, s := range c.series {
		for i, text := range s.labels {
			if text == "" {
				continue
			}
			x, y := max(u.middle(i)-(width(text)-1)/2, u.left), u.row(s.values[i])-1
			for y > len(u.titleRows) && !canvas.hasRoom(x, y, width(text)) {
				y--
			}
			canvas.text(x, y, text, Label, c.seriesHue(n))
		}
	}
}

func (c *Canvas) hasRoom(x, y, w int) bool {
	for i := x - 1; i <= x+w; i++ {
		if p := c.at(i, y); p.Role == Label || p.Role == Arrow && i >= x && i < x+w {
			return false
		}
	}
	return true
}

type xySideways struct {
	scale                 xyScale
	ticks                 []float64
	names                 [][]string
	inline                bool
	nameW, w, labelRoom   int
	rowY                  []int
	top, floor, rowsEach  int
	titleRows, valueTitle []string
}

func (s *xySideways) left() int { return s.nameW + 2 }

func (s *xySideways) at(v float64) float64 { return s.scale.share(v) * float64(s.w) }

func (s *xySideways) column(v float64) int {
	return s.left() + max(0, min(s.w-1, int(math.Ceil(s.at(v)-1e-9))-1))
}

func (c *xyChart) valueRoom() int {
	room := 0
	for _, series := range c.series {
		for _, v := range series.values {
			if c.showValues && !series.line {
				room = max(room, width(shortNumber(v))+1)
			}
		}
	}
	return room
}

func (c *xyChart) inlineLabelRoom(maxW int) (room int, fits bool) {
	labelled := 0
	for _, series := range c.series {
		if len(series.labels) == 0 {
			continue
		}
		labelled++
		for _, label := range series.labels {
			room = max(room, width(label)+2)
		}
	}
	return room, c.bars == 0 && labelled <= 1 && room <= maxW/3
}

func (c *xyChart) labelsAt(i int) (labels []int) {
	for n, series := range c.series {
		if i < len(series.labels) && series.labels[i] != "" {
			labels = append(labels, n)
		}
	}
	return labels
}

func (c *xyChart) laySideways(maxW int) *xySideways {
	s := &xySideways{rowsEach: max(c.bars, 1), names: make([][]string, c.count)}
	for _, name := range c.categories {
		s.nameW = max(s.nameW, widestLine(name))
	}
	s.nameW = min(s.nameW, max(maxW/3, 6))
	s.labelRoom = c.valueRoom()
	pointRoom, inline := c.inlineLabelRoom(maxW)
	if s.inline = inline; inline {
		s.labelRoom = max(s.labelRoom, pointRoom)
	}
	s.w = max(min(maxW-s.left()-max(s.labelRoom, 3), widestPlot-s.left()), 10)
	s.scale = c.scale(max(s.w/columnsPerXYTick, 2))
	s.ticks = s.scale.ticks()
	s.w = max(s.w-max(s.tickEnd(s.ticks[len(s.ticks)-1])-maxW, 0), 10)
	if c.xTitle != "" {
		s.titleRows = wrap(c.xTitle, maxW)
	}
	if c.yTitle != "" {
		s.valueTitle = wrap(c.yTitle, s.w)
	}
	s.top = len(s.titleRows)
	y := s.top
	for i, name := range c.categories {
		s.names[i] = wrap(name, s.nameW)
		if i > 0 && c.count <= 30 {
			y++
		}
		s.rowY = append(s.rowY, y)
		rows := s.rowsEach
		if !s.inline {
			rows += len(c.labelsAt(i))
		}
		y += max(rows, len(s.names[i]))
	}
	s.floor = y
	return s
}

func (c *xyChart) drawSideways(maxW int) (*Canvas, error) {
	s := c.laySideways(maxW)
	whole, canvas, err := newPage(c.title, c.keys(), c.sidewaysWidth(s, maxW), s.floor+2+len(s.valueTitle), maxW)
	if err != nil {
		return nil, err
	}
	for y, l := range s.titleRows {
		canvas.text(0, y, l, Muted, 0)
	}
	c.drawSidewaysAxis(canvas, s)
	c.drawSidewaysValues(canvas, s)
	for y, l := range s.valueTitle {
		canvas.center(s.left(), s.floor+2+y, s.w, l, Muted, 0)
	}
	return whole, nil
}

func (s *xySideways) tickAt(v float64) int { return s.nameW + 1 + int(math.Round(s.at(v))) }

func (s *xySideways) tickStart(v float64) int {
	return max(s.tickAt(v)-(len(shortNumber(v))-1)/2, 0)
}

func (s *xySideways) tickEnd(v float64) int { return s.tickStart(v) + len(shortNumber(v)) }

func (c *xyChart) sidewaysWidth(s *xySideways, maxW int) int {
	w := max(s.left()+s.w, s.tickEnd(s.ticks[len(s.ticks)-1]), maxWidth(s.titleRows))
	if c.valueRoom() > 0 {
		w = max(w, s.left()+s.w+s.labelRoom)
	}
	for i := range s.names {
		for _, n := range c.labelsAt(i) {
			x, _ := s.labelAt(c.series[n].values[i], i, 0)
			label := width(c.series[n].labels[i])
			w = max(w, s.left()+label, min(x+label, maxW))
		}
	}
	return w
}

func (s *xySideways) labelAt(v float64, category, row int) (x, y int) {
	if s.inline {
		return s.column(v) + 2, s.rowY[category]
	}
	return s.column(v), s.rowY[category] + s.rowsEach + row
}

func (c *xyChart) drawSidewaysAxis(canvas *Canvas, s *xySideways) {
	axis := s.nameW + 1
	for y := s.top; y < s.floor; y++ {
		canvas.put(axis, y, "│", Frame, 0)
	}
	canvas.put(axis, s.floor, "└", Frame, 0)
	for x := range s.w {
		canvas.put(s.left()+x, s.floor, "─", Frame, 0)
	}
	free := 0
	for _, t := range s.ticks {
		if x := s.tickAt(t); x > axis {
			canvas.put(x, s.floor, "┬", Frame, 0)
		}
		text, start := shortNumber(t), s.tickStart(t)
		if start >= free && s.tickEnd(t) <= canvas.W {
			canvas.text(start, s.floor+1, text, Muted, 0)
			free = start + len(text) + 1
		}
	}
	if base := s.scale.baseline(); base > s.scale.lo {
		for y := s.top; y < s.floor; y++ {
			canvas.put(axis+int(math.Round(s.at(base))), y, "┊", Frame, 0)
		}
	}
	for i, lines := range s.names {
		for row, l := range lines {
			canvas.text(s.nameW-width(l), s.rowY[i]+row, l, Text, 0)
		}
		canvas.put(axis, s.rowY[i], "┤", Frame, 0)
	}
}

func (c *xyChart) drawSidewaysValues(canvas *Canvas, s *xySideways) {
	base := s.scale.baseline()
	bar := 0
	for n, series := range c.series {
		if series.line {
			continue
		}
		for i, v := range series.values {
			y := s.rowY[i] + bar
			from, to := s.at(min(v, base)), s.at(max(v, base))
			if v != base {
				canvas.fillEighths(s.left(), y, min(from, float64(s.w)-0.125), to, Arrow, c.seriesHue(n))
			}
			if c.showValues {
				text := shortNumber(v)
				canvas.text(s.left()+s.w+s.labelRoom-width(text), y, text, Label, c.seriesHue(n))
			}
		}
		bar++
	}
	for n, series := range c.series {
		if !series.line {
			continue
		}
		for i, v := range series.values {
			x, y := s.column(v), s.rowY[i]
			for at := s.left(); at < x && canvas.isOpen(at, y); at++ {
				canvas.put(at, y, "┈", Frame, 0)
			}
			canvas.put(x, y, c.markOf(n), Arrow, c.seriesHue(n))
		}
	}
	for i := range s.names {
		for row, n := range c.labelsAt(i) {
			text := c.series[n].labels[i]
			x, y := s.labelAt(c.series[n].values[i], i, row)
			canvas.text(max(min(x, canvas.W-width(text)), s.left()), y, text, Label, c.seriesHue(n))
		}
	}
}
