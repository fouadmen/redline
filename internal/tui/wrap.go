package tui

import (
	"slices"
	"strings"

	"github.com/rivo/uniseg"
)

type wrapper struct {
	query string
	mark  func(style) style
}

func fixed(w int) func(int) int { return func(int) int { return w } }

func joinSpans(ps []span) (text string, ends []int) {
	if len(ps) == 1 {
		text = clean(ps[0].text)
		return text, []int{len(text)}
	}
	var b strings.Builder
	ends = make([]int, len(ps))
	for i, p := range ps {
		b.WriteString(clean(p.text))
		ends[i] = b.Len()
	}
	return b.String(), ends
}

func countRows(text string, room func(int) int) int {
	rows := 0
	breakRows(text, room, func(int, int) { rows++ })
	return rows
}

func breakRows(text string, room func(row int) int, row func(from, to int)) {
	rows, from, used := 0, 0, 0
	endRow := func(to int) {
		row(from, from+len(strings.TrimRight(text[from:to], " \n")))
		rows, from, used = rows+1, to, 0
	}
	nextSegment := segmenter(text)
	for at := 0; at < len(text); {
		segment := nextSegment(at)
		word := strings.TrimRight(segment, " \n")
		wordWidth, limit := width(word), max(room(rows), 1)
		if used > 0 && used+wordWidth > limit {
			endRow(at)
			limit = max(room(rows), 1)
		}
		spaces := len(strings.TrimRight(segment, "\n")) - len(word)
		if wordWidth <= limit {
			at, used = at+len(segment), used+wordWidth+spaces
		} else {
			for rest := word; rest != ""; {
				glyph, glyphWidth := first(rest)
				if used+glyphWidth > limit && used > 0 {
					endRow(at)
					limit = max(room(rows), 1)
				}
				at, used, rest = at+len(glyph), used+glyphWidth, rest[len(glyph):]
			}
			at, used = at+len(segment)-len(word), used+spaces
		}
		if strings.HasSuffix(segment, "\n") {
			endRow(at)
		}
	}
	if from < len(text) || rows == 0 {
		endRow(len(text))
	}
}

func (w *wrapper) hits(text string) [][2]int {
	if w.query == "" {
		return nil
	}
	lower := strings.ToLower(text)
	if len(lower) != len(text) {
		return nil
	}
	var hits [][2]int
	for at := 0; ; {
		i := strings.Index(lower[at:], w.query)
		if i < 0 {
			return hits
		}
		hits = append(hits, [2]int{at + i, at + i + len(w.query)})
		at += i + len(w.query)
	}
}

func (w *wrapper) wrap(ps []span, room func(row int) int) []line {
	text, ends := joinSpans(ps)
	hits := w.hits(text)
	var lines []line
	breakRows(text, room, func(from, to int) {
		var l line
		run, _ := slices.BinarySearch(ends, from+1)
		for from < to {
			end, st := min(to, ends[run]), ps[run].st
			for len(hits) > 0 && hits[0][1] <= from {
				hits = hits[1:]
			}
			if len(hits) > 0 {
				if from >= hits[0][0] {
					st, end = w.mark(st), min(end, hits[0][1])
				} else {
					end = min(end, hits[0][0])
				}
			}
			l.add(text[from:end], st)
			from = end
			for run < len(ends)-1 && from >= ends[run] {
				run++
			}
		}
		lines = append(lines, l)
	})
	return lines
}

func segmenter(text string) func(int) string {
	for i := 0; i < len(text); i++ {
		if text[i] >= 0x80 {
			return unicodeSegmenter(text)
		}
	}
	return func(at int) string { return asciiSegment(text, at) }
}

func unicodeSegmenter(text string) func(int) string {
	rest, state := text, -1
	return func(int) string {
		var segment string
		segment, rest, _, state = uniseg.FirstLineSegmentInString(rest, state)
		return segment
	}
}

func asciiSegment(text string, at int) string {
	for i := at; i < len(text); i++ {
		switch c := text[i]; {
		case c == '\n':
			return text[at : i+1]
		case c == ' ':
			for i < len(text) && text[i] == ' ' {
				i++
			}
			if i < len(text) && text[i] == '\n' {
				i++
			}
			return text[at:i]
		case (c == '-' || c == '/') && i > at && i+1 < len(text) && letter(text[i-1]) && letter(text[i+1]):
			return text[at : i+1]
		}
	}
	return text[at:]
}

func letter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
