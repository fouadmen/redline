package diagram

import (
	"errors"
	"strings"
)

const (
	maxTimelineEntries    = 1000
	widestTimelineStep    = 30
	narrowTimelineStep    = 12
	mostRowsAcrossAnEvent = 5
	headingRule           = "──"
)

type timelinePeriod struct {
	name    string
	events  []string
	section int
}

type timeline struct {
	title    string
	topDown  bool
	oneColor bool
	sections []string
	periods  []timelinePeriod
	events   int
}

func parseTimeline(src string) (*timeline, error) {
	front, lines, err := frontMatterAndLines(src)
	if err != nil {
		return nil, err
	}
	t := &timeline{title: frontTitle(front), oneColor: frontValue(front, "disableMulticolor") == "true"}
	if len(lines) == 0 {
		return nil, errors.New("this timeline is empty")
	}
	switch header, direction := firstWord(lines[0].text); {
	case header != "timeline":
		return nil, cantRead(lines[0].text)
	case strings.EqualFold(direction, "TD"):
		t.topDown = true
	case direction != "" && !strings.EqualFold(direction, "LR"):
		return nil, cantRead(lines[0].text)
	}
	section := -1
	for i := 1; i < len(lines); i++ {
		if last, found, err := skipAccessible(lines, i); err != nil {
			return nil, err
		} else if found {
			i = last
			continue
		}
		l := lines[i].text
		word, rest := firstWord(l)
		switch {
		case strings.EqualFold(word, "title") && rest != "":
			t.title = chartLabel(rest)
		case strings.EqualFold(word, "section") && rest != "":
			if strings.Contains(rest, ":") {
				return nil, errors.New("a section name can't hold a colon")
			}
			t.sections = append(t.sections, chartLabel(rest))
			section = len(t.sections) - 1
		default:
			if err := t.readPeriod(l, section); err != nil {
				return nil, err
			}
		}
		if len(t.periods)+len(t.sections)+t.events > maxTimelineEntries {
			return nil, errTooBig
		}
	}
	if len(t.periods) == 0 {
		return nil, errors.New("this timeline has no time periods")
	}
	return t, nil
}

func commentStart(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] != '#' {
			continue
		}
		j := i + 1
		for j < len(s) && isWord(rune(s[j])) {
			j++
		}
		if j == i+1 || j == len(s) || s[j] != ';' {
			return i
		}
		i = j
	}
	return len(s)
}

func nextEventColon(s string) int {
	for i := 2; i+1 < len(s); i++ {
		if s[i] == ':' && (s[i+1] == ' ' || s[i+1] == '\t') {
			return i
		}
	}
	return len(s)
}

func (t *timeline) readPeriod(l string, section int) error {
	colon := strings.IndexByte(l, ':')
	if colon < 0 {
		colon = len(l)
	}
	events := l[colon:]
	if comment := commentStart(l[:colon]); comment < colon {
		colon, events = comment, ""
	}
	if name := chartLabel(l[:colon]); name != "" {
		t.periods = append(t.periods, timelinePeriod{name: name, section: section})
	}
	if events != "" && len(t.periods) == 0 {
		return errors.New("an event needs a time period before it")
	}
	for events != "" {
		if len(events) < 2 || events[1] != ' ' && events[1] != '\t' {
			return errors.New("an event needs a space after its colon")
		}
		end := nextEventColon(events)
		p := &t.periods[len(t.periods)-1]
		p.events = append(p.events, chartLabel(events[2:end]))
		t.events++
		events = events[end:]
	}
	return nil
}

func (t *timeline) hue(period int) int8 {
	switch {
	case t.oneColor:
		return 1
	case len(t.sections) > 0:
		return hueAt(max(t.periods[period].section, 0))
	}
	return hueAt(period)
}

func drawTimeline(src string, maxW int) (*Canvas, error) {
	t, err := parseTimeline(src)
	if err != nil {
		return nil, err
	}
	if !t.topDown {
		for widest := widestTimelineStep; widest >= narrowTimelineStep; widest -= 2 {
			if across, fits := t.layAcross(widest, maxW); fits {
				return t.drawAcross(across, maxW)
			}
		}
	}
	return t.drawDown(maxW)
}

type timelineColumn struct {
	x, w   int
	name   []string
	events [][]string
	spaced bool
}

func (c *timelineColumn) eventRows() int {
	rows := 0
	for _, e := range c.events {
		rows += len(e)
	}
	if c.spaced {
		rows += len(c.events) - 1
	}
	return rows
}

type timelineBand struct {
	x, w int
	name []string
	hue  int8
}

type timelineAcross struct {
	columns                []timelineColumn
	bands                  []timelineBand
	w                      int
	bandRows, nameRows     int
	eventRows, maxTextRows int
}

func (t *timeline) layAcross(widest, maxW int) (*timelineAcross, bool) {
	a := &timelineAcross{columns: make([]timelineColumn, len(t.periods))}
	x := 0
	for i, p := range t.periods {
		natural, word := widestLine(p.name), longestWord(p.name)
		for _, e := range p.events {
			natural, word = max(natural, widestLine(e)), max(word, longestWord(e))
		}
		w := max(min(natural, widest), 5)
		if word > w {
			return nil, false
		}
		a.columns[i] = timelineColumn{x: x, w: w}
		x += w + 2
	}
	a.w = x
	if a.w > maxW {
		return nil, false
	}
	for i, p := range t.periods {
		c := &a.columns[i]
		c.name = wrap(p.name, c.w)
		a.nameRows = max(a.nameRows, len(c.name))
		c.events = make([][]string, len(p.events))
		for j, e := range p.events {
			c.events[j] = wrap(e, c.w)
			c.spaced = c.spaced || len(c.events[j]) > 1
			a.maxTextRows = max(a.maxTextRows, len(c.events[j]))
		}
		a.eventRows = max(a.eventRows, c.eventRows())
	}
	if a.maxTextRows > mostRowsAcrossAnEvent || !t.layBands(a) {
		return nil, false
	}
	return a, true
}

func (t *timeline) layBands(a *timelineAcross) bool {
	for i := 0; i < len(t.periods); {
		section, first := t.periods[i].section, a.columns[i].x
		j := i
		for j+1 < len(t.periods) && t.periods[j+1].section == section {
			j++
		}
		if section >= 0 {
			w := a.columns[j].x + a.columns[j].w - first
			name := t.sections[section]
			if longestWord(name) > w-4 {
				return false
			}
			band := timelineBand{x: first, w: w, name: wrap(name, w-4), hue: t.hue(i)}
			a.bandRows = max(a.bandRows, len(band.name))
			a.bands = append(a.bands, band)
		}
		i = j + 1
	}
	return true
}

func (t *timeline) drawAcross(a *timelineAcross, maxW int) (*Canvas, error) {
	axis := a.bandRows + a.nameRows
	h := axis + 1
	if a.eventRows > 0 {
		h += a.eventRows + 1
	}
	whole, c, err := newPage(t.title, nil, a.w, h, maxW)
	if err != nil {
		return nil, err
	}
	for _, b := range a.bands {
		for x := range b.w {
			c.put(b.x+x, 0, "─", Border, b.hue)
		}
		for i, l := range b.name {
			c.center(b.x, i, b.w, " "+l+" ", Strong, b.hue)
		}
	}
	for i, col := range a.columns {
		hue, mid := t.hue(i), col.x+(col.w-1)/2
		for y, l := range col.name {
			c.center(col.x, axis-len(col.name)+y, col.w, l, Strong, hue)
		}
		for x := col.x; x < col.x+col.w+2 && x < a.w-1; x++ {
			c.put(x, axis, "━", Line, hue)
		}
		c.put(mid, axis, "●", Arrow, hue)
		if len(col.events) > 0 {
			c.put(mid, axis+1, "│", Line, hue)
		}
		y := axis + 2
		for _, e := range col.events {
			for _, l := range e {
				c.center(col.x, y, col.w, l, Text, 0)
				y++
			}
			if col.spaced {
				y++
			}
		}
	}
	c.put(a.w-1, axis, "▶", Arrow, t.hue(len(t.periods)-1))
	return whole, nil
}

type timelineEntry struct {
	heading []string
	name    []string
	events  [][]string
	spaced  bool
	hue     int8
}

func (e *timelineEntry) rows() int {
	rows := 0
	for _, event := range e.events {
		rows += len(event)
	}
	if e.spaced {
		rows += len(e.events) - 1
	}
	return max(rows, len(e.name))
}

func ruled(heading []string) []string {
	lines := make([]string, len(heading))
	lines[0] = headingRule + " " + heading[0] + " " + headingRule
	for i := 1; i < len(heading); i++ {
		lines[i] = "   " + heading[i]
	}
	return lines
}

func (t *timeline) drawDown(maxW int) (*Canvas, error) {
	nameW := 4
	for _, p := range t.periods {
		nameW = max(nameW, widestLine(p.name))
	}
	nameW = min(nameW, max(maxW/3, 8))
	eventW := max(min(maxW-nameW-4, 80), 8)
	entries := make([]timelineEntry, len(t.periods))
	section, w, h := -1, 0, 0
	for i, p := range t.periods {
		e := &entries[i]
		e.name, e.hue = wrap(p.name, nameW), t.hue(i)
		if p.section != section {
			section = p.section
			e.heading = ruled(wrap(t.sections[section], maxW-6))
			w = max(w, maxWidth(e.heading))
			h += len(e.heading) + 1
		}
		e.events = make([][]string, len(p.events))
		for j, event := range p.events {
			e.events[j] = wrap(event, eventW)
			e.spaced = e.spaced || len(e.events[j]) > 1
			w = max(w, nameW+4+maxWidth(e.events[j]))
		}
		w = max(w, nameW+2)
		h += e.rows() + 1
	}
	whole, c, err := newPage(t.title, nil, w, h-1, maxW)
	if err != nil {
		return nil, err
	}
	spine := nameW + 1
	y := 0
	for i := range entries {
		e := &entries[i]
		if e.heading != nil {
			for _, l := range e.heading {
				c.text(0, y, l, Strong, e.hue)
				y++
			}
			y++
		}
		for row, l := range e.name {
			c.text(nameW-width(l), y+row, l, Strong, e.hue)
		}
		c.put(spine, y, "●", Arrow, e.hue)
		linked := i+1 < len(entries) && entries[i+1].heading == nil
		rows := e.rows()
		for row := 1; row < rows || linked && row == rows; row++ {
			c.put(spine, y+row, "│", Line, e.hue)
		}
		at := y
		for _, event := range e.events {
			for _, l := range event {
				c.text(spine+3, at, l, Text, 0)
				at++
			}
			if e.spaced {
				at++
			}
		}
		y += rows + 1
	}
	return whole, nil
}
