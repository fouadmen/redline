package tui

import (
	"fmt"
	"strings"

	"redline/internal/mdparse"
	"redline/internal/review"
)

func (r *renderer) sourceUnits(first, last int) []unit {
	units := make([]unit, 0, last-first+1)
	reader := r.book.Lines.Reader()
	for number := first; number <= last; number++ {
		rows := countRows(clean(mdparse.ExpandTabs(reader.At(number-1))), fixed(r.sourceRoom()))
		units = append(units, unit{start: number, end: number, rows: rows, w: r.room})
	}
	return units
}

func (r *renderer) sourceLine(number int) string {
	return mdparse.ExpandTabs(r.book.Lines.At(number - 1))
}

func joinExpanded(lines []string) string {
	expanded := make([]string, len(lines))
	for i, l := range lines {
		expanded[i] = mdparse.ExpandTabs(l)
	}
	return strings.Join(expanded, "\n")
}

func (r *renderer) lineNumberWidth() int { return len(fmt.Sprint(r.book.Lines.Len())) }
func (r *renderer) sourceRoom() int      { return max(r.room-r.lineNumberWidth()-2, minRoom) }

func (r *renderer) drawSourceLine(number int) []line {
	return r.numberedLines(number, r.highlightSource(number))
}

func (r *renderer) highlightSource(number int) []span {
	l := r.sourceLine(number)
	if r.isInsideListing(number) {
		return []span{{l, style{fg: r.t.str}}}
	}
	return markdownLines([]string{l}, r.t)[0]
}

func (r *renderer) isInsideListing(number int) bool {
	if r.listingAt == nil {
		return false
	}
	return r.listingAt(number)
}

func (r *renderer) numberedLines(number int, ps []span) []line {
	label := fmt.Sprintf("%*d  ", r.lineNumberWidth(), number)
	lines := r.wrap(ps, r.sourceRoom())
	blank := text(strings.Repeat(" ", len(label)), style{fg: r.t.note})
	return behind(text(label, style{fg: r.t.note}), blank, lines)
}

func (r *renderer) diffUnit(start, end int, ps []span) unit {
	words, _ := joinSpans(ps)
	lines := r.numberedLines(start, ps)
	return unit{start: start, end: end, rows: len(lines), w: widest(lines), prepared: &preparedLines{lines, words}}
}

const context = 2

func (r *renderer) diff(hunks []review.Hunk) []unit {
	t := r.t
	plain := style{fg: t.muted}
	ins, del := style{fg: t.green}, style{fg: t.red.mix(t.ground, 0.2), attr: strike}
	if !t.plain {
		ins.bg = t.ground.mix(t.green, 0.14)
	}
	var out []unit
	at, total := 1, r.book.Lines.Len()
	same := func(to int, after, before bool) {
		from := at
		head, tail := from, to
		if after {
			head = min(from+context, to)
		}
		if before {
			tail = max(to-context, head)
		}
		if tail-head == 1 {
			head = tail
		}
		for ; at < to; at++ {
			if at == head && tail > head {
				l := text(fmt.Sprintf("⋯ %d unchanged lines", tail-head), style{fg: t.note, attr: italic})
				out = append(out, unit{start: head, end: tail - 1, rows: 1, w: l.w, prepared: &preparedLines{lines: []line{l}}})
				at = tail
				if at >= to {
					break
				}
			}
			out = append(out, r.diffUnit(at, at, []span{{r.sourceLine(at), plain}}))
		}
	}
	for i, h := range hunks {
		same(h.Start, i > 0, true)
		var ps []span
		for _, op := range review.WordDiff(joinExpanded(h.Old), joinExpanded(h.New)) {
			st := r.base()
			switch op.Kind {
			case review.Added:
				st = ins
			case review.Removed:
				st = del
			}
			text := strings.Join(op.Text, "")
			if op.Kind == review.Removed && !h.DeletionOnly() && strings.Trim(text, " ") == "" {
				continue
			}
			if op.Kind == review.Removed && !h.DeletionOnly() && text == joinExpanded(h.Old) {
				text += "\n"
			}
			ps = append(ps, span{text, st})
		}
		n := min(max(h.Start, 1), max(total, 1))
		out = append(out, r.diffUnit(n, max(h.End, n), ps))
		at = h.End + 1
	}
	same(total+1, len(hunks) > 0, false)
	return out
}
