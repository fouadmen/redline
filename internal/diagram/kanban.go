package diagram

import (
	"errors"
	"fmt"
	"strings"
)

const (
	maxCards        = 500
	narrowestColumn = 16
	widestColumn    = 30
)

type kanbanItem struct {
	text                       string
	ticket, assigned, priority string
}

type kanbanColumn struct {
	kanbanItem
	cards []kanbanItem
}

func readKanbanData(item *kanbanItem, data string) error {
	for _, m := range compiledOnFirstUse(dataField).FindAllStringSubmatch(data, -1) {
		value := label(strings.Trim(strings.TrimSpace(m[2]), `'`))
		switch m[1] {
		case "ticket":
			item.ticket = value
		case "assigned":
			item.assigned = value
		case "priority":
			item.priority = value
		case "label":
			item.text = value
		case "icon", "shape":
		default:
			return fmt.Errorf("a card has no field %q", m[1])
		}
	}
	return nil
}

func readKanbanItem(line string) (kanbanItem, error) {
	var item kanbanItem
	text, data, hasData := strings.Cut(line, "@{")
	text = strings.TrimSpace(text)
	item.text = label(mindmapText(text))
	if text == "" || strings.ContainsAny(text, "[](){}") && item.text == label(text) {
		return item, fmt.Errorf("can't read %q", line)
	}
	if !hasData {
		return item, nil
	}
	data, closed := strings.CutSuffix(strings.TrimSpace(data), "}")
	if !closed {
		return item, fmt.Errorf("can't read %q", line)
	}
	return item, readKanbanData(&item, data)
}

func parseKanban(src string) ([]kanbanColumn, error) {
	var board []kanbanColumn
	level, cards := -1, 0
	for i, line := range indentedLines(src) {
		t := strings.TrimSpace(line)
		if i == 0 {
			t = strings.TrimSpace(strings.TrimPrefix(t, "kanban"))
		}
		if t == "" || strings.HasPrefix(t, "::") {
			continue
		}
		t, _, _ = strings.Cut(t, ":::")
		item, err := readKanbanItem(t)
		if err != nil {
			return nil, err
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if level < 0 {
			level = indent
		}
		switch {
		case indent < level:
			return nil, fmt.Errorf("%q is indented less than the first column", t)
		case indent == level:
			board = append(board, kanbanColumn{kanbanItem: item})
		default:
			board[len(board)-1].cards = append(board[len(board)-1].cards, item)
		}
		if cards++; cards > maxCards {
			return nil, errors.New("this board is too big to draw")
		}
	}
	if len(board) == 0 {
		return nil, errors.New("this diagram is empty")
	}
	return board, nil
}

type boardLine struct {
	text string
	role Role
}

func (item kanbanItem) lines(w int, role Role) []boardLine {
	var out []boardLine
	add := func(text string, role Role) {
		if text == "" {
			return
		}
		for _, l := range wrapName(text, w, w) {
			out = append(out, boardLine{l, role})
		}
	}
	add(item.text, role)
	add(item.ticket, Muted)
	add(item.assigned, Muted)
	switch item.priority {
	case "":
	case "Very High":
		add("▲▲ Very High", Strong)
	case "High":
		add("▲ High", Strong)
	case "Low":
		add("▼ Low", Muted)
	case "Very Low":
		add("▼▼ Very Low", Muted)
	default:
		add(item.priority, Muted)
	}
	return out
}

type laidColumn struct {
	title []boardLine
	cards [][]boardLine
	h     int
}

func drawKanban(src string, maxW int) (*Canvas, error) {
	board, err := parseKanban(src)
	if err != nil {
		return nil, err
	}
	fit := max(min((maxW+1)/(narrowestColumn+1), len(board)), 1)
	rows := (len(board) + fit - 1) / fit
	perRow := (len(board) + rows - 1) / rows
	w := min(max((maxW-perRow+1)/perRow, narrowestColumn), widestColumn)
	laid := make([]laidColumn, len(board))
	for i, col := range board {
		l := laidColumn{title: col.lines(w-4, Strong), cards: make([][]boardLine, len(col.cards))}
		l.h = len(l.title) + 3
		for k, card := range col.cards {
			l.cards[k] = card.lines(w-6, Text)
			l.h += len(l.cards[k]) + 2
		}
		laid[i] = l
	}
	height := 0
	for from := 0; from < len(laid); from += perRow {
		tallest := 0
		for _, l := range laid[from:min(from+perRow, len(laid))] {
			tallest = max(tallest, l.h)
		}
		for i := from; i < min(from+perRow, len(laid)); i++ {
			laid[i].h = tallest
		}
		height += tallest + 1
	}
	c := newCanvas(perRow*(w+1)-1, height-1)
	y := 0
	for i, l := range laid {
		c.column(l, i%perRow*(w+1), y, w, laneHue(i))
		if i%perRow == perRow-1 {
			y += l.h + 1
		}
	}
	return c, nil
}

func (c *Canvas) column(l laidColumn, x, y, w int, hue int8) {
	c.tint(x, y, x+w-1, y+l.h-1, GroupTint, 0)
	c.box(x, y, x+w-1, y+l.h-1, "╭╮╰╯─│", Frame, 0)
	row := c.boardText(l.title, x, y+1, w, hue)
	for k := x + 1; k < x+w-1; k++ {
		c.put(k, row, "─", Frame, 0)
	}
	c.put(x, row, "├", Frame, 0)
	c.put(x+w-1, row, "┤", Frame, 0)
	row++
	for _, card := range l.cards {
		bottom := row + len(card) + 1
		c.tint(x+1, row, x+w-2, bottom, hue, 0)
		c.box(x+1, row, x+w-2, bottom, "╭╮╰╯─│", Border, hue)
		for k, line := range card {
			c.text(x+3, row+1+k, line.text, line.role, hue)
		}
		row = bottom + 1
	}
}

func (c *Canvas) boardText(lines []boardLine, x, y, w int, hue int8) int {
	for _, line := range lines {
		c.text(x+(w-width(line.text))/2, y, line.text, line.role, hue)
		y++
	}
	return y
}
