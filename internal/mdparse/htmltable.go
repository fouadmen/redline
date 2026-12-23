package mdparse

import (
	"strconv"
	"strings"
)

const (
	mostColumnsSpanned = 50
	mostRowsSpanned    = 1000
)

type htmlRow struct {
	cells    []string
	line     int
	isHeader bool
}

type htmlTableReader struct {
	refs         *Refs
	rows         []htmlRow
	aligns       []Align
	caption      string
	line         int
	cell         strings.Builder
	inCell       bool
	inHead       bool
	extraColumns int
	rowsLeft     map[int]int
	nested       int
}

func tableEnd(after string) int {
	depth := 1
	for i := 0; ; {
		at := indexFold(after[i:], "table")
		if at < 0 {
			return 0
		}
		i += at
		switch before := after[:i]; {
		case strings.HasSuffix(before, "</"):
			if depth--; depth > 0 {
				break
			}
			if end := strings.IndexByte(after[i:], '>'); end >= 0 {
				return i + end + 1
			}
			return 0
		case strings.HasSuffix(before, "<"):
			depth++
		}
		i += len("table")
	}
}

func (r *htmlReader) placeTable(source string, centered bool) {
	t := htmlTableReader{refs: r.doc.Refs, line: r.line, rowsLeft: map[int]int{}}
	t.read(source)
	last := r.line + strings.Count(source, "\n")
	if t.caption != "" {
		r.place(Block{Kind: KParagraph, Start: r.line, End: r.line, Text: "<em>" + t.caption + "</em>", Center: centered})
	}
	b := Block{Kind: KTable, Start: r.line, End: last, Center: centered, Detail: &Detail{Align: t.aligns}}
	for i, row := range t.rows {
		if len(row.cells) == 0 {
			continue
		}
		if i == 0 && row.isHeader {
			b.Header = row.cells
		} else {
			b.Rows = append(b.Rows, row.cells)
		}
		b.RowAt = append(b.RowAt, row.line)
	}
	if len(b.RowAt) > 0 {
		r.place(b)
	}
}

func (t *htmlTableReader) read(source string) {
	for source != "" {
		used := t.readToken(source)
		t.line += strings.Count(source[:used], "\n")
		source = source[used:]
	}
	t.endCell()
}

func (t *htmlTableReader) readToken(source string) (used int) {
	if source[0] == '<' {
		if used := scanDeclaration(source); used > 0 {
			return used
		}
		if used := scanTag(source, 0, false); used > 0 {
			tag := readTag(source[:used], t.refs)
			t.readTag(&tag, source[:used])
			return used
		}
	}
	used = 1
	for used < len(source) && source[used] != '<' {
		used++
	}
	text := escapeKeepingEntities(collapseSpaces(source[:used]))
	switch {
	case t.inCell:
		t.cell.WriteString(text)
	case len(t.rows) == 0:
		t.caption = strings.TrimSpace(t.caption + text)
	}
	return used
}

func (t *htmlTableReader) readTag(tag *tag, source string) {
	name := tag.lowerName
	switch {
	case name == "table":
		if tag.closes {
			t.nested--
		} else {
			t.nested++
		}
		t.breakLine()
	case t.nested > 0 && name == "tr":
		t.breakLine()
	case t.nested > 0 && (name == "td" || name == "th"):
		t.cell.WriteByte(' ')
	case name == "thead":
		t.endCell()
		t.inHead = !tag.closes
	case name == "tr":
		t.endCell()
		if !tag.closes {
			t.startRow()
		}
	case name == "td" || name == "th":
		t.endCell()
		if !tag.closes {
			t.startCell(tag)
		}
	case !t.inCell:
	case name == "li" && !tag.closes:
		t.breakLine()
		t.cell.WriteString("• ")
	case name == "br", name == "pre", htmlBlockTags[name]:
		t.breakLine()
	default:
		t.cell.WriteString(source)
	}
}

func (t *htmlTableReader) breakLine() {
	text := strings.TrimRight(t.cell.String(), " ")
	if t.inCell && text != "" && !strings.HasSuffix(text, "<br>") {
		t.cell.WriteString("<br>")
	}
}

func (t *htmlTableReader) startRow() {
	t.rows = append(t.rows, htmlRow{line: t.line, isHeader: true})
}

func (t *htmlTableReader) startCell(tag *tag) {
	if len(t.rows) == 0 {
		t.startRow()
	}
	row := &t.rows[len(t.rows)-1]
	for t.rowsLeft[len(row.cells)] > 0 {
		t.rowsLeft[len(row.cells)]--
		row.cells = append(row.cells, "")
	}
	column := len(row.cells)
	row.isHeader = row.isHeader && (tag.lowerName == "th" || t.inHead)
	t.inCell = true
	if span, err := strconv.Atoi(tag.attr("colspan")); err == nil && span > 1 {
		t.extraColumns = min(span-1, mostColumnsSpanned)
	}
	if span, err := strconv.Atoi(tag.attr("rowspan")); err == nil && span > 1 {
		t.rowsLeft[column] = min(span-1, mostRowsSpanned)
	}
	for len(t.aligns) <= column {
		t.aligns = append(t.aligns, AlignNone)
	}
	if t.aligns[column] == AlignNone {
		t.aligns[column] = map[string]Align{"center": AlignCenter, "right": AlignRight, "left": AlignLeft}[strings.ToLower(tag.attr("align"))]
	}
}

func (t *htmlTableReader) endCell() {
	if !t.inCell {
		return
	}
	row := &t.rows[len(t.rows)-1]
	row.cells = append(row.cells, trimBreaks(t.cell.String()))
	for ; t.extraColumns > 0; t.extraColumns-- {
		row.cells = append(row.cells, "")
	}
	t.cell.Reset()
	t.inCell = false
}
