package tex

import (
	"strings"
	"unicode/utf8"
)

const growingBracketSigns = "()[]{}⟨⟩⌊⌋⌈⌉|‖/\\↑↓↕⇑⇓⇕⟦⟧⟮⟯⎰⎱⦃⦄⌜⌝⌞⌟"

func (p *parser) bracketNamed(name string) rune {
	text := name
	switch {
	case name == "" || name == ".":
		return nullBracket
	case name == "<" || name == `\lt`:
		return '⟨'
	case name == ">" || name == `\gt`:
		return '⟩'
	case isCommand(name):
		n, _ := symbolNamed(name[1:])
		text = n.text
	}
	if r, size := utf8.DecodeRuneInString(text); size > 0 && size == len(text) && strings.ContainsRune(growingBracketSigns, r) {
		return r
	}
	p.fail("%s is not a bracket that can grow", name)
	return nullBracket
}

func (p *parser) growingBrackets() node {
	defer p.enterScope()()
	brackets := []rune{p.bracketAfter(`\left`)}
	start := len(p.pending)
	for {
		p.add(groupOf(p.list()))
		t := p.next().text
		if t != `\middle` && t != `\right` {
			p.fail(`\left has no \right`)
			return node{}
		}
		brackets = append(brackets, p.bracketAfter(t))
		if t == `\right` {
			break
		}
	}
	return fenceAround(string(brackets), p.finishFrom(start))
}

func (p *parser) bracketAfter(command string) rune {
	name := p.next().text
	if name == endOfFormula {
		p.fail("%s needs a bracket", command)
	}
	return p.bracketNamed(name)
}

func fenceAround(brackets string, parts []node) node {
	n := node{kind: fence, class: inner, text: brackets, list: parts}
	if holdsOnlyTable(&n) {
		g := parts[0].list[0].grid
		g.spreadsPairs = !g.style.tight
	}
	return n
}

func bracketClass(command string) (sized class, ok bool) {
	size, found := strings.CutPrefix(command, `\big`)
	if !found {
		size, found = strings.CutPrefix(command, `\Big`)
	}
	if !found {
		return none, false
	}
	switch strings.TrimPrefix(size, "g") {
	case "":
		return none, true
	case "l":
		return opening, true
	case "r":
		return closing, true
	case "m":
		return relation, true
	}
	return none, false
}

func (p *parser) sizedBracket(command string, sized class) node {
	r := p.bracketAfter(command)
	n := node{kind: loneBracket, class: sized, text: string(r)}
	if sized == none {
		n.class = symbolTyped(n.text).class
	}
	return n
}

func (n *node) loneBracket() *node {
	if n.kind == scripts {
		return n.list[scriptsBase].loneBracket()
	}
	if n.kind == loneBracket {
		return n
	}
	return nil
}

func (p *parser) matchSizedBrackets(start int) {
	for i := start; i < len(p.pending); i++ {
		right := p.pending[i].loneBracket()
		if right == nil {
			continue
		}
		left := p.openerOf(right, start, i)
		if left < 0 {
			continue
		}
		pair := fenceAround(p.pending[left].text+right.text, p.nodes(groupOf(p.nodes(p.pending[left+1:i]...))))
		*p.pending[i].loneBracket() = pair
		p.pending[i].class = pair.class
		p.pending = append(p.pending[:left], p.pending[i:]...)
		i = left
	}
}

func (p *parser) openerOf(right *node, start, end int) int {
	for i := end - 1; i >= start; i-- {
		left := &p.pending[i]
		if left.kind != loneBracket {
			continue
		}
		if right.class == closing && left.class == opening || right.class == ordinary && left.class == ordinary && left.text == right.text {
			return i
		}
	}
	return -1
}

type bracketPieces struct{ top, middle, extension, bottom string }

func piecesOf(bracket rune) (pieces bracketPieces, ok bool) {
	switch bracket {
	case '(', '⟮':
		return bracketPieces{"⎛", "⎜", "⎜", "⎝"}, true
	case ')', '⟯':
		return bracketPieces{"⎞", "⎟", "⎟", "⎠"}, true
	case '[':
		return bracketPieces{"⎡", "⎢", "⎢", "⎣"}, true
	case ']':
		return bracketPieces{"⎤", "⎥", "⎥", "⎦"}, true
	case '⌈':
		return bracketPieces{"⎡", "⎢", "⎢", "⎢"}, true
	case '⌉':
		return bracketPieces{"⎤", "⎥", "⎥", "⎥"}, true
	case '⌊':
		return bracketPieces{"⎢", "⎢", "⎢", "⎣"}, true
	case '⌋':
		return bracketPieces{"⎥", "⎥", "⎥", "⎦"}, true
	case '{':
		return bracketPieces{"⎧", "⎨", "⎪", "⎩"}, true
	case '}':
		return bracketPieces{"⎫", "⎬", "⎪", "⎭"}, true
	case '⎰':
		return bracketPieces{"⎧", "⎪", "⎪", "⎭"}, true
	case '⎱':
		return bracketPieces{"⎫", "⎪", "⎪", "⎩"}, true
	case '⟦', '⦃':
		return bracketPieces{"⎡⎡", "⎢⎢", "⎢⎢", "⎣⎣"}, bracket == '⟦'
	case '⟧', '⦄':
		return bracketPieces{"⎤⎤", "⎥⎥", "⎥⎥", "⎦⎦"}, bracket == '⟧'
	case '|':
		return bracketPieces{"│", "│", "│", "│"}, true
	case '‖':
		return bracketPieces{"‖", "‖", "‖", "‖"}, true
	case '↑':
		return bracketPieces{"↑", "│", "│", "│"}, true
	case '↓':
		return bracketPieces{"│", "│", "│", "↓"}, true
	case '↕':
		return bracketPieces{"↑", "│", "│", "↓"}, true
	case '⇑':
		return bracketPieces{"⇑", "‖", "‖", "‖"}, true
	case '⇓':
		return bracketPieces{"‖", "‖", "‖", "⇓"}, true
	case '⇕':
		return bracketPieces{"⇑", "‖", "‖", "⇓"}, true
	}
	return bracketPieces{}, false
}

func (p *painter) bracket(sign rune, above, below int) box {
	switch {
	case sign == nullBracket:
		return p.boxSince(len(p.pieces), 0, 0, 0)
	case above == 0 && below == 0:
		return p.textBox(string(sign))
	case strings.ContainsRune("/\\⟨⟩", sign):
		return p.slantedBracket(sign, above, below)
	}
	pieces, ok := piecesOf(sign)
	if !ok {
		p.fail("the bracket %c can't be drawn over several rows", sign)
		return box{}
	}
	if above+below == 1 && sign == '{' {
		pieces.top, pieces.bottom = "⎰", "⎱"
	}
	if above+below == 1 && sign == '}' {
		pieces.top, pieces.bottom = "⎱", "⎰"
	}
	middle := 0
	if above == 0 || below == 0 {
		middle = (below - above) / 2
	}
	firstPiece := len(p.pieces)
	for y := -above; y <= below; y++ {
		text := pieces.extension
		switch y {
		case -above:
			text = pieces.top
		case below:
			text = pieces.bottom
		case middle:
			text = pieces.middle
		}
		p.put(0, y, text)
	}
	return p.tallBracketSince(firstPiece, cellsOf(pieces.top), above, below)
}

func (p *painter) tallBracketSince(firstPiece, width, above, below int) box {
	b := p.boxSince(firstPiece, width, above, below)
	b.scriptAbove, b.scriptBelow = -above, below
	b.endsWithTallBracket = true
	return b
}

func (p *painter) slantedBracket(sign rune, above, below int) box {
	firstPiece := len(p.pieces)
	height := above + 1 + below
	if sign == '/' || sign == '\\' {
		for i := range height {
			if sign == '/' {
				p.put(height-1-i, i-above, "╱")
			} else {
				p.put(i, i-above, "╲")
			}
		}
		return p.tallBracketSince(firstPiece, height, above, below)
	}
	width := (height + 1) / 2
	for i := range height {
		fromPoint := max(i, height-1-i) - height/2
		text := "╲"
		if isUpperHalf := 2*i+1 < height; isUpperHalf == (sign == '⟨') {
			text = "╱"
		}
		x := fromPoint
		if height%2 == 1 && fromPoint == 0 {
			text = string(sign)
		}
		if sign == '⟩' {
			x = width - 1 - fromPoint
		}
		p.put(x, i-above, text)
	}
	return p.tallBracketSince(firstPiece, width, above, below)
}
