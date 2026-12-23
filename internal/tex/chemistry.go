package tex

import "strings"

type chemistryReader struct {
	*parser
	tokens     []token
	at         int
	termStarts bool
	afterDot   bool
	atom       string
	below      node
	above      node
}

func (p *parser) chemistry() node {
	outside := p.inWords
	p.inWords = false
	n := p.chemistryOf(p.rawArgument(`\ce`))
	p.inWords = outside
	return n
}

func (p *parser) chemistryOf(tokens []token) node {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxDepth {
		p.fail("the formula is nested too deeply")
		return node{}
	}
	start := len(p.pending)
	c := chemistryReader{parser: p, tokens: tokens, termStarts: true}
	for c.at < len(c.tokens) && p.err == nil {
		c.readNext()
	}
	c.finishAtom()
	return groupOf(p.finishFrom(start))
}

func (c *chemistryReader) textAt(i int) string {
	if i < 0 || i >= len(c.tokens) {
		return endOfFormula
	}
	return c.tokens[i].text
}

func (c *chemistryReader) termEndsAt(i int) bool {
	return i >= len(c.tokens) || c.tokens[i].spaceBefore || c.tokens[i].text == wordSpace
}

func (c *chemistryReader) readNext() {
	if c.at > 0 && c.termEndsAt(c.at) && !c.termStarts {
		c.finishAtom()
		c.add(node{kind: space, gap: wordGap})
		c.termStarts, c.afterDot = true, false
	}
	t := c.textAt(c.at)
	if t == wordSpace {
		c.at++
		return
	}
	if design, length, isArrow := c.arrowHere(); isArrow {
		c.readArrow(design, length)
		return
	}
	standsAlone := c.termStarts && c.termEndsAt(c.at+1)
	switch {
	case standsAlone && t == "v":
		c.addSign("↓", ordinary)
	case standsAlone && t == "^":
		c.addSign("↑", ordinary)
	case standsAlone && t == "+":
		c.addSign("+", binary)
	case isDigit(t) && c.termStarts:
		c.readAmount()
	case isDigit(t) && !c.opensHere():
		c.setBelow(node{kind: symbol, class: ordinary, text: c.takeWhile("0123456789")})
	case isDigit(t), isLetter(t[0]), strings.Contains("()[],;", t):
		c.extendAtom(t)
	case t == "^" || t == "_":
		c.at++
		c.readScript(t)
	case (t == "+" || t == "-") && c.atom != "" && c.chargeEndsHere():
		c.setAbove(chargeOf(c.takeWhile("+-")))
	case t == "-" && c.atom != "":
		c.extendAtom("−")
	case t == "=" && c.atom != "":
		c.extendAtom("=")
	case t == "#" && c.atom != "":
		c.extendAtom("≡")
	case t == "." || t == "*":
		c.addSign("·", ordinary)
		c.afterDot = true
	default:
		c.fail(`\ce can't read %s here`, t)
	}
}

func (c *chemistryReader) opensHere() bool {
	return strings.HasSuffix(c.atom, "(") || strings.HasSuffix(c.atom, "[")
}

func (c *chemistryReader) chargeEndsHere() bool {
	i := c.at
	for c.textAt(i) == "+" || c.textAt(i) == "-" {
		i++
	}
	return c.termEndsAt(i) || c.textAt(i) == ")" || c.textAt(i) == "]"
}

func chargeOf(text string) node {
	return node{kind: symbol, class: ordinary, text: strings.ReplaceAll(text, "-", "−")}
}

func (c *chemistryReader) takeWhile(allowed string) string {
	var b strings.Builder
	for b.Len() == 0 || !c.termEndsAt(c.at) {
		t := c.textAt(c.at)
		if len(t) != 1 || !strings.Contains(allowed, t) {
			break
		}
		b.WriteString(t)
		c.at++
	}
	return b.String()
}

func (c *chemistryReader) extendAtom(t string) {
	if !c.below.isEmpty() || !c.above.isEmpty() {
		c.finishAtom()
	}
	c.atom += t
	c.termStarts = false
	c.at++
}

func (c *chemistryReader) finishAtom() {
	base := groupOf(nil)
	if c.atom != "" {
		base = node{kind: symbol, class: ordinary, text: c.atom}
	}
	switch {
	case !c.below.isEmpty() || !c.above.isEmpty():
		c.add(node{kind: scripts, class: ordinary, list: c.nodes(base, c.below, c.above)})
	case c.atom != "":
		c.add(base)
	}
	c.atom, c.below, c.above = "", node{}, node{}
}

func (c *chemistryReader) addSign(text string, class class) {
	c.finishAtom()
	c.add(node{kind: symbol, class: class, text: text})
	c.termStarts = text == "·"
	c.at++
}

func (c *chemistryReader) readAmount() {
	amount := c.takeWhile("0123456789./")
	if amount != strings.Trim(amount, "./") {
		c.fail(`\ce can't read the amount %s`, amount)
	}
	if character := fractionCharacter(amount); character != "" {
		amount = character
	}
	c.add(node{kind: symbol, class: ordinary, text: amount})
	if !c.afterDot && !c.termEndsAt(c.at) {
		c.add(node{kind: space, gap: 3})
	}
	c.termStarts, c.afterDot = false, false
}

func (c *chemistryReader) setBelow(n node) {
	if !c.below.isEmpty() {
		c.finishAtom()
	}
	c.below = n
	c.termStarts = false
}

func (c *chemistryReader) setAbove(n node) {
	if !c.above.isEmpty() {
		c.finishAtom()
	}
	c.above = n
	c.termStarts = false
}

func (c *chemistryReader) readScript(sign string) {
	set, allowed := c.setBelow, "0123456789"
	if sign == "^" {
		set, allowed = c.setAbove, "0123456789+-"
	}
	if inside, length := bracedTokens(c.tokens[c.at:]); length > 1 {
		c.at += length
		set(c.formulaOf(inside))
		return
	}
	text := c.takeWhile(allowed)
	if text == "" {
		c.fail(`\ce needs something after %s`, sign)
	}
	set(chargeOf(text))
}

func (c *chemistryReader) formulaOf(tokens []token) node {
	c.unreadTokens([]token{{text: "}"}})
	c.unreadTokens(tokens)
	c.unreadTokens([]token{{text: "{"}})
	return c.argument(`\ce`)
}

func (c *chemistryReader) arrowHere() (design uint8, length int, ok bool) {
	for i := c.at; i < len(c.tokens) && i < c.at+4; i++ {
		if len(c.tokens[i].text) != 1 || !strings.Contains("<-=>", c.tokens[i].text) || i > c.at && c.termEndsAt(i) {
			break
		}
		length++
	}
	command := ""
	switch textOf(c.tokens[c.at : c.at+length]) {
	case "->":
		command = `\xrightarrow`
	case "<-":
		command = `\xleftarrow`
	case "<->":
		command = `\xleftrightarrow`
	case "<=>":
		command = `\xrightleftharpoons`
	case "<-->":
		command = `\xrightleftarrows`
	}
	for i := range labelledArrows {
		if labelledArrows[i].command == command {
			return uint8(i), length, true
		}
	}
	return 0, 0, false
}

func (c *chemistryReader) readArrow(design uint8, length int) {
	c.finishAtom()
	c.at += length
	above := c.readArrowLabel()
	below := c.readArrowLabel()
	c.add(node{kind: labelledArrow, class: relation, design: design, list: c.nodes(above, below)})
	c.termStarts = true
}

func (c *chemistryReader) readArrowLabel() node {
	if c.textAt(c.at) != "[" {
		return node{}
	}
	start := c.at + 1
	holdsFormula := false
	for c.at++; c.textAt(c.at) != "]"; c.at++ {
		if c.at >= len(c.tokens) {
			c.fail("a ] is missing")
			return node{}
		}
		holdsFormula = holdsFormula || isCommand(c.textAt(c.at))
	}
	label := c.tokens[start:c.at]
	c.at++
	if holdsFormula {
		return c.formulaOf(label)
	}
	if words, length := bracedTokens(label); length == len(label) && length > 1 {
		c.unreadTokens([]token{{text: "}"}})
		c.unreadTokens(words)
		c.unreadTokens([]token{{text: "{"}})
		return c.words(`\ce`)
	}
	return c.chemistryOf(label)
}
