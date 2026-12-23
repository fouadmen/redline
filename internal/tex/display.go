package tex

import (
	"fmt"
	"strings"
)

type box struct {
	width       int
	above       int
	below       int
	scriptAbove int
	scriptBelow int

	firstPiece int
	lastPiece  int

	endsWithSmallScript bool
	endsWithTallBracket bool
}

func (b box) height() int { return b.above + 1 + b.below }

type piece struct {
	x, y  int
	cells int
	text  string
}

type painter struct {
	pieces []piece
	items  []item
	inline inlineWriter
	err    error
}

type extent struct{ above, below int }

func (e *extent) include(b box) {
	e.above = max(e.above, b.above)
	e.below = max(e.below, b.below)
}

func (p *painter) fail(format string, values ...any) {
	if p.err == nil {
		p.err = fmt.Errorf(format, values...)
	}
}

func (p *painter) put(x, y int, text string) {
	if text != "" {
		p.pieces = append(p.pieces, piece{x, y, cellsOf(text), text})
	}
}

func (p *painter) textBox(text string) box {
	start := len(p.pieces)
	p.put(0, 0, text)
	return p.boxSince(start, cellsOf(text), 0, 0)
}

func (p *painter) boxSince(firstPiece, width, above, below int) box {
	return box{width: width, above: above, below: below, firstPiece: firstPiece, lastPiece: len(p.pieces)}
}

func (p *painter) move(b box, right, down int) {
	if right == 0 && down == 0 {
		return
	}
	for i := b.firstPiece; i < b.lastPiece; i++ {
		p.pieces[i].x += right
		p.pieces[i].y += down
	}
}

func (p *painter) list(list []node, st style, around surroundings) box {
	firstPiece, firstItem := len(p.pieces), len(p.items)
	var trailing int
	p.items, trailing = arrange(p.items, list, st, around)
	p.layOut(firstItem, len(p.items))
	b := p.join(firstPiece, p.items[firstItem:])
	b.width += trailing
	p.items = p.items[:firstItem]
	return b
}

func (p *painter) layOut(from, to int) {
	var following extent
	for i := to - 1; i >= from; i-- {
		it := p.items[i]
		if it.node.loneBracket() != nil {
			continue
		}
		if it.left == relation {
			following = extent{}
		}
		b := p.node(it.node, it.style, following)
		p.items[i].box = b
		if it.left != relation {
			following.include(b)
		}
		if it.gap > 1 {
			following = extent{}
		}
	}
	for start := from; start < to; {
		end := start + 1
		for end < to && !p.items[end].node.startsTerm() {
			end++
		}
		p.layOutLoneBrackets(p.items[start:end])
		start = end
	}
}

func (n *node) startsTerm() bool { return n.class == relation && n.loneBracket() == nil }

func (p *painter) layOutLoneBrackets(items []item) {
	var term extent
	for _, it := range items {
		term.include(it.box)
	}
	for i, it := range items {
		if it.node.loneBracket() != nil {
			items[i].box = p.node(it.node, it.style, term)
		}
	}
}

func (p *painter) join(firstPiece int, items []item) box {
	var joined box
	for i := range items {
		it := &items[i]
		gap := it.gap
		if gap == 0 && joined.endsWithTallBracket && (it.left == ordinary || it.left == opening) {
			gap = 1
		}
		p.move(it.box, joined.width+gap, 0)
		width := joined.width + gap + it.box.width
		above, below := max(joined.above, it.box.above), max(joined.below, it.box.below)
		joined = it.box
		joined.width, joined.above, joined.below = width, above, below
	}
	joined.firstPiece, joined.lastPiece = firstPiece, len(p.pieces)
	return joined
}

func (p *painter) node(n *node, st style, following extent) box {
	switch n.kind {
	case symbol:
		if n.sign == integral {
			return p.integral(n, &node{}, &node{}, following)
		}
		return p.textBox(n.text)
	case group:
		return p.list(n.list, st, surroundings{})
	case scripts:
		return p.scripts(n, st, following)
	case fraction:
		return p.fraction(n, st)
	case root:
		return p.root(n, st)
	case accent:
		return p.accent(n, st)
	case stretch:
		return p.stretch(n, st)
	case fence:
		return p.fence(n, st)
	case loneBracket:
		return p.bracket([]rune(n.text)[0], following.above, following.below)
	case labelledArrow:
		return p.arrow(n)
	case framed:
		return p.framed(n, st)
	case struck:
		b := p.node(&n.list[0], st, following)
		for i := b.firstPiece; i < b.lastPiece; i++ {
			p.pieces[i].text = markAll(p.pieces[i].text, n.text)
		}
		return b
	case phantom:
		return p.phantom(n, st)
	case table:
		return p.table(n.grid)
	}
	p.fail("the formula has a part that can't be laid out")
	return box{}
}

func (p *painter) textInOneRow(n *node) (text string, ok bool) {
	p.inline.text = p.inline.text[:0]
	p.inline.err = nil
	p.inline.forScript = true
	p.inline.node(n, scriptStyle, alone)
	return string(p.inline.text), p.inline.err == nil
}

func (p *painter) smallScript(n *node, raised bool) (text string, ok bool) {
	p.inline.text = p.inline.text[:0]
	p.inline.err = nil
	p.inline.forScript = true
	p.inline.node(n, scriptStyle, alone)
	if p.inline.err != nil || !p.inline.turnIntoScript(0, raised) {
		return "", false
	}
	return string(p.inline.text), true
}

func (p *painter) scriptBox(n *node) box {
	if text, ok := p.textInOneRow(n); ok {
		return p.textBox(text)
	}
	return p.node(n, scriptStyle, extent{})
}

func (p *painter) scripts(n *node, st style, following extent) box {
	base, below, above := &n.list[scriptsBase], &n.list[scriptsBelow], &n.list[scriptsAbove]
	switch {
	case p.stacksLimits(n, st):
		return p.limits(base, below, above, st)
	case n.sign == integral && base.kind == symbol:
		return p.integral(base, below, above, following)
	}
	return p.withScripts(p.node(base, st, following), below, above)
}

func (p *painter) stacksLimits(n *node, st style) bool {
	switch {
	case n.is(limitsStacked):
		return true
	case n.is(limitsBeside) || n.sign != limitFunction && n.sign != bigSign:
		return false
	case st.stacksLimits:
		return true
	}
	return !p.fitsAsSmallScript(&n.list[scriptsBelow], false) || !p.fitsAsSmallScript(&n.list[scriptsAbove], true)
}

func (p *painter) fitsAsSmallScript(n *node, raised bool) bool {
	_, ok := p.smallScript(n, raised)
	return ok
}

func (p *painter) limits(base, below, above *node, st style) box {
	firstPiece := len(p.pieces)
	b := p.node(base, st, extent{})
	primes, raised := splitPrimes(above)
	if primes != "" {
		p.put(b.width, 0, primes)
		b.width += cellsOf(primes)
		b.lastPiece = len(p.pieces)
	}
	var over, under box
	if !raised.isEmpty() {
		over = p.scriptBox(raised)
	}
	if !below.isEmpty() {
		under = p.scriptBox(below)
	}
	width := max(b.width, over.width, under.width)
	extentAbove, extentBelow := b.above, b.below
	p.move(b, (width-b.width)/2, 0)
	if !raised.isEmpty() {
		p.move(over, (width-over.width)/2, -(b.above + 1 + over.below))
		extentAbove += over.height()
	}
	if !below.isEmpty() {
		p.move(under, (width-under.width)/2, b.below+1+under.above)
		extentBelow += under.height()
	}
	return p.boxSince(firstPiece, width, extentAbove, extentBelow)
}

func (p *painter) withScripts(base box, below, above *node) box {
	primes, raised := splitPrimes(above)
	b := base
	if primes != "" {
		p.put(b.width, b.scriptAbove, primes)
		b.width += cellsOf(primes)
	}
	mayBeSmallBelow := !base.endsWithSmallScript || base.scriptBelow != 0
	mayBeSmallAbove := !base.endsWithSmallScript || base.scriptAbove != 0
	if base.width == 0 {
		b, _ = p.raise(b, raised, b.width, mayBeSmallAbove)
		b, _ = p.lower(b, below, b.width, mayBeSmallBelow)
		return b
	}
	left := b.width
	b, isSmall := p.lower(b, below, left, mayBeSmallBelow)
	if isSmall && base.scriptAbove == base.scriptBelow {
		if _, fits := p.smallScript(raised, true); fits && mayBeSmallAbove {
			left = b.width
		}
	}
	b, _ = p.raise(b, raised, left, mayBeSmallAbove)
	return b
}

func (p *painter) lower(b box, script *node, left int, mayBeSmall bool) (lowered box, isSmall bool) {
	if script.isEmpty() {
		return b, false
	}
	if text, fits := p.smallScript(script, false); fits && mayBeSmall {
		p.put(left, b.scriptBelow, text)
		b.width = max(b.width, left+cellsOf(text))
		b.lastPiece = len(p.pieces)
		b.endsWithSmallScript = true
		return b, true
	}
	under := p.scriptBox(script)
	top := max(b.scriptBelow, 1)
	p.move(under, left, top+under.above)
	b.width = max(b.width, left+under.width)
	b.below = max(b.below, top+under.height()-1)
	b.lastPiece = len(p.pieces)
	return b, false
}

func (p *painter) raise(b box, script *node, left int, mayBeSmall bool) (raised box, isSmall bool) {
	if script.isEmpty() {
		b.lastPiece = len(p.pieces)
		return b, false
	}
	if text, fits := p.smallScript(script, true); fits && mayBeSmall {
		p.put(left, b.scriptAbove, text)
		b.width = max(b.width, left+cellsOf(text))
		b.lastPiece = len(p.pieces)
		b.endsWithSmallScript = true
		return b, true
	}
	over := p.scriptBox(script)
	bottom := min(b.scriptAbove, -1)
	p.move(over, left, bottom-over.below)
	b.width = max(b.width, left+over.width)
	b.above = max(b.above, over.height()-1-bottom)
	b.lastPiece = len(p.pieces)
	return b, false
}

func (p *painter) integral(sign, below, above *node, following extent) box {
	count := strings.Index("∫∬∭", sign.text)/len("∫") + 1
	hasBothLimits := !below.isEmpty() && !above.isEmpty()
	coversTallTerm := following.above > 0 && following.below > 0
	if !strings.Contains("∫∬∭", sign.text) || !hasBothLimits && !coversTallTerm {
		return p.withScripts(p.textBox(sign.text), below, above)
	}
	b := p.boxSince(len(p.pieces), count, 1, 1)
	p.put(0, -1, strings.Repeat("⌠", count))
	p.put(0, 0, strings.Repeat("⎮", count))
	p.put(0, 1, strings.Repeat("⌡", count))
	if !above.isEmpty() {
		over := p.scriptBox(above)
		p.move(over, count, -1-over.below)
		b.width = max(b.width, count+over.width)
		b.above = over.height()
	}
	if !below.isEmpty() {
		under := p.scriptBox(below)
		p.move(under, count, 1+under.above)
		b.width = max(b.width, count+under.width)
		b.below = under.height()
	}
	b.lastPiece = len(p.pieces)
	return b
}

func (p *painter) fraction(n *node, st style) box {
	if n.is(asOneCharacter) {
		text, _ := p.textInOneRow(n)
		if fits := isOneCharacter(text); fits {
			return p.textBox(text)
		}
	}
	firstPiece := len(p.pieces)
	part := style{tight: st.tight}
	top := p.node(&n.list[fractionTop], part, extent{})
	bottom := p.node(&n.list[fractionBottom], part, extent{})
	width := max(top.width, bottom.width)
	if !n.is(withoutBar) {
		width += 2
		p.put(0, 0, strings.Repeat("─", width))
	}
	p.move(top, (width-top.width)/2, -1-top.below)
	p.move(bottom, (width-bottom.width)/2, 1+bottom.above)
	b := p.boxSince(firstPiece, width, top.height(), bottom.height())
	b.scriptAbove, b.scriptBelow = -b.above, b.below
	if n.text == "" {
		return b
	}
	brackets := []rune(n.text)
	return p.surround(b, brackets[0], brackets[1])
}

func (p *painter) surround(inside box, left, right rune) box {
	open := p.bracket(left, inside.above, inside.below)
	closing := p.bracket(right, inside.above, inside.below)
	p.move(inside, open.width, 0)
	p.move(closing, open.width+inside.width, 0)
	b := p.boxSince(inside.firstPiece, open.width+inside.width+closing.width, inside.above, inside.below)
	b.scriptAbove, b.scriptBelow = -b.above, b.below
	b.endsWithTallBracket = b.height() > 1
	return b
}

func (p *painter) root(n *node, st style) box {
	firstPiece := len(p.pieces)
	body := p.node(&n.list[rootBody], style{tight: st.tight}, extent{})
	var index box
	if !n.list[rootIndex].isEmpty() {
		index = p.rootIndex(&n.list[rootIndex], body)
	}
	if body.height() == 1 {
		return p.lowRoot(firstPiece, body, index)
	}
	return p.tallRoot(firstPiece, body, index)
}

func (p *painter) rootIndex(n *node, body box) box {
	if text, ok := p.smallScript(n, true); ok {
		index := p.textBox(text)
		if body.height() > 1 {
			p.move(index, 0, body.below-1)
		}
		return index
	}
	index := p.scriptBox(n)
	p.move(index, 0, body.below-1-index.below)
	index.above += 1 - body.below + index.below
	return index
}

func (p *painter) lowRoot(firstPiece int, body, index box) box {
	p.put(index.width, 0, "√")
	p.put(index.width+1, -1, strings.Repeat("_", body.width))
	p.move(body, index.width+1, 0)
	return p.boxSince(firstPiece, index.width+1+body.width, max(1, index.above), 0)
}

func (p *painter) tallRoot(firstPiece int, body, index box) box {
	left := max(0, index.width-1)
	height := body.height()
	p.put(left, body.below, "╲")
	for i := range height {
		p.put(left+1+i, body.below-i, "╱")
	}
	bodyLeft := left + 1 + height
	p.put(bodyLeft, -body.above-1, strings.Repeat("_", body.width))
	p.move(body, bodyLeft, 0)
	b := p.boxSince(firstPiece, bodyLeft+body.width, max(body.above+1, index.above), body.below)
	b.scriptAbove, b.scriptBelow = -body.above, body.below
	return b
}

func (p *painter) loneLetter(b box) *piece {
	if b.width != 1 || b.height() != 1 || b.lastPiece != b.firstPiece+1 {
		return nil
	}
	return &p.pieces[b.firstPiece]
}

func (p *painter) accent(n *node, st style) box {
	design := accents[n.design]
	b := p.node(&n.list[0], st, extent{})
	if letter := p.loneLetter(b); letter != nil && design.onLetter != combiningArrow {
		if marked, ok := withMark(letter.text, design.onLetter); ok {
			letter.text = marked
			return b
		}
	}
	return p.withLine(b, design.aboveAll, false)
}

func (p *painter) stretch(n *node, st style) box {
	design := stretches[n.design]
	b := p.node(&n.list[0], st, extent{})
	if letter := p.loneLetter(b); letter != nil {
		if marked, ok := design.onOneLetter(letter.text); ok {
			letter.text = marked
			return b
		}
	}
	return p.withLine(b, design.line.drawn(b.width), design.below)
}

func (p *painter) withLine(b box, line string, below bool) box {
	lineWidth := cellsOf(line)
	width := max(b.width, lineWidth)
	p.move(b, (width-b.width)/2, 0)
	lined := b
	lined.width = width
	if below {
		p.put((width-lineWidth)/2, b.below+1, line)
		lined.below++
	} else {
		p.put((width-lineWidth)/2, -b.above-1, line)
		lined.above++
	}
	lined.lastPiece = len(p.pieces)
	return lined
}

func (p *painter) fence(n *node, st style) box {
	firstPiece := len(p.pieces)
	parts := make([]box, len(n.list))
	var inside extent
	for i := range n.list {
		parts[i] = p.list(n.list[i].list, st, surroundings{})
		inside.include(parts[i])
	}
	isTall := inside.above+inside.below > 0
	width, i := 0, 0
	for _, r := range n.text {
		bracket := p.bracket(r, inside.above, inside.below)
		pad := 0
		if isTall && r != nullBracket && holdsOnlyTable(n) {
			pad = 1
		}
		if i > 0 {
			width += pad
		}
		p.move(bracket, width, 0)
		width += bracket.width
		if i < len(parts) {
			width += pad
			p.move(parts[i], width, 0)
			width += parts[i].width
		}
		i++
	}
	b := p.boxSince(firstPiece, width, inside.above, inside.below)
	b.scriptAbove, b.scriptBelow = -b.above, b.below
	b.endsWithTallBracket = isTall
	return b
}

func holdsOnlyTable(n *node) bool {
	return len(n.list) == 1 && len(n.list[0].list) == 1 && n.list[0].list[0].kind == table
}

func (p *painter) arrow(n *node) box {
	firstPiece := len(p.pieces)
	above, below := &n.list[arrowAbove], &n.list[arrowBelow]
	var over, under box
	if !above.isEmpty() {
		over = p.scriptBox(above)
	}
	if !below.isEmpty() {
		under = p.scriptBox(below)
	}
	line := labelledArrows[n.design].line
	labelWidth := max(over.width, under.width)
	width := max(3, labelWidth+2)
	if line.fill == "" {
		width = max(1, labelWidth)
	}
	drawn := line.drawn(width)
	p.put((width-cellsOf(drawn))/2, 0, drawn)
	b := box{width: width}
	if !above.isEmpty() {
		p.move(over, (width-over.width)/2, -1-over.below)
		b.above = over.height()
	}
	if !below.isEmpty() {
		p.move(under, (width-under.width)/2, 1+under.above)
		b.below = under.height()
	}
	return p.boxSince(firstPiece, width, b.above, b.below)
}

func (p *painter) framed(n *node, st style) box {
	inside := p.node(&n.list[0], st, extent{})
	width := inside.width + 4
	p.move(inside, 2, 0)
	top, bottom := -inside.above-1, inside.below+1
	p.put(0, top, line{"┌", "─", "", "┐"}.drawn(width))
	p.put(0, bottom, line{"└", "─", "", "┘"}.drawn(width))
	for y := top + 1; y < bottom; y++ {
		p.put(0, y, "│")
		p.put(width-1, y, "│")
	}
	return p.boxSince(inside.firstPiece, width, inside.above+1, inside.below+1)
}

func (p *painter) phantom(n *node, st style) box {
	b := p.node(&n.list[0], st, extent{})
	p.pieces = p.pieces[:b.firstPiece]
	b.lastPiece = b.firstPiece
	if n.is(withoutWidth) {
		b.width = 0
	}
	if n.is(withoutHeight) {
		b.above, b.below, b.scriptAbove, b.scriptBelow = 0, 0, 0, 0
	}
	return b
}
