package diagram

import (
	"errors"
	"math"
	"slices"
	"strings"
)

const (
	bestScore         = 5
	maxJourneyEntries = 1000
	journeyGaps       = 5
)

type journeyTask struct {
	name    string
	score   float64
	actors  []string
	section int
}

type journey struct {
	title    string
	sections []string
	tasks    []journeyTask
	actors   []string
}

func parseJourney(src string) (*journey, error) {
	front, lines, err := frontMatterAndLines(src)
	if err != nil {
		return nil, err
	}
	j := &journey{title: frontTitle(front)}
	if len(lines) == 0 || strings.TrimRight(lines[0].text, ";:") != "journey" {
		return nil, errors.New("a journey starts with a line that says journey")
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
		if strings.EqualFold(word, "title") && rest != "" {
			j.title = chartLabel(rest)
			continue
		}
		for _, statement := range splitOutside(l[:commentStart(l)], ';') {
			if err := j.read(strings.TrimSpace(statement), &section); err != nil {
				return nil, err
			}
		}
		if len(j.tasks)+len(j.sections) > maxJourneyEntries {
			return nil, errTooBig
		}
	}
	if len(j.tasks) == 0 {
		return nil, errors.New("this journey has no tasks")
	}
	slices.Sort(j.actors)
	j.actors = slices.Compact(j.actors)
	return j, nil
}

func (j *journey) read(statement string, section *int) error {
	if statement == "" {
		return nil
	}
	if word, rest := firstWord(statement); strings.EqualFold(word, "section") && rest != "" {
		j.sections = append(j.sections, chartLabel(rest))
		*section = len(j.sections) - 1
		return nil
	}
	name, data, ok := strings.Cut(statement, ":")
	score, who, _ := strings.Cut(data, ":")
	t := journeyTask{name: chartLabel(name), section: *section}
	var isNumber bool
	t.score, isNumber = finiteNumber(score)
	switch {
	case !ok || t.name == "" || !isNumber || strings.Contains(who, ":"):
		return cantRead(statement)
	case t.score < 0 || t.score > bestScore:
		return errors.New("a score runs from 0 to 5")
	}
	for actor := range strings.SplitSeq(who, ",") {
		if actor = chartLabel(actor); actor != "" {
			t.actors = append(t.actors, actor)
			j.actors = append(j.actors, actor)
		}
	}
	j.tasks = append(j.tasks, t)
	return nil
}

type journeyColumns struct {
	indent, name, score, who int
}

func (c journeyColumns) meterAt() int  { return c.name + 2 }
func (c journeyColumns) scoreAt() int  { return c.meterAt() + bestScore + 1 }
func (c journeyColumns) actorsAt() int { return c.scoreAt() + c.score + 2 }

func (j *journey) columns(maxW int) journeyColumns {
	var c journeyColumns
	if len(j.sections) > 0 {
		c.indent = 2
	}
	c.score = 1
	longestActorWord := 0
	for _, a := range j.actors {
		longestActorWord = max(longestActorWord, longestWord(a)+1)
	}
	for _, name := range j.sections {
		c.name = max(c.name, widestLine(name))
	}
	for _, t := range j.tasks {
		c.name = max(c.name, widestLine(t.name)+c.indent)
		c.score = max(c.score, len(shortNumber(t.score)))
		listed := 0
		for _, a := range t.actors {
			listed += width(a) + 2
		}
		c.who = max(c.who, listed-2)
	}
	room := maxW - bestScore - c.score - journeyGaps
	if c.name+c.who > room {
		c.who = min(c.who, max(room-c.name, room/3, min(longestActorWord, room/2)))
		c.name = min(c.name, max(room-c.who, 8))
	}
	return c
}

type actorPlace struct {
	x, y  int
	actor string
}

func placeActors(actors []string, w int) (places []actorPlace, rows int) {
	x, y := 0, 0
	for i, a := range actors {
		if i < len(actors)-1 {
			a += ","
		}
		for _, l := range wrap(a, w) {
			if x > 0 && x+width(l) > w {
				x, y = 0, y+1
			}
			places = append(places, actorPlace{x, y, l})
			x += width(l) + 1
		}
	}
	return places, y + 1
}

type journeyRow struct {
	task    *journeyTask
	lines   []string
	actors  []actorPlace
	hue     int8
	y, tall int
}

func (j *journey) rows(c journeyColumns, firstRow int) (out []journeyRow, height int) {
	section, height := -1, firstRow
	for i := range j.tasks {
		t := &j.tasks[i]
		hue := hueAt(max(t.section, 0))
		if t.section != section {
			section = t.section
			if len(out) > 0 {
				height++
			}
			head := journeyRow{lines: wrap(j.sections[section], c.name), hue: hue, y: height}
			head.tall = len(head.lines)
			out = append(out, head)
			height += head.tall
		}
		row := journeyRow{task: t, lines: wrap(t.name, c.name-c.indent), hue: hue, y: height}
		row.tall = len(row.lines)
		if len(t.actors) > 0 {
			var actorRows int
			row.actors, actorRows = placeActors(t.actors, c.who)
			row.tall = max(row.tall, actorRows)
		}
		out = append(out, row)
		height += row.tall
	}
	return out, height
}

func drawJourney(src string, maxW int) (*Canvas, error) {
	j, err := parseJourney(src)
	if err != nil {
		return nil, err
	}
	cols := j.columns(maxW)
	rows, h := j.rows(cols, 1)
	w := cols.scoreAt() + max(cols.score, len("score")-bestScore-1)
	for _, r := range rows {
		w = max(w, maxWidth(r.lines)+cols.indent)
		for _, a := range r.actors {
			w = max(w, cols.actorsAt()+a.x+width(a.actor))
		}
	}
	if len(j.actors) > 0 {
		w = max(w, cols.actorsAt()+len("who"))
	}
	whole, c, err := newPage(j.title, nil, w, h, maxW)
	if err != nil {
		return nil, err
	}
	c.text(cols.meterAt(), 0, "score", Muted, 0)
	if len(j.actors) > 0 {
		c.text(cols.actorsAt(), 0, "who", Muted, 0)
	}
	for _, r := range rows {
		j.drawRow(c, cols, r)
	}
	return whole, nil
}

func (j *journey) drawRow(c *Canvas, cols journeyColumns, r journeyRow) {
	if r.task == nil {
		for i, l := range r.lines {
			c.text(0, r.y+i, l, Strong, r.hue)
		}
		return
	}
	for i, l := range r.lines {
		c.text(cols.indent, r.y+i, l, Text, 0)
	}
	filled := int(math.Round(r.task.score))
	for i := range bestScore {
		if i < filled {
			c.put(cols.meterAt()+i, r.y, "●", Arrow, r.hue)
		} else {
			c.put(cols.meterAt()+i, r.y, "○", Muted, 0)
		}
	}
	c.text(cols.scoreAt(), r.y, shortNumber(r.task.score), Text, 0)
	for _, a := range r.actors {
		name := strings.TrimSuffix(a.actor, ",")
		at, _ := slices.BinarySearch(j.actors, name)
		x := cols.actorsAt() + a.x
		x += c.text(x, r.y+a.y, name, Text, hueAt(at))
		if name != a.actor {
			c.text(x, r.y+a.y, ",", Muted, 0)
		}
	}
}
