// Package tex lays out TeX math as text for a terminal.
package tex

import (
	"errors"
	"sort"
)

type Box struct {
	W, Base int
	Rows    []string
}

func Inline(src string) (string, error) {
	formula, err := parse(src)
	if err != nil {
		return "", err
	}
	return inlineRow(formula)
}

func Display(src string, maxW int) (*Box, error) {
	formula, err := parse(src)
	if err != nil {
		return nil, err
	}
	p := painter{pieces: make([]piece, 0, 32), items: make([]item, 0, 16)}
	b := p.formula(formula, maxW)
	if p.err != nil {
		return nil, p.err
	}
	return p.paint(b)
}

const maxCells = 1 << 18

func (p *painter) paint(b box) (*Box, error) {
	if len(p.pieces) == 0 {
		return nil, errors.New("the formula shows nothing")
	}
	left, right := p.pieces[0].x, 0
	for _, piece := range p.pieces {
		left = min(left, piece.x)
		right = max(right, piece.x+piece.cells)
	}
	painted := &Box{W: right - left, Base: b.above, Rows: make([]string, b.height())}
	if painted.W*len(painted.Rows) > maxCells {
		return nil, errors.New("the formula is too large")
	}
	sort.Sort(inReadingOrder(p.pieces))
	canvas := make([]byte, 0, (painted.W+4)*len(painted.Rows))
	rowEnds := make([]int, len(painted.Rows))
	next := 0
	for row := range painted.Rows {
		x := left
		for ; next < len(p.pieces) && p.pieces[next].y == row-b.above; next++ {
			piece := p.pieces[next]
			if piece.x < x {
				return nil, errors.New("two parts of the formula collide")
			}
			canvas = appendSpaces(canvas, piece.x-x)
			canvas = append(canvas, piece.text...)
			x = piece.x + piece.cells
		}
		canvas = appendSpaces(canvas, right-x)
		rowEnds[row] = len(canvas)
	}
	if next < len(p.pieces) {
		return nil, errors.New("a part of the formula falls outside its rows")
	}
	text, start := string(canvas), 0
	for row, end := range rowEnds {
		painted.Rows[row] = text[start:end]
		if cellsOf(painted.Rows[row]) != painted.W {
			return nil, errors.New("the formula has characters that don't fit the grid")
		}
		start = end
	}
	return painted, nil
}

type inReadingOrder []piece

func (p inReadingOrder) Len() int      { return len(p) }
func (p inReadingOrder) Swap(i, j int) { p[i], p[j] = p[j], p[i] }
func (p inReadingOrder) Less(i, j int) bool {
	return p[i].y < p[j].y || p[i].y == p[j].y && p[i].x < p[j].x
}

func appendSpaces(canvas []byte, count int) []byte {
	for range count {
		canvas = append(canvas, ' ')
	}
	return canvas
}
