package diagram

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	maxCells     = 1 << 19
	longestToken = 1000
)

type chartError string

func (e chartError) Error() string { return string(e) }

const errTooBig = chartError("this chart is too big to draw")

type chartLine struct {
	indent int
	text   string
}

func hasEndlessWord(s string) bool {
	run := 0
	for i := range len(s) {
		switch s[i] {
		case ' ', '\t', '\n', ',':
			run = 0
		default:
			if run++; run > longestToken {
				return true
			}
		}
	}
	return false
}

func frontMatterAndLines(src string) (front string, headerFirst []chartLine, err error) {
	if hasEndlessWord(src) {
		return "", nil, chartError("a word in this chart is too long to draw")
	}
	src = reDirective().ReplaceAllString(strings.ReplaceAll(src, "\r", ""), "")
	if t := strings.TrimSpace(src); strings.HasPrefix(t, "---\n") {
		if i := strings.Index(t[4:], "\n---"); i >= 0 {
			front, src = t[4:4+i], t[4+i+4:]
		}
	}
	headerFirst = make([]chartLine, 0, strings.Count(src, "\n")+1)
	for l := range strings.SplitSeq(src, "\n") {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "%%") {
			headerFirst = append(headerFirst, chartLine{len(l) - len(strings.TrimLeft(l, " \t")), t})
		}
	}
	return front, headerFirst, nil
}

func joinUntilClosed(lines []chartLine, i int, open, shut string) (joined string, last int) {
	depth := strings.Count(lines[i].text, open) - strings.Count(lines[i].text, shut)
	if depth <= 0 {
		return lines[i].text, i
	}
	var b strings.Builder
	b.WriteString(lines[i].text)
	for depth > 0 && i+1 < len(lines) {
		i++
		b.WriteByte(' ')
		b.WriteString(lines[i].text)
		depth += strings.Count(lines[i].text, open) - strings.Count(lines[i].text, shut)
	}
	return b.String(), i
}

func frontTitle(front string) string {
	for l := range strings.SplitSeq(front, "\n") {
		if v, ok := strings.CutPrefix(l, "title:"); ok {
			return chartLabel(strings.Trim(strings.TrimSpace(v), "'"))
		}
	}
	return ""
}

func firstWord(l string) (word, rest string) {
	if i := strings.IndexAny(l, " \t"); i >= 0 {
		return l[:i], strings.TrimSpace(l[i:])
	}
	return l, ""
}

func keywordIn(word string, keywords []string) string {
	for _, k := range keywords {
		if strings.EqualFold(word, k) {
			return k
		}
	}
	return ""
}

func chartLabel(s string) string {
	s = strings.TrimSpace(s)
	for i := range len(s) {
		if c := s[i]; c < ' ' || c == '<' || c == '\\' || c == '#' || c == '&' || c == '"' || c == '`' {
			return label(s)
		}
	}
	if strings.Contains(s, ":fa-") {
		return label(s)
	}
	return s
}

func skipAccessible(lines []chartLine, i int) (last int, found bool, err error) {
	l := lines[i].text
	if len(l) < 9 || !strings.EqualFold(l[:8], "accTitle") && !strings.EqualFold(l[:8], "accDescr") {
		return i, false, nil
	}
	switch rest := strings.TrimLeft(l[8:], " \t"); {
	case strings.HasPrefix(rest, ":"):
		return i, true, nil
	case !strings.HasPrefix(rest, "{"):
		return i, false, nil
	}
	for !strings.Contains(lines[i].text, "}") {
		if i++; i == len(lines) {
			return i, true, chartError("accDescr has no closing }")
		}
	}
	return i, true, nil
}

func uncomment(s string) string {
	quoted := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			quoted = !quoted
		} else if !quoted && strings.HasPrefix(s[i:], "%%") {
			return strings.TrimSpace(s[:i])
		}
	}
	return s
}

func cantRead(s string) error { return fmt.Errorf("can't read %.60q", s) }

func finiteNumber(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func shortNumber(v float64) string {
	if a := math.Abs(v); a >= 1e15 || a != 0 && a < 1e-6 {
		return strconv.FormatFloat(v, 'g', 4, 64)
	}
	s := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 6, 64), "0"), ".")
	if s == "-0" {
		return "0"
	}
	return s
}

func arrowOutsideQuotes(s string) int {
	quoted := false
	for i := 0; i+3 <= len(s); i++ {
		if s[i] == '"' {
			quoted = !quoted
		} else if !quoted && s[i:i+3] == "-->" {
			return i
		}
	}
	return -1
}

func tickStep(span float64, gaps int) float64 {
	raw := span / float64(max(gaps, 1))
	if !(raw > 0) || math.IsInf(raw, 0) {
		return 1
	}
	power := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 2.5, 5} {
		if power*m >= raw*(1-1e-9) {
			return power * m
		}
	}
	return power * 10
}

func blankCanvas(w, h int) (*Canvas, error) {
	if w < 0 || h < 0 || w > maxCells || h > maxCells || w*h > maxCells {
		return nil, errTooBig
	}
	return &Canvas{W: w, H: h, Cells: make([]Cell, w*h)}, nil
}

func newPage(title string, keys []key, bodyW, bodyH, maxW int) (whole, sharedBody *Canvas, err error) {
	room := max(maxW, bodyW)
	var titleLines []string
	top := 0
	if title != "" {
		titleLines = wrap(title, room)
		top = len(titleLines) + 1
	}
	legendW, legendH := layLegend(nil, 0, keys, room)
	height := top + bodyH
	if legendH > 0 {
		height += legendH + 1
	}
	if whole, err = blankCanvas(max(bodyW, maxWidth(titleLines), legendW), height); err != nil {
		return nil, nil, err
	}
	for y, l := range titleLines {
		whole.text(0, y, l, Strong, 0)
	}
	layLegend(whole, top+bodyH+1, keys, room)
	return whole, &Canvas{W: whole.W, H: bodyH, Cells: whole.Cells[top*whole.W : (top+bodyH)*whole.W]}, nil
}

type key struct {
	mark string
	hue  int8
	text string
}

func layLegend(drawOn *Canvas, y int, keys []key, w int) (wide, tall int) {
	if len(keys) == 0 {
		return 0, 0
	}
	x, row, rowHeight := 0, 0, 1
	for _, k := range keys {
		var wrapped []string
		keyWidth := width(k.text) + 2
		if keyWidth > w {
			wrapped = wrap(k.text, w-2)
			keyWidth = maxWidth(wrapped) + 2
		}
		if x > 0 && x+keyWidth > w {
			x, row, rowHeight = 0, row+rowHeight, 1
		}
		if drawOn != nil {
			drawOn.put(x, y+row, k.mark, Arrow, k.hue)
			if wrapped == nil {
				drawOn.text(x+2, y+row, k.text, Text, 0)
			}
			for i, l := range wrapped {
				drawOn.text(x+2, y+row+i, l, Text, 0)
			}
		}
		wide, rowHeight = max(wide, x+keyWidth), max(rowHeight, len(wrapped))
		x += keyWidth + 3
	}
	return wide, row + rowHeight
}

func wrap(s string, w int) []string {
	w = max(w, 2)
	if width(s) <= w && !strings.ContainsAny(s, "\n\t") {
		return []string{s}
	}
	return wrapName(s, w, w)
}

func longestWord(s string) int {
	w := 0
	for f := range strings.FieldsSeq(s) {
		w = max(w, width(f))
	}
	return w
}

func frontValue(front, key string) string {
	for l := range strings.SplitSeq(front, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), ":"); ok && k == key {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

func hueAt(i int) int8 { return int8(i%Hues) + 1 }

func (c *Canvas) center(x, y, w int, s string, role Role, hue int8) {
	c.text(x+max(w-width(s), 0)/2, y, s, role, hue)
}

func widestLine(s string) int {
	w := 0
	for l := range strings.SplitSeq(s, "\n") {
		w = max(w, width(l))
	}
	return w
}

var (
	leftEighths = []string{"▏", "▎", "▍", "▌", "▋", "▊", "▉", "█"}
	lowEighths  = []string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}
)

func (c *Canvas) fillEighths(x, y int, from, to float64, role Role, hue int8) {
	start := int(math.Round(from * 8))
	end := max(int(math.Round(to*8)), start+1)
	for i := start / 8; i*8 < end; i++ {
		c.put(x+i, y, blockBetween(max(start-i*8, 0), min(end-i*8, 8)), role, hue)
	}
}

func blockBetween(fromEighth, toEighth int) string {
	switch {
	case fromEighth == 0:
		return leftEighths[toEighth-1]
	case toEighth == 8 && fromEighth >= 6:
		return "▕"
	case toEighth == 8 && fromEighth >= 3:
		return "▐"
	case toEighth == 8 || toEighth-fromEighth >= 6:
		return "█"
	case fromEighth+toEighth >= 8:
		return "▐"
	}
	return "▌"
}
