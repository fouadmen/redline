package tex

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

type inlineWriter struct {
	text      []byte
	items     []item
	forScript bool
	err       error
}

type neighbours struct {
	left, right  class
	touchesRight bool
}

var alone = neighbours{left: opening, right: closing}

func (w *inlineWriter) fail(format string, values ...any) {
	if w.err == nil {
		w.err = fmt.Errorf(format, values...)
	}
}

func (w *inlineWriter) write(text string) { w.text = append(w.text, text...) }

func (w *inlineWriter) writeSpaces(count int) {
	for range count {
		w.text = append(w.text, ' ')
	}
}

func (w *inlineWriter) list(list []node, st style, around neighbours) {
	start := len(w.items)
	var trailing int
	w.items, trailing = arrange(w.items, list, st, surroundings{inOneRow: true})
	end := len(w.items)
	for i := start; i < end && w.err == nil; i++ {
		it := w.items[i]
		here := around
		if i > start {
			here.left = leftNeighbour(&w.items[i-1])
		}
		if i+1 < end {
			next := &w.items[i+1]
			here.right = rightNeighbour(next)
			here.touchesRight = next.gap == 0
		}
		w.writeSpaces(it.gap)
		w.node(it.node, it.style, here)
	}
	w.writeSpaces(trailing)
	w.items = w.items[:start]
}

func leftNeighbour(it *item) class {
	if it.node.innermostBase().isBar() || it.isUnarySign() || it.node.sign > function {
		return opening
	}
	return it.right
}

func rightNeighbour(it *item) class {
	if it.node.innermostBase().isBar() {
		return closing
	}
	return it.left
}

func (around neighbours) standsFree() bool {
	switch around.left {
	case binary, relation, opening, punctuation:
	default:
		return false
	}
	switch around.right {
	case binary, relation, closing, punctuation:
		return true
	}
	return false
}

func (around neighbours) runsIntoNext() bool {
	return around.touchesRight && (around.right == ordinary || around.right == operator || around.right == inner)
}

func (w *inlineWriter) node(n *node, st style, around neighbours) {
	switch n.kind {
	case symbol, loneBracket:
		w.write(n.text)
	case group:
		w.list(n.list, st, around)
	case scripts:
		w.scripts(n, st, around)
	case fraction:
		w.fraction(n, around)
	case root:
		w.root(n, around)
	case accent:
		w.accent(n, st)
	case stretch:
		w.stretch(n, st)
	case fence:
		w.fence(n, st)
	case labelledArrow:
		w.arrow(n)
	case framed:
		w.framed(n, st)
	case struck:
		start := len(w.text)
		w.node(&n.list[0], st, around)
		w.replaceFrom(start, markAll(string(w.text[start:]), n.text))
	case phantom:
		start := len(w.text)
		w.node(&n.list[0], st, alone)
		room := cellsOf(string(w.text[start:]))
		w.text = w.text[:start]
		if !n.is(withoutWidth) {
			w.writeSpaces(room)
		}
	case table:
		if n.grid.kind != limitLinesGrid {
			w.fail("a table without brackets needs several rows")
			return
		}
		w.table(n.grid)
	}
}

func (w *inlineWriter) replaceFrom(start int, text string) {
	w.text = append(w.text[:start], text...)
}

func (w *inlineWriter) scripts(n *node, st style, around neighbours) {
	base, below, above := &n.list[scriptsBase], &n.list[scriptsBelow], &n.list[scriptsAbove]
	hugged := neighbours{left: around.left, right: ordinary, touchesRight: true}
	if endsWithScript(base) {
		w.write("(")
		w.node(base, st, alone)
		w.write(")")
	} else {
		w.node(base, st, hugged)
	}
	primes, raised := splitPrimes(above)
	w.write(primes)
	if raised.isEmpty() {
		w.script(below, "_", around)
		return
	}
	if base.isEmpty() {
		w.script(raised, "^", hugged)
		w.script(below, "_", around)
		return
	}
	start := len(w.text)
	w.script(below, "_", hugged)
	hasPlainLimit := n.sign > function && len(w.text) > start && w.text[start] == '_'
	if hasPlainLimit {
		w.plainScript(raised, "^", around)
		return
	}
	w.script(raised, "^", around)
}

func endsWithScript(n *node) bool {
	if n.kind == scripts {
		return true
	}
	return n.kind == group && len(n.list) > 0 && endsWithScript(&n.list[len(n.list)-1])
}

func (w *inlineWriter) script(n *node, sign string, around neighbours) {
	start := len(w.text)
	w.node(n, scriptStyle, alone)
	if w.err == nil && !w.turnIntoScript(start, sign == "^") {
		w.markAsScript(start, sign, around)
	}
}

func (w *inlineWriter) plainScript(n *node, sign string, around neighbours) {
	start := len(w.text)
	w.node(n, scriptStyle, alone)
	if w.err == nil {
		w.markAsScript(start, sign, around)
	}
}

func (w *inlineWriter) markAsScript(start int, sign string, around neighbours) {
	if w.forScript {
		w.fail("a script inside a script needs a row of its own")
		return
	}
	text := string(w.text[start:])
	if isOneCharacter(text) && !around.runsIntoNext() {
		w.replaceFrom(start, sign+text)
		return
	}
	w.replaceFrom(start, sign+"("+text+")")
}

func (w *inlineWriter) turnIntoScript(start int, raised bool) bool {
	end := len(w.text)
	for i := start; i < end; {
		r, size := utf8.DecodeRune(w.text[i:end])
		small, exists := inScript(r, raised)
		if !exists {
			w.text = w.text[:end]
			return false
		}
		w.text = utf8.AppendRune(w.text, small)
		i += size
	}
	length := copy(w.text[start:], w.text[end:])
	w.text = w.text[:start+length]
	return true
}

func (w *inlineWriter) fraction(n *node, around neighbours) {
	top, bottom := &n.list[fractionTop], &n.list[fractionBottom]
	if n.is(withoutBar) {
		if n.text != "()" {
			w.fail("a stack without a line needs several rows")
			return
		}
		w.write("(")
		w.node(top, scriptStyle, alone)
		w.write(" choose ")
		w.node(bottom, scriptStyle, alone)
		w.write(")")
		return
	}
	if n.text != "" {
		left, right := bracketsOf(n.text)
		w.write(left)
		defer w.write(right)
		around = alone
	}
	start := len(w.text)
	w.bracketedUnless(w.cohesion(top) >= product, top, scriptStyle)
	w.write("/")
	w.bracketedUnless(w.cohesion(bottom) == oneAtom || isDifferential(bottom), bottom, scriptStyle)
	if character := fractionCharacter(string(w.text[start:])); character != "" {
		w.replaceFrom(start, character)
		return
	}
	if !around.standsFree() {
		w.text = slices.Insert(w.text, start, '(')
		w.write(")")
	}
}

func bracketsOf(text string) (left, right string) {
	_, size := utf8.DecodeRuneInString(text)
	return visibleBracket(text[:size]), visibleBracket(text[size:])
}

func visibleBracket(text string) string {
	if text == string(nullBracket) {
		return ""
	}
	return text
}

func (w *inlineWriter) bracketedUnless(holdsTogether bool, n *node, st style) {
	if holdsTogether {
		w.node(n, st, alone)
		return
	}
	w.write("(")
	w.node(n, st, alone)
	w.write(")")
}

type cohesion uint8

const (
	loose cohesion = iota
	product
	oneAtom
)

func (w *inlineWriter) cohesion(n *node) cohesion {
	switch n.kind {
	case symbol:
		if strings.Contains(n.text, " ") {
			return loose
		}
		return oneAtom
	case group:
		return w.cohesionOfList(n.list)
	case scripts:
		if n.list[scriptsBase].kind == symbol {
			return oneAtom
		}
		return w.cohesion(&n.list[scriptsBase])
	case fraction:
		if n.text != "" {
			return oneAtom
		}
		return loose
	case fence:
		if n.text[0] == nullBracket || n.text[len(n.text)-1] == nullBracket {
			return loose
		}
		return oneAtom
	case accent, stretch, root, framed:
		return oneAtom
	case struck:
		return w.cohesion(&n.list[0])
	}
	return loose
}

func (w *inlineWriter) cohesionOfList(list []node) cohesion {
	start := len(w.items)
	w.items, _ = arrange(w.items, list, scriptStyle, surroundings{inOneRow: true})
	items := w.items[start:]
	defer func() { w.items = w.items[:start] }()
	if len(items) > 2 && items[0].node.isBar() && items[len(items)-1].node.innermostBase().isBar() &&
		!slices.ContainsFunc(items[1:len(items)-1], func(it item) bool { return it.node.isBar() }) {
		return oneAtom
	}
	depth, factors, startsWithBracket := 0, 0, false
	for i, it := range items {
		if it.left == closing && it.node.kind != fence {
			isPostfix := depth == 0
			if !isPostfix {
				depth--
			}
			continue
		}
		if depth > 0 {
			if it.right == opening {
				depth++
			}
			continue
		}
		if it.left == opening {
			if it.node.kind != fence && it.node.kind != fraction {
				depth++
			}
			isCall := factors == 1 && !startsWithBracket && i == 1
			if !isCall {
				factors++
			}
			startsWithBracket = startsWithBracket || i == 0
			continue
		}
		if len(items) > 1 && (it.left != ordinary || it.node.isWord() || w.cohesion(it.node) == loose) {
			return loose
		}
		if len(items) == 1 {
			return w.cohesion(it.node)
		}
		factors++
	}
	if factors <= 1 {
		return oneAtom
	}
	return product
}

func isDifferential(n *node) bool {
	list := n.atoms()
	if len(list) == 0 || len(list)%2 != 0 {
		return false
	}
	for i := range list {
		text := list[i].text
		if list[i].kind == scripts {
			text = list[i].list[scriptsBase].text
		}
		isSign := text == "d" || text == "∂"
		if i%2 == 0 && !isSign || !isOneCharacter(text) {
			return false
		}
	}
	return true
}

func (w *inlineWriter) root(n *node, around neighbours) {
	body, index := &n.list[rootBody], &n.list[rootIndex]
	if !index.isEmpty() {
		start := len(w.text)
		w.node(index, scriptStyle, alone)
		if !w.turnIntoScript(start, true) {
			w.fail("the index of the root needs a row of its own")
		}
	}
	w.write("√")
	w.bracketedUnless(body.unwrapped().isLetterWithoutPower() && !around.runsIntoNext(), body, scriptStyle)
}

func (w *inlineWriter) accent(n *node, st style) {
	design := accents[n.design]
	start := len(w.text)
	w.node(&n.list[0], st, alone)
	marked, ok := withMark(string(w.text[start:]), design.onLetter)
	if !ok || w.forScript && design.onLetter == combiningArrow {
		w.fail("%s over several letters needs a row of its own", design.command)
		return
	}
	w.replaceFrom(start, marked)
}

func (w *inlineWriter) stretch(n *node, st style) {
	design := stretches[n.design]
	start := len(w.text)
	w.node(&n.list[0], st, alone)
	text := string(w.text[start:])
	if marked, ok := design.onOneLetter(text); ok {
		w.replaceFrom(start, marked)
		return
	}
	if design.onEachLetter == 0 || w.forScript {
		w.fail("%s needs a row of its own", design.command)
		return
	}
	w.replaceFrom(start, markAll(text, string(design.onEachLetter)))
}

func (w *inlineWriter) fence(n *node, st style) {
	left, right := outerBrackets(n)
	i := 0
	for _, bracket := range n.text {
		switch i {
		case 0:
			bracket = left
		case len(n.list):
			bracket = right
		}
		if i > 0 {
			w.fencePart(n.list[i-1].list, st)
		}
		if bracket != nullBracket {
			w.text = utf8.AppendRune(w.text, bracket)
		}
		i++
	}
}

func outerBrackets(n *node) (left, right rune) {
	left, _ = utf8.DecodeRuneInString(n.text)
	right, _ = utf8.DecodeLastRuneInString(n.text)
	if holdsOnlyTable(n) && left == '{' && right == nullBracket {
		return left, '}'
	}
	if holdsOnlyTable(n) && left == nullBracket && right == '}' {
		return '{', right
	}
	return left, right
}

func (w *inlineWriter) fencePart(part []node, st style) {
	if len(part) == 1 && part[0].kind == table {
		w.table(part[0].grid)
		return
	}
	w.list(part, st, alone)
}

func (w *inlineWriter) table(g *grid) {
	if w.forScript || g.rowRules != "" {
		w.fail("the table needs several rows")
		return
	}
	for i, row := range g.rows {
		if i > 0 {
			w.write(g.lineSeparator())
		}
		w.row(g, row)
		if tag := g.tags[i]; !tag.isEmpty() {
			w.write("  ")
			w.list(tag.list, textStyle, alone)
		}
	}
}

func (g *grid) lineSeparator() string {
	if g.kind == limitLinesGrid {
		return ", "
	}
	return "; "
}

func (w *inlineWriter) row(g *grid, row [][]node) {
	if len(row) == 1 && len(row[0]) == 1 && row[0][0].kind == table && row[0][0].grid.kind != matrixGrid {
		w.table(row[0][0].grid)
		return
	}
	for column := 0; column < len(row); column++ {
		cell := row[column]
		if column > 0 {
			w.write(g.separatorInOneRow(column, w.text, cell))
		}
		for column+1 < len(row) && g.joinsNextColumn(column) {
			column++
			cell = slices.Concat(cell, row[column])
		}
		w.list(cell, style{tight: g.style.tight}, alone)
	}
}

func (g *grid) separatorInOneRow(column int, before []byte, cell []node) string {
	hasRule := column < len(g.columnRules) && g.columnRules[column] != noRule
	switch {
	case hasRule:
		return " | "
	case bytes.HasSuffix(before, []byte(",")), g.kind == casesGrid && len(cell) > 0 && cell[0].startsWithWord():
		return " "
	}
	return ", "
}

func (n *node) startsWithWord() bool { return n.kind == space || n.isWord() }

func (n *node) isWord() bool { return n.kind == symbol && len(n.text) > 1 && isLetter(n.text[0]) }

func (w *inlineWriter) arrow(n *node) {
	design := labelledArrows[n.design]
	if !n.list[arrowBelow].isEmpty() {
		w.fail("the text below %s needs a row of its own", design.command)
		return
	}
	if n.list[arrowAbove].isEmpty() {
		w.write(design.line.drawn(1 + max(0, 2*cellsOf(design.line.fill))))
		return
	}
	if design.line.fill == "" {
		w.fail("the text above %s needs a row of its own", design.command)
		return
	}
	w.write(design.line.left + design.line.fill)
	w.node(&n.list[arrowAbove], scriptStyle, alone)
	w.write(design.line.fill + design.line.right)
}

func (w *inlineWriter) framed(n *node, st style) {
	if w.forScript {
		w.fail("a frame needs rows of its own")
		return
	}
	w.write("▏")
	w.node(&n.list[0], st, alone)
	w.write("▕")
}

func inlineRow(formula *grid) (string, error) {
	var w inlineWriter
	w.table(formula)
	if w.err != nil {
		return "", w.err
	}
	row := strings.TrimSpace(string(w.text))
	if row == "" {
		return "", errors.New("the formula shows nothing")
	}
	return row, nil
}
