package tex

import "strings"

const maxTableCells = 10_000

type tableLayout struct {
	*painter
	grid       *grid
	columns    int
	cells      []box
	widths     []int
	lefts      []int
	extents    []extent
	baseRows   []int
	ruleColumn []int
	ruleRow    []int
	width      int
	height     int
}

func (p *painter) table(g *grid) box {
	firstPiece := len(p.pieces)
	columns := max(0, len(g.columnRules)-1)
	for _, row := range g.rows {
		columns = max(columns, len(row))
	}
	if columns*len(g.rows) > maxTableCells {
		p.fail("the table is too large")
		return box{}
	}
	t := tableLayout{
		painter:  p,
		grid:     g,
		columns:  columns,
		cells:    make([]box, columns*len(g.rows)),
		widths:   make([]int, columns),
		lefts:    make([]int, columns),
		extents:  make([]extent, len(g.rows)),
		baseRows: make([]int, len(g.rows)),
	}
	t.layOutCells()
	t.placeColumns()
	t.placeRows()
	base := (t.height - 1) / 2
	t.moveCells(base)
	t.drawRules(base)
	t.addTags(base)
	return p.boxSince(firstPiece, t.width, base, max(0, t.height-1-base))
}

func (t *tableLayout) cell(row, column int) *box { return &t.cells[row*t.columns+column] }

func (t *tableLayout) layOutCells() {
	for r, row := range t.grid.rows {
		before := none
		for c, list := range row {
			b := t.list(list, t.grid.style, t.grid.surroundingsOf(c, len(row), before))
			before = lastClass(list, before)
			*t.cell(r, c) = b
			t.widths[c] = max(t.widths[c], b.width)
			t.extents[r].include(b)
		}
	}
}

func (g *grid) joinsNextColumn(column int) bool {
	return g.kind == alignedWithoutGapsGrid || g.kind == alignedGrid && column%2 == 0
}

func (g *grid) surroundingsOf(column, columns int, before class) surroundings {
	var around surroundings
	if column > 0 && g.joinsNextColumn(column-1) {
		around.before = before
	}
	if column+1 < columns && g.joinsNextColumn(column) {
		around.after = ordinary
	}
	return around
}

func lastClass(list []node, before class) class {
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].kind == space || list[i].kind == styleSwitch {
			continue
		}
		_, right := list[i].sides()
		switch right {
		case relation, binary, punctuation, operator, inner:
			return opening
		}
		return right
	}
	return max(before, ordinary)
}

func (t *tableLayout) placeColumns() {
	t.ruleColumn = make([]int, 0, len(t.grid.columnRules))
	x := t.placeColumnRule(0, 0)
	for c := range t.columns {
		if c > 0 {
			x += t.grid.gapBefore(c)
			x = t.placeColumnRule(c, x)
		}
		t.lefts[c] = x
		x += t.widths[c]
	}
	if len(t.grid.columnRules) > t.columns && t.grid.columnRules[t.columns] != noRule {
		t.ruleColumn = append(t.ruleColumn, x+1)
		x += 2
	}
	t.width = x
}

func (t *tableLayout) placeColumnRule(column, x int) int {
	if column >= len(t.grid.columnRules) || t.grid.columnRules[column] == noRule {
		return x
	}
	if column == 0 {
		t.ruleColumn = append(t.ruleColumn, 0)
		return 2
	}
	t.ruleColumn = append(t.ruleColumn, x-1)
	return x + 1
}

func (g *grid) gapBefore(column int) int {
	switch {
	case g.joinsNextColumn(column - 1):
		return 0
	case g.kind == alignedGrid:
		return 4
	case g.style.tight:
		return 1
	}
	return 2
}

func (t *tableLayout) placeRows() {
	y := 0
	for r := range t.grid.rows {
		if rule := t.grid.ruleBefore(r); rule != noRule {
			t.ruleRow = append(t.ruleRow, y)
			y++
		} else if r > 0 && t.leavesBlankRowBefore(r) {
			y++
		}
		t.baseRows[r] = y + t.extents[r].above
		y += t.extents[r].above + 1 + t.extents[r].below
	}
	if t.grid.ruleBefore(len(t.grid.rows)) != noRule {
		t.ruleRow = append(t.ruleRow, y)
		y++
	}
	t.height = y
}

func (g *grid) ruleBefore(row int) byte {
	if row >= len(g.rowRules) {
		return noRule
	}
	return g.rowRules[row]
}

func (t *tableLayout) leavesBlankRowBefore(row int) bool {
	if t.grid.kind == limitLinesGrid {
		return false
	}
	isTall := func(e extent) bool { return e.above+e.below > 0 }
	return t.grid.spreadsPairs && len(t.grid.rows) == 2 || isTall(t.extents[row-1]) || isTall(t.extents[row])
}

func (t *tableLayout) moveCells(base int) {
	for r, row := range t.grid.rows {
		for c := range row {
			b := t.cell(r, c)
			spare := t.widths[c] - b.width
			switch t.grid.alignmentOf(c) {
			case 'l':
				spare = 0
			case 'c':
				spare = (spare + 1) / 2
			}
			t.move(*b, t.lefts[c]+spare, t.baseRows[r]-base)
		}
	}
}

func (g *grid) alignmentOf(column int) byte {
	if g.kind == alignedGrid || g.kind == alignedWithoutGapsGrid {
		return g.columns[column%len(g.columns)]
	}
	return g.columns[min(column, len(g.columns)-1)]
}

func (t *tableLayout) drawRules(base int) {
	for y := range t.height {
		if !t.isRuleRow(y) {
			for i, x := range t.ruleColumn {
				t.put(x, y-base, verticalRule(t.columnRuleStyle(i)))
			}
			continue
		}
		var b strings.Builder
		for x := range t.width {
			b.WriteString(t.ruleSignAt(x, y))
		}
		t.put(0, y-base, b.String())
	}
}

func (t *tableLayout) isRuleRow(y int) bool {
	for _, row := range t.ruleRow {
		if row == y {
			return true
		}
	}
	return false
}

func (t *tableLayout) columnRuleStyle(index int) byte {
	for _, rule := range []byte(t.grid.columnRules) {
		if rule == noRule {
			continue
		}
		if index == 0 {
			return rule
		}
		index--
	}
	return noRule
}

func verticalRule(style byte) string {
	switch style {
	case doubleRule:
		return "║"
	case dashedRule:
		return "┊"
	}
	return "│"
}

func (t *tableLayout) rowRuleStyle(y int) byte {
	index := 0
	for _, row := range t.ruleRow {
		if row < y {
			index++
		}
	}
	for _, rule := range []byte(t.grid.rowRules) {
		if rule == noRule {
			continue
		}
		if index == 0 {
			return rule
		}
		index--
	}
	return noRule
}

func (t *tableLayout) ruleSignAt(x, y int) string {
	crossesColumn := false
	for _, column := range t.ruleColumn {
		crossesColumn = crossesColumn || column == x
	}
	style := t.rowRuleStyle(y)
	if !crossesColumn {
		switch style {
		case dashedRule:
			return "╌"
		case doubleRule:
			return "═"
		}
		return "─"
	}
	row, column := 1, 1
	switch y {
	case 0:
		row = 0
	case t.height - 1:
		row = 2
	}
	switch x {
	case 0:
		column = 0
	case t.width - 1:
		column = 2
	}
	signs := [3][3]string{{"┌", "┬", "┐"}, {"├", "┼", "┤"}, {"└", "┴", "┘"}}
	if style == doubleRule {
		signs = [3][3]string{{"╒", "╤", "╕"}, {"╞", "╪", "╡"}, {"╘", "╧", "╛"}}
	}
	return signs[row][column]
}

func (t *tableLayout) addTags(base int) {
	left := t.width + gapBeforeTag
	for r := range t.grid.rows {
		if t.grid.tags[r].isEmpty() {
			continue
		}
		b := t.list(t.grid.tags[r].list, textStyle, surroundings{})
		t.move(b, left, t.baseRows[r]-base)
		t.width = max(t.width, left+b.width)
	}
}
