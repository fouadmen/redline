package tex

import "slices"

const (
	continuationIndent = 4
	gapBeforeTag       = 4
)

func (p *painter) formula(g *grid, maxWidth int) box {
	if len(g.rows) > 1 {
		return p.table(g)
	}
	line, tag := g.rows[0][0], g.tags[0]
	for len(line) == 1 && line[0].kind == table && line[0].grid.isSingleLine() && tag.isEmpty() {
		inside := line[0].grid
		line, tag = inside.onlyLine(), inside.tags[0]
	}
	if tag.isEmpty() {
		return p.brokenLine(line, maxWidth)
	}
	tagBox := p.list(tag.list, textStyle, surroundings{})
	b := p.brokenLine(line, maxWidth-tagBox.width-gapBeforeTag)
	p.move(tagBox, b.width+gapBeforeTag, 0)
	b.width += gapBeforeTag + tagBox.width
	return b
}

func (g *grid) isSingleLine() bool {
	return len(g.rows) == 1 && (g.kind == linesGrid || g.kind == alignedGrid && len(g.rows[0]) <= 2)
}

func (g *grid) onlyLine() []node {
	if len(g.rows[0]) == 1 {
		return g.rows[0][0]
	}
	return slices.Concat(g.rows[0]...)
}

func (p *painter) brokenLine(line []node, maxWidth int) box {
	firstPiece := len(p.pieces)
	p.items, _ = arrange(p.items[:0], line, displayStyle, surroundings{})
	count := len(p.items)
	p.layOut(0, count)
	items := p.items[:count]
	if fits(items, maxWidth) {
		return p.join(firstPiece, items)
	}
	breaker := newLineBreaker(items, maxWidth)
	var broken box
	for start := 0; start < count; {
		end := breaker.endOfLine(start)
		indent := breaker.indentOf(start)
		items[start].gap = 0
		row := p.join(firstPiece, items[start:end])
		down := 0
		if start == 0 {
			broken.above = row.above
		} else {
			down = broken.below + 1 + row.above
			if broken.below > 0 || row.height() > 1 {
				down++
			}
		}
		for _, it := range items[start:end] {
			p.move(it.box, indent, down)
		}
		broken.width = max(broken.width, indent+row.width)
		broken.below = down + row.below
		start = end
	}
	broken.firstPiece, broken.lastPiece = firstPiece, len(p.pieces)
	return broken
}

func fits(items []item, maxWidth int) bool {
	width := 0
	for i, it := range items {
		width += it.box.width
		if i > 0 {
			width += it.gap
		}
		if width > maxWidth {
			return false
		}
	}
	return true
}

type lineBreaker struct {
	items          []item
	maxWidth       int
	depths         []int
	firstRelation  int
	relationIndent int
}

func newLineBreaker(items []item, maxWidth int) lineBreaker {
	b := lineBreaker{items: items, maxWidth: maxWidth, depths: make([]int, len(items)), firstRelation: -1}
	depth, width := 0, 0
	for i, it := range items {
		if it.right == closing && it.left == closing {
			depth = max(0, depth-1)
		}
		b.depths[i] = depth
		if it.left == opening && it.right == opening {
			depth++
		}
		width += it.gap
		if b.firstRelation < 0 && it.left == relation && depth == 0 {
			b.firstRelation = i
			if width <= maxWidth/2 {
				b.relationIndent = width
			}
		}
		width += it.box.width
	}
	return b
}

func (b lineBreaker) indentOf(start int) int {
	switch {
	case start == 0:
		return 0
	case b.items[start].left == relation && b.depths[start] == 0:
		return b.relationIndent
	case b.firstRelation >= 0 && b.firstRelation < start && b.relationIndent > 0:
		return b.relationIndent + b.items[b.firstRelation].box.width + 1
	}
	return continuationIndent
}

func (b lineBreaker) endOfLine(start int) int {
	room := b.maxWidth - b.indentOf(start)
	if end := b.nextRelation(start); b.continuesASide(start) && end > 0 && fits(b.items[start:end], room) {
		return end
	}
	if fits(b.items[start:], room) {
		return len(b.items)
	}
	for _, allowed := range []func(int) bool{b.isRelation, b.isOperator, b.isInsideBrackets} {
		if end := b.lastFitting(start, allowed); end > 0 {
			return end
		}
	}
	for i := start + 1; i < len(b.items); i++ {
		if b.isRelation(i) || b.isOperator(i) {
			return i
		}
	}
	return len(b.items)
}

func (b lineBreaker) continuesASide(start int) bool {
	return start > 0 && b.items[start].left != relation
}

func (b lineBreaker) nextRelation(start int) int {
	for i := start + 1; i < len(b.items); i++ {
		if b.isRelation(i) {
			return i
		}
	}
	return 0
}

func (b lineBreaker) isRelation(i int) bool {
	followsShortSide := i == b.firstRelation && b.relationIndent > 0
	return b.items[i].left == relation && b.depths[i] == 0 && !followsShortSide
}

func (b lineBreaker) isOperator(i int) bool { return b.items[i].left == binary && b.depths[i] == 0 }

func (b lineBreaker) isInsideBrackets(i int) bool {
	return b.depths[i] > 0 && (b.items[i].left == binary || b.items[i].left == relation)
}

func (b lineBreaker) lastFitting(start int, allowed func(int) bool) int {
	width, last := b.indentOf(start), 0
	for i := start; i < len(b.items); i++ {
		if i > start {
			if allowed(i) {
				last = i
			}
			width += b.items[i].gap
		}
		width += b.items[i].box.width
		if width > b.maxWidth {
			break
		}
	}
	return last
}
