package tui

import (
	"encoding/csv"
	"fmt"
	"slices"
	"strings"

	"redline/internal/mdparse"
)

type tableShape struct {
	block     *mdparse.Block
	rows      [][]string
	hasHeader bool
	widths    []int
	stacked   bool
	room      int
}

func (r *renderer) tableOf(b *mdparse.Block) *mdparse.Block {
	if b.Kind == mdparse.KTable {
		return b
	}
	if b.Kind != mdparse.KCode {
		return nil
	}
	separator := map[string]rune{"csv": ',', "tsv": '\t'}[strings.ToLower(b.Lang)]
	if separator == 0 {
		return nil
	}
	return tableFromSeparatedValues(b, separator)
}

func tableFromSeparatedValues(b *mdparse.Block, separator rune) *mdparse.Block {
	reader := csv.NewReader(strings.NewReader(strings.Join(b.Code, "\n")))
	reader.Comma, reader.FieldsPerRecord, reader.LazyQuotes = separator, -1, true
	table := &mdparse.Block{Kind: mdparse.KTable, Start: b.Start, End: b.End, Path: b.Path, Detail: &mdparse.Detail{}}
	for {
		record, err := reader.Read()
		if err != nil {
			break
		}
		for i := range record {
			record[i] = mdparse.Escape(strings.TrimSpace(record[i]))
		}
		line, _ := reader.FieldPos(0)
		table.RowAt = append(table.RowAt, b.Start+line)
		table.Rows = append(table.Rows, record)
	}
	if len(table.Rows) < 2 {
		return nil
	}
	table.Header, table.Rows = table.Rows[0], table.Rows[1:]
	return table
}

func (s *tableShape) lineOf(row int) int {
	if s.block.RowAt != nil {
		return s.block.RowAt[row]
	}
	if row == 0 {
		return s.block.Start
	}
	return s.block.Start + row + 1
}

func (s *tableShape) lastLineOf(row int) int {
	switch {
	case row+1 == len(s.rows):
		return max(s.block.End, s.lineOf(row))
	case s.block.RowAt == nil && row == 0:
		return s.block.Start + 1
	}
	return max(s.lineOf(row+1)-1, s.lineOf(row))
}

func (r *renderer) newTableShape(b *mdparse.Block, room int) (*tableShape, [][]int) {
	s := &tableShape{block: b, hasHeader: b.Header != nil, rows: b.Rows, room: room}
	if s.hasHeader {
		s.rows = slices.Concat([][]string{b.Header}, b.Rows)
	}
	columns := 0
	for _, row := range s.rows {
		columns = max(columns, len(row))
	}
	s.widths = slices.Repeat([]int{1}, columns)
	cellWidths := make([][]int, len(s.rows))
	for i, row := range s.rows {
		cellWidths[i] = make([]int, columns)
		for c, cell := range row {
			cellWidths[i][c] = longestLine(r.inline(cell, style{}))
			s.widths[c] = max(s.widths[c], cellWidths[i][c])
		}
	}
	s.fit()
	return s, cellWidths
}

func longestLine(spans []span) int {
	longest, current := 0, 0
	for _, s := range spans {
		if s.text == "\n" {
			current = 0
			continue
		}
		current += width(s.text)
		longest = max(longest, current)
	}
	return longest
}

func (s *tableShape) total() int {
	total := 0
	for _, w := range s.widths {
		total += w + 2
	}
	return total
}

func (s *tableShape) fit() {
	const narrowestColumn = 4
	excess := s.total() - s.room
	if excess <= 0 {
		return
	}
	if len(s.widths)*narrowestColumn > s.room {
		s.stacked = true
		return
	}
	for excess > 0 {
		widest, second := 0, 0
		for c, w := range s.widths {
			if w > s.widths[widest] {
				widest = c
			}
		}
		for c, w := range s.widths {
			if c != widest {
				second = max(second, min(w, s.widths[widest]))
			}
		}
		less := min(max(s.widths[widest]-second, 1), excess)
		s.widths[widest] -= less
		excess -= less
	}
}

func (r *renderer) measureTable(units []unit, base unit, b *mdparse.Block) []unit {
	room := r.roomInside(b)
	s, cellWidths := r.newTableShape(b, room.wide)
	underline := 0
	if r.t.plain && s.hasHeader {
		underline = 1
	}
	for row, cells := range s.rows {
		u := base
		u.table, u.row, u.start, u.end = s, row, s.lineOf(row), s.lastLineOf(row)
		if s.stacked {
			lines := r.drawStackedRow(s, row, room.wide)
			u.rows, u.w = len(lines), widest(lines)+room.indent
			units = append(units, u)
			continue
		}
		u.rows, u.w = 1, s.total()+room.indent
		for c, cell := range cells {
			if cellWidths[row][c] > s.widths[c] || strings.Contains(cell, "<br") {
				text, _ := joinSpans(r.inline(cell, style{}))
				u.rows = max(u.rows, countRows(text, fixed(s.widths[c])))
			}
		}
		if row == 0 {
			u.rows += underline
		}
		units = append(units, u)
	}
	return units
}

func (r *renderer) drawRow(u *unit) []line {
	s := u.table
	var lines []line
	if s.stacked {
		lines = r.drawStackedRow(s, u.row, s.room)
	} else {
		lines = r.drawGridRow(s, u.row)
	}
	first := r.prefix(s.block, u.row == 0)
	return behind(first, r.prefix(s.block, false), lines)
}

func (r *renderer) cellTextStyle(s *tableShape, row int) style {
	if row == 0 && s.hasHeader {
		return style{fg: r.t.gold, attr: bold}
	}
	return r.base()
}

func (r *renderer) rowBackground(s *tableShape, row int) color {
	switch {
	case row == 0 && s.hasHeader:
		return r.t.band
	case row%2 == 0:
		return r.t.stripe
	}
	return 0
}

func (r *renderer) drawGridRow(s *tableShape, row int) []line {
	cells := make([][]line, len(s.widths))
	height := 1
	for c := range cells {
		if c < len(s.rows[row]) {
			cells[c] = r.wrap(r.inline(s.rows[row][c], r.cellTextStyle(s, row)), s.widths[c])
			height = max(height, len(cells[c]))
		}
	}
	bg := r.rowBackground(s, row)
	lines := make([]line, height)
	for y := range lines {
		for c, cell := range cells {
			var part line
			if y < len(cell) {
				part = cell[y]
			}
			space := max(s.widths[c]-part.w, 0)
			left := s.spaceBefore(c, space)
			lines[y].add(strings.Repeat(" ", left+1), style{bg: bg})
			lines[y].append(part.over(bg, 0))
			lines[y].add(strings.Repeat(" ", space-left+1), style{bg: bg})
		}
	}
	if r.t.plain && s.hasHeader && row == 0 {
		lines = append(lines, text(strings.Repeat("─", s.total()), style{fg: r.t.muted}))
	}
	return lines
}

func (s *tableShape) spaceBefore(column, space int) int {
	if column < len(s.block.Align) {
		switch s.block.Align[column] {
		case mdparse.AlignRight:
			return space
		case mdparse.AlignCenter:
			return space / 2
		}
	}
	return 0
}

func (r *renderer) drawStackedRow(s *tableShape, row, room int) []line {
	isHeader := row == 0 && s.hasHeader
	var lines []line
	for c, cell := range s.rows[row] {
		var spans []span
		if !isHeader {
			label := fmt.Sprintf("Column %d", c+1)
			if s.hasHeader && c < len(s.rows[0]) && s.rows[0][c] != "" {
				label = mdparse.PlainText(s.rows[0][c], r.book.Refs)
			}
			spans = append(spans, span{label + "  ", style{fg: r.t.muted, attr: bold}})
		}
		spans = append(spans, r.inline(cell, r.cellTextStyle(s, row))...)
		lines = append(lines, r.wrap(spans, room)...)
	}
	if len(lines) == 0 {
		return []line{{}}
	}
	return lines
}
