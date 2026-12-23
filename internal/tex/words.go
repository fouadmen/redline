package tex

import "strings"

func holdsWords(command string) bool {
	switch command {
	case `\text`, `\textrm`, `\textbf`, `\textit`, `\textsf`, `\texttt`, `\textnormal`, `\textup`, `\textmd`, `\textsc`,
		`\emph`, `\mbox`, `\hbox`:
		return true
	}
	return false
}

type wordCollector struct {
	*parser
	text        strings.Builder
	spaceBefore bool
}

func (p *parser) words(of string) node {
	start := len(p.pending)
	outside := p.inWords
	p.inWords = true
	for p.peek().text == wordSpace {
		p.takeRaw()
	}
	c := wordCollector{parser: p}
	if p.peek().text == "{" {
		p.next()
		c.collectUntilBrace()
	} else if t := p.next(); t.text == endOfFormula || t.text == "}" {
		p.fail("%s needs an argument", of)
	} else {
		c.collect(t.text)
	}
	c.finishText()
	p.inWords = outside
	return node{kind: group, class: ordinary, flags: keepsInnerSpacing, list: p.finishFrom(start)}
}

func (c *wordCollector) collectUntilBrace() {
	depth := 1
	for {
		t := c.next()
		c.spaceBefore = c.spaceBefore || t.spaceBefore
		switch t.text {
		case endOfFormula:
			c.fail("a } is missing")
			return
		case "{":
			depth++
		case "}":
			depth--
			if depth == 0 {
				return
			}
		default:
			c.collect(t.text)
		}
	}
}

func (c *wordCollector) collect(t string) {
	switch t {
	case wordSpace, "~":
		c.spaceBefore = true
	case "$":
		c.embedFormula("$")
	case `\(`:
		c.embedFormula(`\)`)
	case "-":
		c.write(c.ligature("-", "–", "—"))
	case "`":
		c.write(c.ligature("‘", "“", "“‘"))
	case "'":
		c.write(c.ligature("’", "”", "”’"))
	case "&":
		c.fail("a & stands inside text")
	default:
		if isCommand(t) {
			c.collectCommand(t)
			return
		}
		c.write(strings.TrimPrefix(t, verbatim))
	}
}

func (c *wordCollector) ligature(one, two, three string) string {
	sign := one
	switch one {
	case "‘":
		sign = "`"
	case "’":
		sign = "'"
	}
	if !c.takeRawIf(sign) {
		return one
	}
	if !c.takeRawIf(sign) {
		return two
	}
	return three
}

func (c *wordCollector) collectCommand(name string) {
	if gap := gapOf(name); gap != 0 {
		c.embed(node{kind: space, gap: gap})
		return
	}
	if mark, isAccent := accentInWords(name); isAccent {
		c.writeAccented(name, mark)
		return
	}
	if changesNothingVisible(name) {
		return
	}
	if holdsWords(name) {
		c.embed(c.words(name).list...)
		return
	}
	switch name {
	case `\textcolor`, `\colorbox`:
		c.skipColor(name)
		c.embed(c.words(name).list...)
	case `\href`:
		c.rawArgument(name)
		c.embed(c.words(name).list...)
	case `\color`:
		c.skipColor(name)
	case `\sout`:
		c.embed(node{kind: struck, class: ordinary, text: combiningStrikethrough, list: c.nodes(c.words(name))})
	case `\fbox`:
		c.embed(node{kind: framed, class: inner, list: c.nodes(c.words(name))})
	case `\ce`:
		c.embed(c.chemistry())
	case `\TeX`, `\LaTeX`, `\KaTeX`:
		c.write(name[1:])
	default:
		n, found := symbolNamed(name[1:])
		if !found {
			c.fail("%s can't be used inside text", name)
		}
		c.write(n.text)
	}
}

func accentInWords(command string) (mark rune, ok bool) {
	switch command {
	case "\\`":
		return '\u0300', true
	case `\'`:
		return '\u0301', true
	case `\^`:
		return '\u0302', true
	case `\~`:
		return '\u0303', true
	case `\=`:
		return '\u0304', true
	case `\u`:
		return '\u0306', true
	case `\.`:
		return '\u0307', true
	case `\"`:
		return '\u0308', true
	case `\r`:
		return '\u030a', true
	case `\H`:
		return '\u030b', true
	case `\v`:
		return '\u030c', true
	case `\c`:
		return '\u0327', true
	}
	return 0, false
}

func (c *wordCollector) writeAccented(command string, mark rune) {
	letter := textOf(c.rawArgument(command))
	if isCommand(letter) {
		n, _ := symbolNamed(letter[1:])
		letter = n.text
	}
	accented, ok := withMark(letter, mark)
	if !ok {
		c.fail("%s needs a single letter", command)
	}
	c.write(accented)
}

func (c *wordCollector) embedFormula(closer string) {
	c.inWords = false
	formula := groupOf(c.list())
	if c.next().text != closer {
		c.fail("the formula inside the text has no %s", closer)
	}
	c.inWords = true
	c.embed(formula)
}

func (c *wordCollector) write(text string) {
	if c.spaceBefore && c.text.Len() > 0 {
		c.text.WriteByte(' ')
	} else if c.spaceBefore {
		c.add(node{kind: space, gap: wordGap})
	}
	c.spaceBefore = false
	c.text.WriteString(text)
}

func (c *wordCollector) embed(list ...node) {
	c.finishText()
	c.pending = append(c.pending, list...)
}

func (c *wordCollector) finishText() {
	if c.text.Len() > 0 {
		c.add(node{kind: symbol, class: ordinary, text: c.text.String()})
		c.text.Reset()
	}
	if c.spaceBefore {
		c.add(node{kind: space, gap: wordGap})
		c.spaceBefore = false
	}
}
