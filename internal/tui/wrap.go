package tui

import (
	"slices"
	"strings"

	"github.com/rivo/uniseg"
)

// wrapper breaks text into lines.
type wrapper struct {
	query string // lowercase, marked where it occurs
	mark  func(style) style
	plain strings.Builder // the text seen so far, lowercase, for search
}

// wrap breaks pieces into lines. room says how wide each line may be. A "\n"
// ends a line.
func (r *wrapper) wrap(ps []span, room func(int) int) []line {
	var sb strings.Builder
	ends := make([]int, len(ps))
	for i, p := range ps {
		sb.WriteString(clean(p.text))
		ends[i] = sb.Len()
	}
	text := sb.String()
	low := strings.ToLower(text)
	r.plain.WriteString(strings.ReplaceAll(low, pad, ""))
	r.plain.WriteByte('\n')
	var hits [][2]int
	if r.query != "" && len(low) == len(text) { // lowercasing can change the length of rare letters
		for at := 0; ; {
			i := strings.Index(low[at:], r.query)
			if i < 0 {
				break
			}
			hits = append(hits, [2]int{at + i, at + i + len(r.query)})
			at += i + len(r.query)
		}
	}

	var lines []line
	run, hit := 0, 0
	emit := func(a, b int) { // text[a:b] becomes a line
		var l line
		for run < len(ends) && ends[run] <= a {
			run++
		}
		for a < b {
			end, st := min(b, ends[run]), ps[run].st
			for hit < len(hits) && hits[hit][1] <= a {
				hit++
			}
			if hit < len(hits) {
				if h := hits[hit]; a >= h[0] {
					st, end = r.mark(st), min(end, h[1])
				} else {
					end = min(end, h[0])
				}
			}
			l.add(text[a:end], st)
			if a = end; a >= ends[run] && run < len(ends)-1 {
				run++
			}
		}
		lines = append(lines, l)
	}

	from, pos, used := 0, 0, 0 // line start, position, columns used
	flush := func(to int) {
		emit(from, from+len(strings.TrimRight(text[from:to], " \n")))
		// A style may go on in the next line.
		run, _ = slices.BinarySearch(ends, to+1)
		run = min(run, max(len(ends)-1, 0))
		from, used = to, 0
	}
	next := breaker(text)
	for pos < len(text) {
		seg := next(pos)
		core := strings.TrimRight(seg, " \n")
		cw, w := width(core), max(room(len(lines)), 1)
		if used > 0 && used+cw > w {
			flush(pos)
			w = max(room(len(lines)), 1)
		}
		spaces := len(strings.TrimRight(seg, "\n")) - len(core)
		if cw > w { // too long for any line: break it anywhere
			for c := core; c != ""; {
				g, gw := first(c)
				if used+gw > w && used > 0 {
					flush(pos)
					w = max(room(len(lines)), 1)
				}
				pos, used, c = pos+len(g), used+gw, c[len(g):]
			}
			pos, used = pos+len(seg)-len(core), used+spaces
		} else {
			pos, used = pos+len(seg), used+cw+spaces
		}
		if strings.HasSuffix(seg, "\n") {
			flush(pos)
		}
	}
	if from < len(text) || len(lines) == 0 {
		flush(len(text))
	}
	return lines
}

// breaker returns the piece of text from a position to the next place where a
// line may end.
func breaker(text string) func(int) string {
	ascii := true
	for i := 0; i < len(text); i++ {
		if text[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii { // the common case, without the full Unicode rules
		return func(at int) string {
			i := at
			for i < len(text) {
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
				i++
			}
			return text[at:]
		}
	}
	rest, state := text, -1
	return func(int) string {
		var seg string
		seg, rest, _, state = uniseg.FirstLineSegmentInString(rest, state)
		return seg
	}
}

func letter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
