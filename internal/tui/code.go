package tui

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"redline/internal/mdparse"
)

type lineMark uint8

const (
	unmarked lineMark = iota
	markedLine
	addedLine
	removedLine
)

type listing struct {
	lines       []string
	lang        string
	title       string
	marks       map[int]lineMark
	numbered    bool
	firstNumber int
}

func readListing(b *mdparse.Block) listing {
	l := listing{lines: b.Code, lang: b.Lang, firstNumber: 1}
	switch b.Kind {
	case mdparse.KMath:
		l.lang = "latex"
	case mdparse.KHTML:
		l.lang = "html"
	}
	if name, file, ok := strings.Cut(l.lang, ":"); ok && file != "" {
		l.lang, l.title = name, file
	}
	if b.Info != "" {
		l.readInfo(b.Info)
	}
	l.readMarksInComments()
	return l
}

func (l *listing) readInfo(info string) {
	for _, word := range splitInfo(info) {
		name, value, _ := strings.Cut(word, "=")
		value = strings.Trim(value, `"'{}`)
		switch strings.ToLower(strings.TrimLeft(name, ":")) {
		case "title", "filename", "file", "name":
			l.title = value
		case "showlinenumbers", "linenumbers", "line-numbers", "linenos", "lines", "linenums":
			l.numbered = value != "false"
			if n, err := strconv.Atoi(value); err == nil {
				l.firstNumber = n
			}
		case "hl_lines":
			l.markRanges(value)
		default:
			switch {
			case strings.HasPrefix(word, "{"):
				l.markRanges(strings.Trim(word, "{}"))
			case strings.HasPrefix(word, "[") && strings.HasSuffix(word, "]"), l.title == "" && path.Ext(word) != "" && value == "":
				l.title = strings.Trim(word, "[]")
			}
		}
	}
}

func splitInfo(info string) []string {
	quote, depth := rune(0), 0
	return strings.FieldsFunc(info, func(c rune) bool {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			depth--
		case c == ' ':
			return depth <= 0
		}
		return false
	})
}

func (l *listing) mark(index int, mark lineMark) {
	if l.marks == nil {
		l.marks = map[int]lineMark{}
	}
	l.marks[index] = mark
}

func (l *listing) markRanges(s string) {
	for _, part := range strings.FieldsFunc(s, func(c rune) bool { return c == ',' || c == ' ' }) {
		from, to, isRange := strings.Cut(part, "-")
		first, err := strconv.Atoi(from)
		if err != nil {
			continue
		}
		last := first
		if isRange {
			if last, err = strconv.Atoi(to); err != nil {
				continue
			}
		}
		for n := max(first, 1); n <= min(last, len(l.lines)); n++ {
			l.mark(n-1, markedLine)
		}
	}
}

var markComments = map[string]lineMark{
	"[!code ++]": addedLine, "[!code --]": removedLine, "[!code highlight]": markedLine, "[!code hl]": markedLine,
	"[!code focus]": markedLine, "[!code warning]": markedLine, "[!code error]": removedLine,
}

func (l *listing) readMarksInComments() {
	hasMark := func(s string) bool { return strings.Contains(s, "[!code ") || strings.Contains(s, "highlight-") }
	if !slices.ContainsFunc(l.lines, hasMark) {
		return
	}
	var kept []string
	marks := l.marks
	l.marks = nil
	markNext, inRange := false, false
	for i, code := range l.lines {
		comment := strings.Trim(code, " \t/#*<>!-;{}")
		switch comment {
		case "highlight-next-line":
			markNext = true
			continue
		case "highlight-start", "highlight-end":
			inRange = comment == "highlight-start"
			continue
		}
		mark := marks[i]
		if markNext || inRange {
			mark, markNext = markedLine, false
		}
		for text, commented := range markComments {
			if at := strings.Index(code, text); at >= 0 {
				mark = commented
				code = strings.TrimRight(code[:at], " \t/#*<!-;{")
			}
		}
		if mark != unmarked {
			l.mark(len(kept), mark)
		}
		kept = append(kept, code)
	}
	l.lines = kept
}

type card struct {
	w, rows, gutter int
	first, others   int
}

func (l *listing) label() string {
	if l.title == "" {
		return clean(l.lang)
	}
	if l.lang == "" || strings.HasSuffix(l.title, "."+l.lang) {
		return clean(l.title)
	}
	return clean(l.title + " · " + l.lang)
}

const cardPadding = 4

func (l *listing) gutter() int {
	switch {
	case l.numbered:
		return len(strconv.Itoa(l.firstNumber+len(l.lines))) + 2
	case len(l.marks) > 0:
		return 2
	}
	return 0
}

func (r *renderer) cardSize(b *mdparse.Block, room innerRoom) card {
	l := readListing(b)
	return r.sizeOf(&l, room)
}

func (r *renderer) sizeOf(l *listing, room innerRoom) card {
	return r.sizeOfEach(l, room, func(int, int) {})
}

func (r *renderer) sizeOfEach(l *listing, room innerRoom, startsAt func(index, row int)) card {
	longest := 0
	for _, code := range l.lines {
		longest = max(longest, width(clean(code)))
	}
	c := card{gutter: l.gutter()}
	c.w = min(max(room.prose, longest+cardPadding+c.gutter), max(room.wide, room.prose))
	c.first = c.w - cardPadding - c.gutter
	c.others = c.first - 2
	for i, code := range l.lines {
		startsAt(i, c.rows)
		c.rows++
		if code = clean(code); width(code) > c.first {
			c.rows += countRows(code, c.rowRoom) - 1
		}
	}
	c.rows = max(c.rows, 1)
	switch {
	case !r.t.plain:
		c.rows += 2
	case l.label() != "":
		c.rows++
	}
	return c
}

func (c card) rowRoom(row int) int {
	if row > 0 {
		return c.others
	}
	return c.first
}

func (r *renderer) drawCode(b *mdparse.Block, room innerRoom) []line {
	l := readListing(b)
	c := r.sizeOf(&l, room)
	body := r.drawCodeLines(&l, c, highlight(l.lines, l.lang, r.t), 0)
	if len(body) == 0 {
		body = []line{r.inCard(line{}, c.w)}
	}
	return slices.Concat(r.cardTop(&l, c.w), body, r.cardBottom(c.w))
}

func (r *renderer) drawCodeLines(l *listing, c card, highlighted [][]span, firstIndex int) []line {
	rows := make([]line, 0, len(highlighted))
	for i, spans := range highlighted {
		index := firstIndex + i
		bg := r.lineBackground(l.marks[index])
		for row, code := range r.wrapper().wrap(spans, c.rowRoom) {
			whole := r.drawGutter(l, c.gutter, index, row)
			if row > 0 {
				whole.add("↳ ", style{fg: r.t.faint})
			}
			whole.append(code)
			if bg != 0 {
				whole = whole.over(bg, c.w-cardPadding)
			}
			rows = append(rows, r.inCard(whole, c.w))
		}
	}
	return rows
}

func (r *renderer) lineBackground(mark lineMark) color {
	t := r.t
	if t.plain {
		return 0
	}
	switch mark {
	case markedLine:
		return t.panel.mix(t.gold, 0.14)
	case addedLine:
		return t.panel.mix(t.green, 0.16)
	case removedLine:
		return t.panel.mix(t.red, 0.16)
	}
	return 0
}

func (l line) over(bg color, w int) line {
	out := line{spans: make([]span, 0, len(l.spans)+1)}
	for _, s := range l.spans {
		if s.st.bg == 0 {
			s.st.bg = bg
		}
		out.add(s.text, s.st)
	}
	out.add(strings.Repeat(" ", max(w-out.w, 0)), style{bg: bg})
	return out
}

func (r *renderer) drawGutter(l *listing, w, index, row int) line {
	t := r.t
	var out line
	if w == 0 {
		return out
	}
	mark, st := " ", style{fg: t.gold}
	switch l.marks[index] {
	case addedLine:
		mark, st.fg = "+", t.green
	case removedLine:
		mark, st.fg = "-", t.red
	case markedLine:
		mark = "▎"
	}
	if row > 0 && mark != "▎" {
		mark = " "
	}
	out.add(mark, st)
	number := ""
	if l.numbered && row == 0 {
		number = strconv.Itoa(l.firstNumber + index)
	}
	out.add(strings.Repeat(" ", w-2-len(number))+number+" ", style{fg: t.note})
	return out
}

func (r *renderer) cardTop(l *listing, w int) []line {
	t := r.t
	label := l.label()
	if t.plain {
		if label == "" {
			return nil
		}
		return []line{text("╭ "+label, style{fg: t.muted})}
	}
	edge := style{fg: t.panel}
	if label = cut(label, max(w-6, 1)); label == "" || w <= 10 {
		return []line{text(strings.Repeat("▄", w), edge)}
	}
	top := text(strings.Repeat("▄", w-width(label)-3), edge)
	top.add(" "+label+" ", style{fg: t.muted})
	top.add("▄", edge)
	return []line{top}
}

func (r *renderer) cardBottom(w int) []line {
	if r.t.plain {
		return nil
	}
	return []line{text(strings.Repeat("▀", w), style{fg: r.t.panel})}
}

func (r *renderer) inCard(content line, w int) line {
	if r.t.plain {
		whole := text("│ ", style{fg: r.t.muted})
		whole.append(content)
		return whole
	}
	inside := style{bg: r.t.panel}
	whole := text("  ", inside)
	whole.append(content.over(r.t.panel, w-cardPadding))
	whole.add("  ", inside)
	return whole
}
