package tex

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

type parser struct {
	unread         []token
	inWords        bool
	macros         map[string]macro
	replacedMacros []replacedMacro
	expansions     int
	expandedTokens int

	alphabet alphabet
	depth    int
	pending  []node
	finished []node
	tag      node
	err      error
}

const (
	maxSourceBytes = 16 << 10
	maxDepth       = 40
)

func parse(src string) (*grid, error) {
	if len(src) > maxSourceBytes {
		return nil, errors.New("the formula is too long")
	}
	tokens, err := lex(src)
	if err != nil {
		return nil, err
	}
	slices.Reverse(tokens)
	p := parser{unread: tokens, pending: make([]node, 0, 16)}
	formula := &grid{kind: linesGrid, style: displayStyle, columns: "c", ownsTags: true}
	p.rowsUntil(endOfFormula, formula)
	if p.err != nil {
		return nil, p.err
	}
	if formula.isEmpty() {
		return nil, errors.New("the formula is empty")
	}
	return formula, nil
}

func (g *grid) isEmpty() bool {
	for i, row := range g.rows {
		if !g.tags[i].isEmpty() || slices.ContainsFunc(row, func(cell []node) bool { return len(cell) > 0 }) {
			return false
		}
	}
	return true
}

func (p *parser) fail(format string, values ...any) {
	if p.err == nil {
		p.err = fmt.Errorf(format, values...)
	}
	p.unread = nil
}

func (p *parser) add(n node) { p.pending = append(p.pending, n) }

func (p *parser) finishFrom(start int) []node {
	count := len(p.pending) - start
	if count == 0 {
		return nil
	}
	if cap(p.finished)-len(p.finished) < count {
		p.finished = make([]node, 0, max(count, 2*cap(p.finished), 16))
	}
	at := len(p.finished)
	p.finished = append(p.finished, p.pending[start:]...)
	p.pending = p.pending[:start]
	return p.finished[at:len(p.finished):len(p.finished)]
}

func (p *parser) nodes(list ...node) []node {
	start := len(p.pending)
	p.pending = append(p.pending, list...)
	return p.finishFrom(start)
}

func endsList(text string) bool {
	switch text {
	case endOfFormula, "}", "&", "$", `\\`, `\cr`, `\newline`, `\end`, `\right`, `\middle`, `\)`, `\]`:
		return true
	}
	return false
}

func startsScript(text string) bool { return text == "^" || text == "_" || text == "'" }

func dividesList(text string) bool {
	switch text {
	case `\over`, `\above`, `\atop`, `\choose`, `\brace`, `\brack`:
		return true
	}
	return false
}

func (p *parser) list() []node { return p.listUntil(endOfFormula) }

func (p *parser) listUntil(closer string) []node {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxDepth {
		p.fail("the formula is nested too deeply")
		return nil
	}
	start := len(p.pending)
	var top []node
	division := ""
	for {
		t := p.peek().text
		if endsList(t) || t == closer {
			break
		}
		if !dividesList(t) {
			p.addItem()
			continue
		}
		if division != "" {
			p.fail("%s and %s share a group", division, t)
			return nil
		}
		division = p.next().text
		if division == `\above` {
			p.dimension(division)
		}
		top = p.finishFrom(start)
	}
	p.matchSizedBrackets(start)
	list := p.finishFrom(start)
	if division == "" {
		return list
	}
	return p.nodes(p.division(division, top, list))
}

func (p *parser) division(command string, top, bottom []node) node {
	n := node{kind: fraction, class: ordinary, list: p.nodes(groupOf(top), groupOf(bottom))}
	switch command {
	case `\over`, `\above`:
		return n
	case `\choose`:
		n.text = "()"
	case `\brace`:
		n.text = "{}"
	case `\brack`:
		n.text = "[]"
	}
	n.flags = withoutBar
	return n
}

func groupOf(list []node) node { return node{kind: group, class: ordinary, list: list} }

func (p *parser) addItem() {
	base := groupOf(nil)
	switch t := p.peek().text; {
	case startsScript(t):
	case isDigit(t) && p.alphabet == plain:
		base = p.number()
	default:
		var made bool
		base, made = p.atom()
		if !made {
			return
		}
		if base.kind == space || base.kind == styleSwitch {
			p.add(base)
			return
		}
	}
	base = p.withScripts(base)
	if base.kind == group && base.is(keepsInnerSpacing) {
		p.pending = append(p.pending, base.list...)
		return
	}
	p.add(base)
}

func (p *parser) number() node {
	digits := p.next().text
	for {
		next := p.peek().text
		switch {
		case isDigit(next):
			digits += p.takeRaw().text
		case next == "." && p.digitsAfterNext(1), next == "," && endsWithThousandsGroup(digits) && p.digitsAfterNext(3):
			digits += p.takeRaw().text + p.takeRaw().text
		default:
			return node{kind: symbol, class: ordinary, text: digits}
		}
	}
}

func endsWithThousandsGroup(digits string) bool {
	lastGroup := digits[strings.LastIndexByte(digits, ',')+1:]
	return len(lastGroup) <= 3 && !strings.Contains(digits, ".")
}

func (p *parser) digitsAfterNext(count int) bool {
	next := len(p.unread) - 1
	digitAt := func(i int) bool { return i >= 0 && isDigit(p.unread[i].text) && !p.unread[i].spaceBefore }
	if p.unread[next].spaceBefore {
		return false
	}
	for i := 1; i <= count; i++ {
		if !digitAt(next - i) {
			return false
		}
	}
	return count == 1 || !digitAt(next-count-1)
}

func (p *parser) withScripts(base node) node {
	var below, above node
	var flags flags
	primes := 0
	for {
		t := p.peek().text
		switch t {
		case `\limits`, `\nolimits`, `\displaylimits`:
			if base.class != operator {
				p.fail("%s follows something that takes no limits", t)
			}
			flags = limitPlacement(t)
			p.next()
		case "'":
			p.next()
			primes++
		case "^":
			p.next()
			if !above.isEmpty() {
				p.fail("two superscripts on one symbol")
			}
			above = p.argument(t)
		case "_":
			p.next()
			if !below.isEmpty() {
				p.fail("two subscripts on one symbol")
			}
			below = p.argument(t)
		default:
			if primes > 0 {
				above = groupOf(p.nodes(primesOf(primes), above))
			}
			if below.isEmpty() && above.isEmpty() {
				base.flags |= flags
				return base
			}
			if base.kind == stretch && stretches[base.design].takesLabel {
				flags = limitsStacked
			}
			return node{kind: scripts, class: base.class, sign: base.sign, flags: flags, list: p.nodes(base, below, above)}
		}
	}
}

func limitPlacement(command string) flags {
	switch command {
	case `\limits`:
		return limitsStacked
	case `\nolimits`:
		return limitsBeside
	}
	return 0
}

const primeSigns = "′″‴⁗"

func primesOf(count int) node {
	text := strings.Repeat("′", count)
	if signs := []rune(primeSigns); count <= len(signs) {
		text = string(signs[count-1])
	}
	return node{kind: symbol, class: ordinary, text: text}
}

func (p *parser) argument(of string) node {
	for {
		if t := p.peek().text; endsList(t) || startsScript(t) || dividesList(t) {
			p.fail("%s needs an argument", of)
			return node{}
		}
		if n, made := p.atom(); made {
			return n
		}
	}
}

func (p *parser) argumentWithItsClass(of string) node {
	if p.peek().text != "{" {
		return p.argument(of)
	}
	p.next()
	list := p.restOfGroup()
	if len(list) == 1 {
		return list[0]
	}
	return groupOf(list)
}

func (p *parser) argumentInPlace(of string) node {
	n := p.argumentWithItsClass(of)
	if n.kind == group {
		n.flags |= keepsInnerSpacing
	}
	return n
}

func (p *parser) optionalArgument() (node, bool) {
	if p.peek().text != "[" {
		return node{}, false
	}
	p.next()
	list := p.listUntil("]")
	if p.next().text != "]" {
		p.fail("a ] is missing")
	}
	return groupOf(list), true
}

func (p *parser) atom() (made node, ok bool) {
	t := p.next().text
	switch {
	case t == "{":
		list := p.restOfGroup()
		if len(list) == 1 && list[0].kind == symbol && list[0].class != operator {
			list[0].class = ordinary
			return list[0], true
		}
		return groupOf(list), true
	case t == "~":
		return node{kind: space, gap: wordGap}, true
	case t == "#":
		p.fail("a # stands outside a macro")
		return node{}, false
	case isCommand(t):
		return p.command(t)
	case strings.HasPrefix(t, verbatim):
		return node{kind: symbol, class: ordinary, text: t[len(verbatim):]}, true
	}
	n := symbolTyped(t)
	n.text = p.alphabet.letter(n.text)
	return n, true
}

func (p *parser) restOfGroup() []node {
	defer p.enterScope()()
	list := p.list()
	if t := p.next().text; t != "}" {
		p.failAt(t)
	}
	return list
}

func (p *parser) enterScope() (leave func()) {
	alphabet, macros := p.alphabet, len(p.replacedMacros)
	return func() {
		p.alphabet = alphabet
		p.restoreMacros(macros)
	}
}

func (p *parser) failAt(t string) {
	switch t {
	case endOfFormula:
		p.fail("a } is missing")
	case "}":
		p.fail("a } closes nothing")
	case "&":
		p.fail("a & stands outside a table")
	case "$", `\)`, `\]`:
		p.fail("a %s stands inside the formula", t)
	case `\right`, `\middle`:
		p.fail(`%s comes without its \left`, t)
	case `\end`:
		p.fail(`\end comes without its \begin`)
	default:
		p.fail("a %s stands where it can't be", t)
	}
}
