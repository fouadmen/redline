package tui

import (
	"fmt"
	"slices"
	"strings"

	"redline/internal/mdparse"
)

func (r *renderer) table(b mdparse.Block, first, rest line, avail int) []unit {
	t := r.t
	rows := append([][]string{b.Header}, b.Rows...)
	cols := 0
	for _, row := range rows {
		cols = max(cols, len(row))
	}
	cells := make([][][]span, len(rows))
	ws := make([]int, cols)
	for k, row := range rows {
		st := r.base()
		if k == 0 {
			st = style{fg: t.gold, attr: bold}
		}
		cells[k] = make([][]span, cols)
		for c := range cols {
			if c >= len(row) {
				continue
			}
			cells[k][c] = r.inline(row[c], st)
			n := 0
			for _, p := range cells[k][c] {
				if p.text == "\n" {
					n = 0
					continue
				}
				n += width(p.text)
				ws[c] = max(ws[c], n)
			}
		}
	}
	sum := 0
	for c := range ws {
		ws[c] = max(ws[c], 1)
		sum += ws[c] + 2
	}
	if sum > avail && cols*4 > avail {
		return r.stackedTable(b, rows, cells, first, rest, avail)
	}
	for ; sum > avail; sum-- {
		widest := 0
		for c := range ws {
			if ws[c] > ws[widest] {
				widest = c
			}
		}
		ws[widest]--
	}

	var out []unit
	for k := range rows {
		w := r.wrapper()
		parts, height := make([][]line, cols), 1
		for c := range parts {
			parts[c] = w.wrap(cells[k][c], fixed(ws[c]))
			height = max(height, len(parts[c]))
		}
		bg := color(0)
		switch {
		case k == 0:
			bg = t.band
		case k%2 == 0:
			bg = t.stripe
		}
		row := b.Start + k + 1
		if k == 0 {
			row--
		}
		u := unit{start: row - b.Start, end: b.Start + k + 1 - b.Start, plain: w.plain.String(),
			links: r.doc.BlockLinks(mdparse.Block{Kind: mdparse.KTable, Header: rows[k]})}
		for h := range height {
			head := rest
			if k == 0 && h == 0 {
				head = first
			}
			l := line{spans: slices.Clone(head.spans), w: head.w}
			for c := range parts {
				var part line
				if h < len(parts[c]) {
					part = parts[c][h]
				}
				space, left := ws[c]-part.w, 0
				if c < len(b.Align) {
					switch b.Align[c] {
					case mdparse.AlignRight:
						left = space
					case mdparse.AlignCenter:
						left = space / 2
					}
				}
				l.add(strings.Repeat(" ", max(left, 0)+1), style{bg: bg})
				for _, s := range part.spans {
					if s.st.bg == 0 {
						s.st.bg = bg
					}
					l.add(s.text, s.st)
				}
				l.add(strings.Repeat(" ", max(space-left, 0)+1), style{bg: bg})
			}
			u.lines, u.w = append(u.lines, l), max(u.w, l.w)
		}
		if t.plain && k == 0 {
			l := line{spans: slices.Clone(rest.spans), w: rest.w}
			l.add(strings.Repeat("─", sum), style{fg: t.muted})
			u.lines = append(u.lines, l)
		}
		out = append(out, u)
	}
	return out
}

func (r *renderer) stackedTable(b mdparse.Block, rows [][]string, cells [][][]span, first, rest line, avail int) []unit {
	out := make([]unit, 0, len(rows))
	for k, row := range rows {
		w := r.wrapper()
		u := unit{start: k + 1, end: k + 1, links: r.doc.BlockLinks(mdparse.Block{Kind: mdparse.KTable, Header: row})}
		if k == 0 {
			u.start = 0
		}
		for c := range row {
			var ps []span
			if k > 0 {
				label := fmt.Sprintf("Column %d", c+1)
				if c < len(b.Header) && b.Header[c] != "" {
					label = mdparse.PlainText(b.Header[c], r.doc.Refs)
				}
				ps = append(ps, span{label + "  ", style{fg: r.t.muted, attr: bold}})
			}
			ps = append(ps, cells[k][c]...)
			for _, part := range w.wrap(ps, fixed(avail)) {
				head := rest
				if k == 0 && len(u.lines) == 0 {
					head = first
				}
				l := line{spans: slices.Clone(head.spans), w: head.w}
				l.append(part)
				u.lines = append(u.lines, l)
				u.w = max(u.w, l.w)
			}
		}
		u.plain = w.plain.String()
		out = append(out, u)
	}
	return out
}
