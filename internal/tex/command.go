package tex

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

func (p *parser) command(name string) (made node, ok bool) {
	if gap := gapOf(name); gap != 0 {
		return node{kind: space, gap: gap}, true
	}
	if changesNothingVisible(name) {
		return node{}, false
	}
	switch name {
	case `\label`:
		p.rawArgument(name)
		return node{}, false
	case `\let`:
		p.defineWithLet()
		return node{}, false
	case `\def`, `\gdef`:
		p.defineWithDef(name)
		return node{}, false
	case `\newcommand`, `\renewcommand`, `\providecommand`:
		p.defineWithNewCommand(name)
		return node{}, false
	case `\DeclareMathOperator`:
		p.defineOperator(name)
		return node{}, false
	case `\tag`:
		p.readTag()
		return node{}, false

	case `\displaystyle`:
		return node{kind: styleSwitch, flags: inDisplaySize}, true
	case `\textstyle`:
		return node{kind: styleSwitch}, true
	case `\scriptstyle`, `\scriptscriptstyle`:
		return node{kind: styleSwitch, flags: inScriptSize}, true
	case `\hspace`, `\kern`, `\mkern`, `\hskip`, `\mskip`:
		p.takeRawIf("*")
		return node{kind: space, gap: p.dimension(name)}, true

	case `\rm`, `\bf`, `\it`, `\sf`, `\tt`:
		p.alphabet = plain
		return node{}, false
	case `\cal`:
		p.alphabet = script
		return node{}, false
	case `\mathrm`, `\mathsf`, `\mathtt`:
		return joinedLetters(p.argumentIn(plain, name)), true
	case `\mathbf`, `\mathit`, `\mathnormal`, `\mathsfit`, `\bold`, `\boldsymbol`, `\bm`, `\pmb`:
		return p.argumentIn(plain, name), true
	case `\mathbb`, `\Bbb`:
		return p.argumentIn(blackboard, name), true
	case `\mathcal`, `\mathscr`:
		return p.argumentIn(script, name), true
	case `\mathfrak`, `\frak`:
		return p.argumentIn(fraktur, name), true
	case `\mathop`, `\mathbin`, `\mathrel`, `\mathopen`, `\mathclose`, `\mathpunct`, `\mathord`, `\mathinner`:
		return p.argumentAs(classOf(name), name), true
	case `\operatorname`, `\operatornamewithlimits`:
		return p.operatorName(name), true

	case `\frac`, `\dfrac`, `\cfrac`, `\tfrac`, `\binom`, `\dbinom`, `\tbinom`:
		return p.fraction(name), true
	case `\genfrac`:
		return p.generalFraction(name), true
	case `\sqrt`:
		index, _ := p.optionalArgument()
		return node{kind: root, class: ordinary, list: p.nodes(p.argument(name), index)}, true
	case `\overset`, `\underset`, `\stackrel`:
		return p.stackedOn(name), true
	case `\boxed`:
		return node{kind: framed, class: inner, list: p.nodes(p.argument(name))}, true
	case `\fbox`:
		return node{kind: framed, class: inner, list: p.nodes(p.words(name))}, true
	case `\cancel`:
		return p.struckOut(name, combiningSlash), true
	case `\bcancel`:
		return p.struckOut(name, combiningBackslash), true
	case `\xcancel`:
		return p.struckOut(name, combiningSlash+combiningBackslash), true
	case `\sout`:
		return p.struckOut(name, combiningStrikethrough), true
	case `\not`:
		return p.negation(), true
	case `\phantom`, `\hphantom`, `\vphantom`:
		return p.phantom(name), true

	case `\left`:
		return p.growingBrackets(), true
	case `\begin`:
		return p.environment(), true
	case `\ce`:
		return p.chemistry(), true
	case `\char`:
		return p.characterByCode(), true
	case `\dots`:
		return p.dotsBeforeNext(), true

	case `\color`:
		p.skipColor(name)
		return node{}, false
	case `\textcolor`:
		p.skipColor(name)
		return p.argumentInPlace(name), true
	case `\colorbox`:
		p.skipColor(name)
		return p.words(name), true
	case `\fcolorbox`:
		p.skipColor(name)
		p.skipColor(name)
		return node{kind: framed, class: inner, list: p.nodes(p.words(name))}, true
	case `\href`, `\htmlId`, `\htmlClass`, `\htmlStyle`, `\htmlData`:
		p.rawArgument(name)
		return p.argumentInPlace(name), true
	case `\url`:
		return node{kind: symbol, class: ordinary, text: textOf(p.rawArgument(name))}, true
	case `\smash`:
		if p.takeRawIf("[") {
			p.rawUntil("]")
		}
		return p.argumentInPlace(name), true
	case `\vcenter`, `\mathclap`:
		return p.argumentInPlace(name), true
	case `\raisebox`:
		p.dimension(name)
		return p.words(name), true
	case `\rule`:
		return p.invisibleRule(name)
	case `\mathllap`, `\mathrlap`, `\llap`, `\rlap`, `\clap`:
		p.fail("%s draws over what is next to it", name)
		return node{}, false
	case `\Braket`, `\Set`, `\set`:
		p.unreadWithMiddleBars(name)
		return node{}, false
	case `\hline`, `\hdashline`:
		p.fail("%s stands outside a table row", name)
		return node{}, false
	}
	if holdsWords(name) {
		return p.words(name), true
	}
	if size, isSized := bracketClass(name); isSized {
		return p.sizedBracket(name, size), true
	}
	if parameters, body := abbreviation(name); body != "" {
		tokens, _ := lex(body)
		p.expand(token{text: name}, macro{parameters: parameters, body: tokens})
		return node{}, false
	}
	return p.drawnOrNamed(name)
}

func changesNothingVisible(command string) bool {
	switch command {
	case `\relax`, `\nobreak`, `\allowbreak`, `\nonumber`, `\notag`, `\noindent`, `\null`, `\strut`, `\mathstrut`,
		`\global`, `\long`, `\hfill`, `\hfil`, `\centering`,
		`\normalsize`, `\small`, `\footnotesize`, `\scriptsize`, `\tiny`,
		`\large`, `\Large`, `\LARGE`, `\huge`, `\Huge`:
		return true
	}
	return false
}

func gapOf(command string) mu {
	switch command {
	case `\,`, `\thinspace`:
		return 3
	case `\:`, `\>`, `\medspace`:
		return 4
	case `\;`, `\thickspace`:
		return 5
	case `\!`, `\negthinspace`:
		return -3
	case `\negmedspace`:
		return -4
	case `\negthickspace`:
		return -5
	case `\ `, `\space`, `\nobreakspace`:
		return wordGap
	case `\enspace`, `\enskip`:
		return 9
	case `\quad`:
		return 18
	case `\qquad`:
		return 36
	}
	return 0
}

func abbreviation(command string) (parameters int, body string) {
	switch command {
	case `\bmod`:
		return 0, `\mathbin{\mathrm{mod}}`
	case `\mod`:
		return 1, `\;\;\mathrm{mod}\;#1`
	case `\pmod`:
		return 1, `\;\;(\mathrm{mod}\;#1)`
	case `\pod`:
		return 1, `\;\;(#1)`
	case `\bra`:
		return 1, `\langle{#1}\rvert`
	case `\ket`:
		return 1, `\lvert{#1}\rangle`
	case `\braket`:
		return 1, `\langle{#1}\rangle`
	case `\Bra`:
		return 1, `\left\langle#1\right|`
	case `\Ket`:
		return 1, `\left|#1\right\rangle`
	case `\substack`:
		return 1, `\begin{subarray}{c}#1\end{subarray}`
	case `\varlimsup`:
		return 0, `\operatorname*{\overline{lim}}`
	case `\varliminf`:
		return 0, `\operatorname*{\underline{lim}}`
	case `\varinjlim`:
		return 0, `\operatorname*{\underrightarrow{lim}}`
	case `\varprojlim`:
		return 0, `\operatorname*{\underleftarrow{lim}}`
	case `\TeX`, `\LaTeX`, `\KaTeX`:
		return 0, `\text{` + command[1:] + `}`
	case `\Bbbk`:
		return 0, `\mathbb{k}`
	}
	return 0, ""
}

func (p *parser) drawnOrNamed(name string) (made node, ok bool) {
	if n, found := symbolNamed(name[1:]); found {
		return n, true
	}
	for i := range accents {
		if accents[i].command == name {
			return node{kind: accent, class: ordinary, design: uint8(i), list: p.nodes(p.argument(name))}, true
		}
	}
	for i := range stretches {
		if stretches[i].command == name {
			return node{kind: stretch, class: ordinary, design: uint8(i), list: p.nodes(p.argument(name))}, true
		}
	}
	for i := range labelledArrows {
		if labelledArrows[i].command == name {
			below, _ := p.optionalArgument()
			above := p.argument(name)
			return node{kind: labelledArrow, class: relation, design: uint8(i), list: p.nodes(above, below)}, true
		}
	}
	if isColorOfKhanAcademy(name[1:]) {
		return p.argumentInPlace(name), true
	}
	p.fail("unknown command %s", name)
	return node{}, false
}

func isColorOfKhanAcademy(name string) bool {
	if last := len(name) - 1; last > 0 && name[last] >= 'A' && name[last] <= 'I' {
		name = name[:last]
	}
	switch name {
	case "blue", "teal", "green", "gold", "red", "maroon", "purple", "mint", "gray", "orange", "pink", "kaBlue", "kaGreen":
		return true
	}
	return false
}

func (p *parser) skipColor(of string) {
	if p.takeRawIf("[") {
		p.rawUntil("]")
	}
	p.rawArgument(of)
}

func (p *parser) argumentIn(letters alphabet, of string) node {
	before := p.alphabet
	p.alphabet = letters
	n := p.argument(of)
	p.alphabet = before
	return n
}

func joinedLetters(n node) node {
	if n.kind != group || len(n.list) < 2 {
		return n
	}
	text, ok := textOfSymbols(n.list)
	if !ok {
		return n
	}
	return node{kind: symbol, class: ordinary, text: text}
}

func textOfSymbols(list []node) (string, bool) {
	var b strings.Builder
	for _, n := range list {
		switch {
		case n.kind == symbol && n.class == ordinary:
			b.WriteString(n.text)
		case n.kind == space && n.gap > 0:
			b.WriteByte(' ')
		case n.kind != space:
			return "", false
		}
	}
	return b.String(), true
}

func (p *parser) operatorName(command string) node {
	sign := function
	if p.takeRawIf("*") || command == `\operatornamewithlimits` {
		sign = limitFunction
	}
	n := p.argumentIn(plain, command)
	for i := range n.list {
		if n.list[i].text == "−" {
			n.list[i].text, n.list[i].class = "-", ordinary
		}
	}
	n = joinedLetters(n)
	n.class, n.sign = operator, sign
	return n
}

func classOf(command string) class {
	switch command {
	case `\mathop`:
		return operator
	case `\mathbin`:
		return binary
	case `\mathrel`:
		return relation
	case `\mathopen`:
		return opening
	case `\mathclose`:
		return closing
	case `\mathpunct`:
		return punctuation
	case `\mathinner`:
		return inner
	}
	return ordinary
}

func (p *parser) argumentAs(class class, of string) node {
	n := p.argument(of)
	if n.kind != symbol {
		n = groupOf(p.nodes(n))
	}
	n.class = class
	if class == operator {
		n.sign = limitFunction
	}
	return n
}

func (p *parser) fraction(command string) node {
	top := p.argument(command)
	bottom := p.argument(command)
	n := node{kind: fraction, class: ordinary, list: p.nodes(top, bottom)}
	switch command {
	case `\tfrac`:
		n.flags = asOneCharacter
	case `\binom`, `\dbinom`, `\tbinom`:
		n.flags = withoutBar
		n.text = "()"
	}
	return n
}

func (p *parser) generalFraction(command string) node {
	left := textOf(p.rawArgument(command))
	right := textOf(p.rawArgument(command))
	thickness := textOf(p.rawArgument(command))
	p.rawArgument(command)
	n := p.fraction(command)
	if gap, _ := parseDimension(thickness); gap == 0 && thickness != "" {
		n.flags = withoutBar
	}
	if left != "" || right != "" {
		n.text = string([]rune{p.bracketNamed(left), p.bracketNamed(right)})
	}
	return n
}

func (p *parser) stackedOn(command string) node {
	attached := p.argument(command)
	base := p.argumentWithItsClass(command)
	below, above := node{}, attached
	if command == `\underset` {
		below, above = attached, node{}
	}
	n := node{kind: scripts, class: base.class, sign: base.sign, flags: limitsStacked, list: p.nodes(base, below, above)}
	if command == `\stackrel` {
		n.class = relation
	}
	return n
}

func (p *parser) struckOut(command, marks string) node {
	body := p.argumentWithItsClass(command)
	return node{kind: struck, class: body.class, text: marks, list: p.nodes(body)}
}

func (p *parser) negation() node {
	n := p.argumentWithItsClass(`\not`)
	r, size := utf8.DecodeRuneInString(n.text)
	if n.kind != symbol || !isOneCharacter(n.text) {
		p.fail(`\not needs a single sign to cross out`)
		return n
	}
	if crossed, ok := negatedForm(r); ok && size == len(n.text) {
		n.text = string(crossed)
	} else {
		n.text += combiningSlash
	}
	return n
}

func (p *parser) phantom(command string) node {
	n := node{kind: phantom, class: ordinary}
	switch command {
	case `\hphantom`:
		n.flags = withoutHeight
	case `\vphantom`:
		n.flags = withoutWidth
	}
	n.list = p.nodes(p.argument(command))
	return n
}

func (p *parser) invisibleRule(command string) (made node, ok bool) {
	if p.takeRawIf("[") {
		p.rawUntil("]")
	}
	width, height := p.dimension(command), p.dimension(command)
	if width != 0 && height != 0 {
		p.fail("%s draws a bar", command)
	}
	return node{}, false
}

func (p *parser) dotsBeforeNext() node {
	next := p.peek().text
	var following node
	switch {
	case isCommand(next):
		following, _ = symbolNamed(next[1:])
	case next != endOfFormula:
		following = symbolTyped(next)
	}
	name := "ldots"
	if following.class == binary || following.class == relation || following.sign == bigSign || following.sign == integral {
		name = "cdots"
	}
	n, _ := symbolNamed(name)
	return n
}

func (p *parser) characterByCode() node {
	digits, base, allowed := "", 10, "0123456789"
	if p.takeRawIf(`"`) {
		base, allowed = 16, "0123456789abcdefABCDEF"
	}
	for next := p.peek().text; len(next) == 1 && len(digits) < 8 && strings.Contains(allowed, next); next = p.peek().text {
		digits += p.takeRaw().text
	}
	code, err := strconv.ParseInt(digits, base, 32)
	text := string(rune(code))
	if err != nil || !utf8.ValidRune(rune(code)) || checkPrintable(text) != nil || cellsOf(text) == 0 {
		p.fail(`\char names no character that can be shown`)
	}
	return node{kind: symbol, class: ordinary, text: text}
}

func (p *parser) unreadWithMiddleBars(command string) {
	content := p.rawArgument(command)
	left, bar, right := `\{\,`, `\mid`, `\,\}`
	switch command {
	case `\Braket`:
		left, bar, right = `\left\langle`, `\;\middle|\;`, `\right\rangle`
	case `\Set`:
		left, bar, right = `\left\{\,`, `\;\middle|\;`, `\,\right\}`
	}
	tokens, _ := lex(left)
	depth := 0
	for _, t := range content {
		switch t.text {
		case "{", `\left`:
			depth++
		case "}", `\right`:
			depth--
		case "|":
			if depth == 0 {
				middle, _ := lex(bar)
				tokens = append(tokens, middle...)
				continue
			}
		}
		tokens = append(tokens, t)
	}
	last, _ := lex(right)
	p.unreadTokens(append(tokens, last...))
}

func (p *parser) readTag() {
	if !p.tag.isEmpty() {
		p.fail("a formula has two tags")
	}
	left, right := "(", ")"
	if p.takeRawIf("*") {
		left, right = "", ""
	}
	content := p.words(`\tag`)
	p.tag = groupOf(p.nodes(
		node{kind: symbol, class: ordinary, text: left},
		content,
		node{kind: symbol, class: ordinary, text: right},
	))
}

func textOf(tokens []token) string {
	var b strings.Builder
	for _, t := range tokens {
		b.WriteString(t.text)
	}
	return strings.TrimSpace(b.String())
}
