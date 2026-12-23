package mdparse

import "strings"

const linesPerMark = 64

type Text struct {
	source      string
	marks       []int
	count       int
	hasLongEnds bool
}

func NewText(source string) *Text {
	t := &Text{source: source}
	if strings.IndexByte(source, '\r') >= 0 {
		t.hasLongEnds = true
		if strings.Count(source, "\r") != strings.Count(source, "\r\n") {
			t.source = strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n")
			t.hasLongEnds = false
		}
	}
	for offset := 0; offset < len(t.source); t.count++ {
		if t.count%linesPerMark == 0 {
			t.marks = append(t.marks, offset)
		}
		offset = t.lineEnd(offset) + 1
	}
	return t
}

func (t *Text) lineEnd(offset int) int {
	if width := strings.IndexByte(t.source[offset:], '\n'); width >= 0 {
		return offset + width
	}
	return len(t.source)
}

func (t *Text) Len() int { return t.count }

func (t *Text) offsetOf(index int) int {
	if index >= t.count {
		return len(t.source)
	}
	offset := t.marks[index/linesPerMark]
	for range index % linesPerMark {
		offset = t.lineEnd(offset) + 1
	}
	return offset
}

func (t *Text) At(index int) string {
	offset := t.offsetOf(index)
	return t.withoutReturn(t.source[offset:t.lineEnd(offset)])
}

func (t *Text) withoutReturn(line string) string {
	if t.hasLongEnds {
		return strings.TrimSuffix(line, "\r")
	}
	return line
}

func (t *Text) Join(from, to int) string {
	if from >= to {
		return ""
	}
	start := t.offsetOf(from)
	last := start
	if to-from > linesPerMark {
		last = t.offsetOf(to - 1)
	} else {
		for range to - 1 - from {
			last = t.lineEnd(last) + 1
		}
	}
	joined := t.withoutReturn(t.source[start:t.lineEnd(last)])
	if t.hasLongEnds {
		return strings.ReplaceAll(joined, "\r\n", "\n")
	}
	return joined
}

func (t *Text) Slice(from, to int) []string {
	lines := make([]string, 0, max(to-from, 0))
	reader := t.Reader()
	for index := from; index < to; index++ {
		lines = append(lines, reader.At(index))
	}
	return lines
}

func (t *Text) Contains(s string) bool { return strings.Contains(t.source, s) }

func (t *Text) Nearest(wanted string, index int) (found int, ok bool) {
	if t.hasLongEnds {
		wanted = strings.ReplaceAll(wanted, "\n", "\r\n")
	}
	if index < t.count && t.startsLineAt(wanted, t.offsetOf(index)) {
		return index, true
	}
	lineNumber, counted := 0, 0
	for from := 0; ; {
		width := strings.Index(t.source[from:], wanted)
		if width < 0 {
			return found, ok
		}
		at := from + width
		from = at + 1
		if !t.startsLineAt(wanted, at) {
			continue
		}
		lineNumber += strings.Count(t.source[counted:at], "\n")
		counted = at
		if ok && abs(lineNumber-index) >= abs(found-index) {
			return found, true
		}
		found, ok = lineNumber, true
	}
}

func (t *Text) startsLineAt(wanted string, offset int) bool {
	if offset > 0 && t.source[offset-1] != '\n' || !strings.HasPrefix(t.source[offset:], wanted) {
		return false
	}
	rest := t.source[offset+len(wanted):]
	return rest == "" || rest[0] == '\n' || t.hasLongEnds && strings.HasPrefix(rest, "\r\n")
}

func abs(n int) int { return max(n, -n) }

type LineReader struct {
	text          *Text
	index, offset int
}

func (t *Text) Reader() *LineReader { return &LineReader{text: t, index: -1} }

func (r *LineReader) At(index int) string {
	switch {
	case r.index >= 0 && index == r.index:
	case r.index >= 0 && index == r.index+1:
		r.offset = r.text.lineEnd(r.offset) + 1
	default:
		r.offset = r.text.offsetOf(index)
	}
	r.index = index
	return r.text.withoutReturn(r.text.source[r.offset:r.text.lineEnd(r.offset)])
}

func SharedLines(a, b *Text) (atStart, atEnd int) {
	shorter := min(a.Len(), b.Len())
	if !a.hasLongEnds && !b.hasLongEnds {
		atStart = strings.Count(a.source[:sharedPrefix(a.source, b.source)], "\n")
	}
	fromA, fromB := a.Reader(), b.Reader()
	for atStart < shorter && fromA.At(atStart) == fromB.At(atStart) {
		atStart++
	}
	if !a.hasLongEnds && !b.hasLongEnds {
		endA, endB := strings.TrimSuffix(a.source, "\n"), strings.TrimSuffix(b.source, "\n")
		atEnd = strings.Count(endA[len(endA)-sharedSuffix(endA, endB):], "\n")
	}
	atEnd = min(atEnd, shorter-atStart)
	for atEnd < shorter-atStart && a.At(a.Len()-1-atEnd) == b.At(b.Len()-1-atEnd) {
		atEnd++
	}
	return atStart, atEnd
}

const compareAtOnce = 4096

func sharedPrefix(a, b string) int {
	n, shorter := 0, min(len(a), len(b))
	for n+compareAtOnce <= shorter && a[n:n+compareAtOnce] == b[n:n+compareAtOnce] {
		n += compareAtOnce
	}
	for n < shorter && a[n] == b[n] {
		n++
	}
	return n
}

func sharedSuffix(a, b string) int {
	n, shorter := 0, min(len(a), len(b))
	for n+compareAtOnce <= shorter && a[len(a)-n-compareAtOnce:len(a)-n] == b[len(b)-n-compareAtOnce:len(b)-n] {
		n += compareAtOnce
	}
	for n < shorter && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	return n
}
