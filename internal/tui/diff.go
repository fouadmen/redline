package tui

import (
	"fmt"
	"strings"

	"redline/internal/review"
)

func (r *renderer) source() []unit {
	out := make([]unit, 0, len(r.doc.Lines))
	for i, ps := range highlight(r.doc.Lines, "markdown", r.t) {
		out = append(out, r.sourceUnit(i+1, i+1, fmt.Sprint(i+1), ps))
	}
	return out
}

func (r *renderer) sourceUnit(start, end int, label string, ps []span) unit {
	num := len(fmt.Sprint(len(r.doc.Lines)))
	w := r.wrapper()
	u := unit{start: start, end: end, block: -1}
	for k, l := range w.wrap(ps, fixed(max(r.room-num-2, minRoom))) {
		if k > 0 {
			label = ""
		}
		full := text(fmt.Sprintf("%*s  ", num, label), style{fg: r.t.note})
		full.append(l)
		u.lines, u.w = append(u.lines, full), max(u.w, full.w)
	}
	u.plain = w.plain.String()
	return u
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
				out = append(out, unit{start: head, end: tail - 1, block: -1, gap: 1, lines: []line{l}, w: l.w})
				at = tail
				if at >= to {
					break
				}
			}
			out = append(out, r.sourceUnit(at, at, fmt.Sprint(at), []span{{r.doc.Lines[at-1], plain}}))
		}
	}
	for i, h := range hunks {
		same(h.Start, i > 0, true)
		var ps []span
		for _, op := range review.WordDiff(strings.Join(h.Old, "\n"), strings.Join(h.New, "\n")) {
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
			if op.Kind == review.Removed && !h.DeletionOnly() && text == strings.Join(h.Old, "\n") {
				text += "\n"
			}
			ps = append(ps, span{text, st})
		}
		n := min(max(h.Start, 1), max(total, 1))
		out = append(out, r.sourceUnit(n, max(h.End, n), fmt.Sprint(n), ps))
		at = h.End + 1
	}
	same(total+1, len(hunks) > 0, false)
	return out
}
