package tui

import (
	"fmt"
	"strings"

	"redline/internal/mdparse"
	"redline/internal/review"
)

func (r *renderer) source() []unit {
	units := make([]unit, len(r.doc.Lines))
	const linesPerChunk = 2048
	inParallel((len(units)+linesPerChunk-1)/linesPerChunk, func(chunk int) {
		for i := chunk * linesPerChunk; i < min((chunk+1)*linesPerChunk, len(units)); i++ {
			units[i] = unit{start: i + 1, end: i + 1, block: noBlock, rows: countRows(clean(r.sourceLine(i+1)), fixed(r.sourceRoom())), w: r.room}
		}
	})
	return units
}

func (r *renderer) sourceLine(number int) string { return mdparse.ExpandTabs(r.doc.Lines[number-1]) }

func joinExpanded(lines []string) string {
	expanded := make([]string, len(lines))
	for i, l := range lines {
		expanded[i] = mdparse.ExpandTabs(l)
	}
	return strings.Join(expanded, "\n")
}

func (r *renderer) lineNumberWidth() int { return len(fmt.Sprint(len(r.doc.Lines))) }
func (r *renderer) sourceRoom() int      { return max(r.room-r.lineNumberWidth()-2, minRoom) }

func (r *renderer) drawSourceLine(number int) []line {
	return r.numberedLines(number, r.highlightSource(number))
}

func (r *renderer) highlightSource(number int) []span {
	l := r.sourceLine(number)
	if b := r.doc.BlockAt(number); b >= 0 {
		block := &r.doc.Blocks[b]
		if block.Kind == mdparse.KCode && number > block.Start && number < block.End {
			return []span{{l, style{fg: r.t.str}}}
		}
	}
	return markdownLines([]string{l}, r.t)[0]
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
	return unit{start: start, end: end, block: noBlock, rows: len(lines), w: widest(lines), prepared: &preparedLines{lines, words}}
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
	at, total := 1, len(r.doc.Lines)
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
				out = append(out, unit{start: head, end: tail - 1, block: noBlock, rows: 1, w: l.w, prepared: &preparedLines{lines: []line{l}}})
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
