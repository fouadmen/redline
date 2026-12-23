package diagram

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	maxTasks             = 1000
	maxDaysPushedPerTask = 10000
	maxDaysWalked        = 200000
	critHue              = 5

	minCellsBetweenGridLines  = 6
	minCellsBetweenAskedTicks = 2
	maxChartColumns           = 120
	rowsThatNeedASecondAxis   = 24
)

const errWaits = chartError("these tasks wait for each other")

type progress uint8

const (
	unsolved progress = iota
	solving
	solved
)

type ganttTask struct {
	name, id                            string
	section                             int
	done, active, crit, milestone, vert bool
	startText, endText                  string
	from, to, barEnd                    time.Time
	startProgress, endProgress          progress
}

type gantt struct {
	title, format, axisFormat    string
	tickInterval                 interval
	weekStart, weekendStart      time.Weekday
	inclusive, topAxis           bool
	excludeLines, includeLines   []string
	sections                     []string
	tasks                        []ganttTask
	ids                          map[string]int
	excludedWeekdays             uint8
	excludedDates, includedDates map[int64]bool
	daysWalked                   int
}

var ganttKeywords = []string{"title", "section", "dateformat", "axisformat", "tickinterval", "includes", "excludes",
	"inclusiveenddates", "weekday", "weekend", "topaxis", "todaymarker", "click"}

func weekdayNamed(s string) (time.Weekday, bool) {
	for d := time.Sunday; d <= time.Saturday; d++ {
		if strings.EqualFold(s, d.String()) {
			return d, true
		}
	}
	return 0, false
}

func readTickInterval(s string) (iv interval) {
	n, unit, ok := leadingDigits(s, 1, 9)
	if !ok || s[0] == '0' {
		return iv
	}
	for u, name := range []string{"millisecond", "second", "minute", "hour", "day", "week", "month"} {
		if unit == name {
			return interval{timeUnit(u), n}
		}
	}
	return iv
}

func parseGantt(src string) (*gantt, error) {
	front, lines, err := frontMatterAndLines(src)
	if err != nil {
		return nil, err
	}
	g := &gantt{title: frontTitle(front), format: "YYYY-MM-DD", weekStart: time.Sunday, weekendStart: time.Saturday, ids: map[string]int{}}
	if len(lines) == 0 || strings.TrimRight(lines[0].text, ";:") != "gantt" {
		return nil, errors.New("a gantt chart starts with a line that says gantt")
	}
	section, unnamed := -1, 0
	for i := 1; i < len(lines); i++ {
		if last, found, err := skipAccessible(lines, i); err != nil {
			return nil, err
		} else if found {
			i = last
			continue
		}
		l := lines[i].text
		word, rest := firstWord(l)
		value, _, _ := strings.Cut(rest, "#")
		value, _, _ = strings.Cut(value, ";")
		value = strings.TrimSpace(value)
		switch statement := keywordIn(word, ganttKeywords); statement {
		case "title":
			g.title = chartLabel(rest)
		case "section":
			g.sections = append(g.sections, chartLabel(rest))
			section = len(g.sections) - 1
		case "dateformat":
			g.format = value
		case "axisformat":
			g.axisFormat = value
		case "tickinterval":
			g.tickInterval = readTickInterval(value)
		case "includes":
			g.includeLines = append(g.includeLines, value)
		case "excludes":
			g.excludeLines = append(g.excludeLines, value)
		case "inclusiveenddates":
			g.inclusive = true
		case "weekday", "weekend":
			d, ok := weekdayNamed(value)
			switch {
			case !ok || statement == "weekend" && d != time.Friday && d != time.Saturday:
				return nil, cantRead(l)
			case statement == "weekday":
				g.weekStart = d
			default:
				g.weekendStart = d
			}
		case "topaxis":
			g.topAxis = true
		case "todaymarker", "click":
			continue
		default:
			name, data, ok := strings.Cut(l, ":")
			t := ganttTask{name: chartLabel(name), section: section}
			if !ok || t.name == "" {
				return nil, cantRead(l)
			}
			if err := t.readData(data); err != nil {
				return nil, fmt.Errorf("%w: %.60q", err, l)
			}
			if t.id == "" {
				unnamed++
				t.id = "task" + strconv.Itoa(unnamed)
			}
			g.ids[t.id] = len(g.tasks)
			if g.tasks = append(g.tasks, t); len(g.tasks) > maxTasks || len(g.sections) > maxTasks {
				return nil, errTooBig
			}
		}
	}
	if len(g.tasks) == 0 {
		return nil, errors.New("this chart has no tasks")
	}
	return g, nil
}

func (t *ganttTask) flagFor(tag string) *bool {
	switch tag {
	case "done":
		return &t.done
	case "active":
		return &t.active
	case "crit":
		return &t.crit
	case "milestone":
		return &t.milestone
	case "vert":
		return &t.vert
	}
	return nil
}

func (t *ganttTask) readData(data string) error {
	data, _, _ = strings.Cut(data, "#")
	data, _, _ = strings.Cut(data, ";")
	var fields [3]string
	n := 0
	for f := range strings.SplitSeq(data, ",") {
		f = strings.TrimSpace(f)
		if flag := t.flagFor(f); flag != nil && n == 0 {
			*flag = true
			continue
		}
		if n == len(fields) {
			return errors.New("a task takes an id, a start and an end")
		}
		fields[n] = f
		n++
	}
	switch n {
	case 1:
		t.endText = fields[0]
	case 2:
		t.startText, t.endText = fields[0], fields[1]
	case 3:
		t.id, t.startText, t.endText = fields[0], fields[1], fields[2]
	}
	if t.endText == "" {
		return errors.New("this task has no end")
	}
	return nil
}

func (g *gantt) date(s string) (time.Time, bool) {
	if t, ok := readDate(s, g.format); ok {
		return t, true
	}
	return readISO(s)
}

func dayNumber(t time.Time) int64 {
	s := t.Unix()
	if s < 0 {
		s -= 86399
	}
	return s / 86400
}

func separatesDays(r rune) bool { return r == ' ' || r == '\t' || r == ',' }

func (g *gantt) addDate(set *map[int64]bool, s string) error {
	d, ok := g.date(s)
	if !ok {
		return fmt.Errorf("can't tell which day %.60q is", s)
	}
	if *set == nil {
		*set = map[int64]bool{}
	}
	(*set)[dayNumber(d)] = true
	return nil
}

func (g *gantt) readDaysOff() error {
	for _, line := range g.excludeLines {
		for w := range strings.FieldsFuncSeq(line, separatesDays) {
			if strings.EqualFold(w, "weekends") {
				g.excludedWeekdays |= 1<<g.weekendStart | 1<<((g.weekendStart+1)%7)
			} else if d, ok := weekdayNamed(w); ok {
				g.excludedWeekdays |= 1 << d
			} else if err := g.addDate(&g.excludedDates, w); err != nil {
				return err
			}
		}
	}
	for _, line := range g.includeLines {
		for w := range strings.FieldsFuncSeq(line, separatesDays) {
			if err := g.addDate(&g.includedDates, w); err != nil {
				return err
			}
		}
	}
	return nil
}

func (g *gantt) schedule() error {
	if err := g.readDaysOff(); err != nil {
		return err
	}
	for i := range g.tasks {
		if _, err := g.endOf(i); err != nil {
			return err
		}
	}
	return nil
}

func (g *gantt) isDayOff(t time.Time) bool {
	d := dayNumber(t)
	return !g.includedDates[d] && (g.excludedWeekdays&(1<<t.Weekday()) != 0 || g.excludedDates[d])
}

func (g *gantt) latestOrEarliest(ids string, timeOf func(int) (time.Time, error), latest bool) (time.Time, error) {
	var out time.Time
	first := true
	for id := range strings.FieldsSeq(ids) {
		i, ok := g.ids[id]
		if !ok {
			return out, fmt.Errorf("no task is called %.60q", id)
		}
		t, err := timeOf(i)
		if err != nil {
			return out, err
		}
		if first || latest && t.After(out) || !latest && t.Before(out) {
			out, first = t, false
		}
	}
	return out, nil
}

func (g *gantt) startOf(i int) (time.Time, error) {
	t := &g.tasks[i]
	switch t.startProgress {
	case solving:
		return t.from, errWaits
	case solved:
		return t.from, nil
	}
	t.startProgress = solving
	var err error
	verb, ids := firstWord(t.startText)
	switch {
	case t.startText == "" && i == 0:
		err = fmt.Errorf("%.60q has no start date", t.name)
	case t.startText == "":
		t.from, err = g.endOf(i - 1)
	case verb == "after" && ids != "":
		t.from, err = g.latestOrEarliest(ids, g.endOf, true)
	default:
		var ok bool
		if t.from, ok = g.date(t.startText); !ok {
			err = fmt.Errorf("%.60q is not a date written as %.60s", t.startText, g.format)
		}
	}
	t.startProgress = solved
	return t.from, err
}

func (g *gantt) writtenEnd(t *ganttTask) (end time.Time, fixed bool, err error) {
	if verb, ids := firstWord(t.endText); verb == "until" && ids != "" {
		end, err = g.latestOrEarliest(ids, g.startOf, false)
		return end, false, err
	}
	if d, ok := readDate(t.endText, g.format); ok {
		_, fixed = readDate(t.endText, "YYYY-MM-DD")
		if g.inclusive {
			d = d.AddDate(0, 0, 1)
		}
		return d, fixed, nil
	}
	end, ok := addLength(t.from, t.endText)
	if !ok {
		err = fmt.Errorf("can't read the end or length %.60q", t.endText)
	}
	return end, false, err
}

func (g *gantt) endOf(i int) (time.Time, error) {
	t := &g.tasks[i]
	switch t.endProgress {
	case solving:
		return t.to, errWaits
	case solved:
		return t.to, nil
	}
	t.endProgress = solving
	if _, err := g.startOf(i); err != nil {
		return t.to, err
	}
	end, fixed, err := g.writtenEnd(t)
	if err != nil {
		return t.to, err
	}
	if end.Before(t.from) {
		return t.to, fmt.Errorf("%.60q ends before it starts", t.name)
	}
	t.to, t.barEnd = end, end
	if len(g.excludeLines) > 0 && !fixed {
		if err := g.pushEndPastDaysOff(t); err != nil {
			return t.to, err
		}
	}
	t.endProgress = solved
	return t.to, nil
}

func (g *gantt) pushEndPastDaysOff(t *ganttTask) error {
	off, pushed := false, 0
	for d := t.from.AddDate(0, 0, 1); !d.After(t.to); d = d.AddDate(0, 0, 1) {
		if g.daysWalked++; g.daysWalked > maxDaysWalked {
			return errTooBig
		}
		if !off {
			t.barEnd = t.to
		}
		if off = g.isDayOff(d); off {
			t.to = t.to.AddDate(0, 0, 1)
			if pushed++; pushed > maxDaysPushedPerTask || !inRange(t.to) {
				return fmt.Errorf("excludes leaves %.60q no days to work", t.name)
			}
		}
	}
	return nil
}

func drawGantt(src string, maxW int) (*Canvas, error) {
	g, err := parseGantt(src)
	if err != nil {
		return nil, err
	}
	if err := g.schedule(); err != nil {
		return nil, err
	}
	return g.draw(maxW)
}

func (t *ganttTask) markTime() time.Time {
	if t.milestone {
		return time.UnixMilli((t.from.UnixMilli() + t.to.UnixMilli()) / 2).UTC()
	}
	return t.from
}

type ganttAxis struct {
	lo, hi     time.Time
	w          int
	step       interval
	labelEvery int
	ticks      []time.Time
	hasDate    bool
	hasYear    bool
}

func (a *ganttAxis) cellAt(t time.Time) float64 {
	return float64(t.UnixMilli()-a.lo.UnixMilli()) / float64(a.hi.UnixMilli()-a.lo.UnixMilli()) * float64(a.w)
}

func (a *ganttAxis) columnAt(t time.Time) int { return int(a.cellAt(t) + 1e-9) }

func (g *gantt) timeSpan(hasDate bool) (lo, hi time.Time) {
	for i := range g.tasks {
		t := &g.tasks[i]
		end := t.barEnd
		if t.milestone || t.vert {
			end = t.markTime()
		}
		if i == 0 || t.from.Before(lo) {
			lo = t.from
		}
		if i == 0 || end.After(hi) {
			hi = end
		}
	}
	switch {
	case hi.After(lo):
		return lo, hi
	case hasDate:
		return lo, lo.AddDate(0, 0, 1)
	}
	return lo, lo.Add(time.Minute)
}

func (g *gantt) greatestCommonMillis(lo, hi time.Time) int64 {
	common := hi.UnixMilli() - lo.UnixMilli()
	for i := range g.tasks {
		for _, t := range [2]time.Time{g.tasks[i].from, g.tasks[i].barEnd} {
			for rest := t.UnixMilli() - lo.UnixMilli(); rest != 0; {
				common, rest = rest, common%rest
			}
		}
	}
	return max(common, -common, 1)
}

func widthOfEqualParts(w, parts int) int {
	if parts <= w && w/parts*parts*3 >= w*2 {
		return w / parts * parts
	}
	return w
}

func (a *ganttAxis) suits(step interval, wholeDays bool) bool {
	if step.unit >= day {
		return a.hasDate
	}
	return !a.hasDate || !wholeDays
}

func (g *gantt) axisFor(room int) (*ganttAxis, error) {
	a := &ganttAxis{hasDate: strings.ContainsAny(g.format, "YDMXxQ"), hasYear: strings.ContainsAny(g.format, "YXx"), labelEvery: 1}
	a.lo, a.hi = g.timeSpan(a.hasDate)
	total := a.hi.UnixMilli() - a.lo.UnixMilli()
	common := g.greatestCommonMillis(a.lo, a.hi)
	askedLabelWidth := 0
	if g.axisFormat != "" {
		askedLabelWidth = width(d3Format(g.axisFormat, a.hi))
	}
	cellsPerTick := func(step interval) float64 { return step.millis() / float64(total) * float64(a.w) }
	try := func(step interval) (roomy bool) {
		labelWidth := askedLabelWidth
		if g.axisFormat == "" {
			labelWidth = len(step.tickLayout())
		}
		a.step = step
		a.w = widthOfEqualParts(max(min(room-max(labelWidth, 1), maxChartColumns), 10), int(total/common))
		a.labelEvery = max(int(math.Ceil(float64(labelWidth+1)/cellsPerTick(step))), 1)
		return cellsPerTick(step) >= float64(max(labelWidth+1, minCellsBetweenGridLines))
	}
	asked := g.tickInterval.n > 0
	chosen := asked && (try(g.tickInterval) || cellsPerTick(g.tickInterval) >= minCellsBetweenAskedTicks)
	for _, step := range autoIntervals {
		if chosen {
			break
		}
		if a.suits(step, common%86400e3 == 0) {
			chosen = try(step)
		}
	}
	if !chosen && float64(total)/a.step.millis() > float64(a.w) {
		return nil, errors.New("these clock times span too many days")
	}
	weekStart := time.Monday
	if asked {
		weekStart = g.weekStart
	}
	a.ticks = a.step.ticks(a.lo, a.hi, weekStart, a.w+1)
	return a, nil
}

type ganttRow struct {
	task  *ganttTask
	lines []string
	hue   int8
	y     int
}

func sectionHue(i int) int8 {
	if i < 0 {
		return 1
	}
	return [...]int8{1, 2, 3, 4, 6}[i%5]
}

func (g *gantt) rows(labelW, indent int) (out []ganttRow, height int) {
	out = make([]ganttRow, 0, len(g.tasks)+len(g.sections))
	section := -1
	for i := range g.tasks {
		t := &g.tasks[i]
		if t.vert {
			continue
		}
		if t.section != section {
			section = t.section
			if len(out) > 0 {
				height++
			}
			lines := wrap(g.sections[section], labelW)
			out = append(out, ganttRow{lines: lines, hue: sectionHue(section), y: height})
			height += len(lines)
		}
		lines := wrap(t.name, labelW-indent)
		out = append(out, ganttRow{task: t, lines: lines, hue: sectionHue(section), y: height})
		height += len(lines)
	}
	return out, height
}

type placedText struct {
	x, y int
	text string
	role Role
	hue  int8
}

type ganttLayout struct {
	axis                 *ganttAxis
	rows                 []ganttRow
	texts                []placedText
	verts                []*ganttTask
	shaded               []bool
	indent, left, limit  int
	head, body, foot     int
	rowsOfVerticalLabels int
}

func (g *gantt) layout(maxW int) (*ganttLayout, error) {
	l := &ganttLayout{head: 2, limit: maxW}
	if len(g.sections) > 0 {
		l.indent = 2
	}
	labelW, gap := 4, 2
	for _, s := range g.sections {
		labelW = max(labelW, widestLine(s))
	}
	for i := range g.tasks {
		if t := &g.tasks[i]; !t.vert {
			labelW = max(labelW, widestLine(t.name)+l.indent)
			if t.crit {
				gap = 3
			}
		}
	}
	labelW = min(labelW, max(maxW*2/5, 10), 44)
	l.left = labelW + gap
	var err error
	if l.axis, err = g.axisFor(maxW - l.left); err != nil {
		return nil, err
	}
	l.rows, l.body = g.rows(labelW, l.indent)
	l.texts = make([]placedText, 0, 2*len(l.axis.ticks)+4)
	if g.axisFormat == "" {
		l.placeDatesAbove()
	}
	if g.topAxis || l.body > rowsThatNeedASecondAxis {
		l.foot = 2
	}
	l.placeTickLabels(g.axisFormat)
	l.placeVerticalLabels(g)
	l.shaded = g.shadedColumns(l.axis)
	return l, nil
}

func (l *ganttLayout) placeDatesAbove() {
	a := l.axis
	span, long, short := a.step.surroundingSpan(a.hasDate, a.hasYear)
	if long == "" {
		return
	}
	l.head = 3
	starts := span.ticks(a.lo, a.hi, time.Monday, a.w)
	if len(starts) == 0 || starts[0].After(a.lo) {
		starts = slices.Insert(starts, 0, a.lo)
	}
	free := 0
	for i, t := range starts {
		x, text := l.left+a.columnAt(t), t.Format(long)
		next := l.left + a.w
		if i+1 < len(starts) {
			next = l.left + a.columnAt(starts[i+1])
		}
		if i == 0 && x+width(text) >= next {
			if text = t.Format(short); x+width(text) >= next && len(starts) > 1 {
				continue
			}
		}
		if x >= free && x+width(text) <= l.limit {
			l.texts = append(l.texts, placedText{x, 0, text, FrameTitle, 0})
			free = x + width(text) + 1
		}
	}
}

func (l *ganttLayout) placeTickLabels(axisFormat string) {
	a := l.axis
	free := 0
	for i, t := range a.ticks {
		x := l.left + a.columnAt(t)
		if i%a.labelEvery != 0 || x < free {
			continue
		}
		var text string
		if axisFormat != "" {
			text = d3Format(axisFormat, t)
		} else {
			text = t.Format(a.step.tickLayout())
		}
		free = x + width(text) + 1
		l.texts = append(l.texts, placedText{x, l.head - 2, text, Muted, 0})
		if l.foot > 0 {
			l.texts = append(l.texts, placedText{x, l.head + l.body + 1, text, Muted, 0})
		}
	}
}

func (l *ganttLayout) placeVerticalLabels(g *gantt) {
	for i := range g.tasks {
		if g.tasks[i].vert {
			l.verts = append(l.verts, &g.tasks[i])
		}
	}
	slices.SortStableFunc(l.verts, func(a, b *ganttTask) int { return a.from.Compare(b.from) })
	var filledTo []int
	for _, t := range l.verts {
		x := l.left + l.columnInside(t.from)
		name := strings.ReplaceAll(t.name, "\n", " ")
		text, at := "▲ "+name, x
		if at+width(text) > l.left+l.axis.w {
			text = name + " ▲"
			at = max(x+1-width(text), 0)
		}
		lines := wrap(text, l.limit)
		wide := maxWidth(lines)
		at = max(min(at, l.limit-wide), 0)
		row := 0
		for !rowsFreeFrom(filledTo, row, len(lines), at) {
			row++
		}
		for i, line := range lines {
			for row+i >= len(filledTo) {
				filledTo = append(filledTo, 0)
			}
			filledTo[row+i] = at + wide + 1
			l.texts = append(l.texts, placedText{at, l.head + l.body + l.foot + row + i, line, Label, 4})
		}
	}
	l.rowsOfVerticalLabels = len(filledTo)
}

func rowsFreeFrom(filledTo []int, row, rows, column int) bool {
	for i := row; i < min(row+rows, len(filledTo)); i++ {
		if filledTo[i] > column {
			return false
		}
	}
	return true
}

func (l *ganttLayout) columnInside(t time.Time) int { return min(l.axis.columnAt(t), l.axis.w-1) }

func (g *gantt) shadedColumns(a *ganttAxis) (shaded []bool) {
	if len(g.excludeLines) == 0 || a.cellAt(a.lo.AddDate(0, 0, 1)) < 1 {
		return nil
	}
	span := a.hi.UnixMilli() - a.lo.UnixMilli()
	for x := range a.w {
		middle := time.UnixMilli(a.lo.UnixMilli() + span*int64(2*x+1)/int64(2*a.w)).UTC()
		if g.isDayOff(middle) {
			if shaded == nil {
				shaded = make([]bool, a.w)
			}
			shaded[x] = true
		}
	}
	return shaded
}

func (l *ganttLayout) size() (w, h int) {
	a := l.axis
	w = l.left + a.w
	if n := len(a.ticks); n > 0 && a.columnAt(a.ticks[n-1]) >= a.w {
		w++
	}
	for _, t := range l.texts {
		w = max(w, t.x+width(t.text))
	}
	return w, l.head + l.body + l.foot + l.rowsOfVerticalLabels
}

func (l *ganttLayout) drawRule(c *Canvas, row int, tick string) {
	for x := range l.axis.w {
		c.put(l.left+x, row, "─", Frame, 0)
	}
	for _, t := range l.axis.ticks {
		c.put(l.left+l.axis.columnAt(t), row, tick, Frame, 0)
	}
}

func (l *ganttLayout) drawGrid(c *Canvas) {
	a := l.axis
	for row := l.head; row < l.head+l.body; row++ {
		for x, off := range l.shaded {
			if off {
				c.put(l.left+x, row, "░", Frame, 0)
			}
		}
		for i, t := range a.ticks {
			if x := a.columnAt(t); x < a.w && i%a.labelEvery == 0 {
				c.put(l.left+x, row, "┊", Frame, 0)
			}
		}
		for _, t := range l.verts {
			c.put(l.left+l.columnInside(t.from), row, "│", Arrow, 4)
		}
	}
}

func (g *gantt) draw(maxW int) (*Canvas, error) {
	l, err := g.layout(maxW)
	if err != nil {
		return nil, err
	}
	w, h := l.size()
	whole, c, err := newPage(g.title, g.legendKeys(l.shaded != nil), w, h, maxW)
	if err != nil {
		return nil, err
	}
	for _, t := range l.texts {
		c.text(t.x, t.y, t.text, t.role, t.hue)
	}
	l.drawRule(c, l.head-1, "┬")
	if l.foot > 0 {
		l.drawRule(c, l.head+l.body, "┴")
	}
	l.drawGrid(c)
	for _, r := range l.rows {
		l.drawRow(c, r)
	}
	return whole, nil
}

func (l *ganttLayout) drawRow(c *Canvas, r ganttRow) {
	y, t := l.head+r.y, r.task
	if t == nil {
		for i, line := range r.lines {
			c.text(0, y+i, line, Strong, r.hue)
		}
		return
	}
	role := Text
	if t.done {
		role = Muted
	}
	for i, line := range r.lines {
		c.text(l.indent, y+i, line, role, 0)
	}
	hue := r.hue
	if t.crit {
		hue = critHue
		c.put(l.left-2, y, "!", Arrow, critHue)
	}
	switch {
	case t.milestone:
		if t.done && !t.crit {
			hue = 0
		}
		c.put(l.left+l.columnInside(t.markTime()), y, "◆", Arrow, hue)
	case t.done:
		if t.crit {
			l.shadeBar(c, y, t, "▒", Line, hue)
		} else {
			l.shadeBar(c, y, t, "▒", Muted, 0)
		}
	case t.active:
		l.shadeBar(c, y, t, "▓", Arrow, hue)
	default:
		c.fillEighths(l.left, y, min(l.axis.cellAt(t.from), float64(l.axis.w)-0.125), l.axis.cellAt(t.barEnd), Arrow, hue)
	}
}

func (l *ganttLayout) shadeBar(c *Canvas, y int, t *ganttTask, glyph string, role Role, hue int8) {
	from := min(int(math.Round(l.axis.cellAt(t.from))), l.axis.w-1)
	to := max(int(math.Round(l.axis.cellAt(t.barEnd))), from+1)
	for x := from; x < to; x++ {
		c.put(l.left+x, y, glyph, role, hue)
	}
}

func (g *gantt) legendKeys(shaded bool) []key {
	var planned, active, done, crit, milestone bool
	for i := range g.tasks {
		switch t := &g.tasks[i]; {
		case t.vert:
		case t.milestone:
			milestone, crit = true, crit || t.crit
		default:
			planned = planned || !t.crit && !t.done && !t.active
			active = active || t.active && !t.done
			done, crit = done || t.done, crit || t.crit
		}
	}
	keys := make([]key, 0, 6)
	add := func(used bool, k key) {
		if used {
			keys = append(keys, k)
		}
	}
	marked := active || done || crit || milestone
	add(marked && planned, key{"█", 1, "planned"})
	add(active, key{"▓", 1, "active"})
	add(done, key{"▒", 0, "done"})
	add(crit, key{"!", critHue, "critical"})
	add(milestone, key{"◆", 1, "milestone"})
	add(shaded, key{"░", 0, "days off"})
	return keys
}
