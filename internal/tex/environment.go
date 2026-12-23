package tex

import (
	"slices"
	"strconv"
	"strings"
)

func (p *parser) environment() node {
	name := textOf(p.rawArgument(`\begin`))
	g, brackets := p.gridNamed(name)
	if g == nil {
		p.fail("the environment %s can't be laid out", name)
		return node{}
	}
	defer p.enterScope()()
	p.rowsUntil(`\end`, g)
	if end := textOf(p.rawArgument(`\end`)); end != name {
		p.fail(`\begin{%s} ends with \end{%s}`, name, end)
	}
	n := node{kind: table, class: inner, grid: g}
	if brackets == "" {
		return n
	}
	return fenceAround(brackets, p.nodes(groupOf(p.nodes(n))))
}

func (p *parser) gridNamed(name string) (g *grid, brackets string) {
	base, starred := strings.CutSuffix(name, "*")
	switch base {
	case "matrix", "pmatrix", "bmatrix", "Bmatrix", "vmatrix", "Vmatrix":
		g = &grid{kind: matrixGrid, spreadsPairs: true, columns: "c"}
		if starred && p.takeRawIf("[") {
			g.columns = textOf(p.rawUntil("]"))
			if g.columns == "" || strings.Trim(g.columns, "lcr") != "" {
				p.fail("%s aligns its columns with l, c or r", name)
			}
		}
		return g, matrixBrackets(base)
	case "smallmatrix":
		return &grid{kind: matrixGrid, style: scriptStyle, columns: "c"}, ""
	case "cases":
		return &grid{kind: casesGrid, columns: "l"}, "{."
	case "dcases":
		return &grid{kind: casesGrid, style: displayStyle, columns: "l"}, "{."
	case "rcases":
		return &grid{kind: casesGrid, columns: "l"}, ".}"
	case "drcases":
		return &grid{kind: casesGrid, style: displayStyle, columns: "l"}, ".}"
	case "array":
		return p.gridWithColumns(name, &grid{kind: matrixGrid}), ""
	case "darray":
		return p.gridWithColumns(name, &grid{kind: matrixGrid, style: displayStyle}), ""
	case "subarray":
		return p.gridWithColumns(name, &grid{kind: limitLinesGrid, style: scriptStyle}), ""
	case "aligned", "split":
		return &grid{kind: alignedGrid, style: displayStyle, columns: "rl"}, ""
	case "align":
		return &grid{kind: alignedGrid, style: displayStyle, columns: "rl", ownsTags: true}, ""
	case "alignedat":
		p.rawArgument(name)
		return &grid{kind: alignedWithoutGapsGrid, style: displayStyle, columns: "rl"}, ""
	case "alignat":
		p.rawArgument(name)
		return &grid{kind: alignedWithoutGapsGrid, style: displayStyle, columns: "rl", ownsTags: true}, ""
	case "gathered":
		return &grid{kind: linesGrid, style: displayStyle, columns: "c"}, ""
	case "gather", "equation":
		return &grid{kind: linesGrid, style: displayStyle, columns: "c", ownsTags: true}, ""
	case "multline":
		return &grid{kind: linesGrid, style: displayStyle, columns: "l", ownsTags: true}, ""
	}
	return nil, ""
}

func matrixBrackets(environment string) string {
	switch environment {
	case "pmatrix":
		return "()"
	case "bmatrix":
		return "[]"
	case "Bmatrix":
		return "{}"
	case "vmatrix":
		return "||"
	case "Vmatrix":
		return "‖‖"
	}
	return ""
}

func (p *parser) gridWithColumns(name string, g *grid) *grid {
	var c columnReader
	c.read(p.rawArgument(name))
	if c.unusual || len(c.columns) == 0 {
		p.fail("the columns of %s are too unusual", name)
		return g
	}
	c.endColumn()
	g.columns, g.columnRules = string(c.columns), string(c.rules)
	return g
}

const (
	maxColumns     = 100
	maxColumnSteps = 1000
)

type columnReader struct {
	steps   int
	columns []byte
	rules   []byte
	rule    byte
	unusual bool
}

func (c *columnReader) endColumn() {
	c.rules = append(c.rules, max(c.rule, noRule))
	c.rule = noRule
}

func (c *columnReader) read(spec []token) {
	for i := 0; i < len(spec) && !c.unusual; i++ {
		c.steps++
		switch t := spec[i].text; t {
		case "l", "c", "r":
			c.endColumn()
			c.columns = append(c.columns, t[0])
		case "|":
			c.rule = addRule(c.rule)
		case ":":
			c.rule = dashedRule
		case "@", "!":
			insert, length := bracedTokens(spec[i+1:])
			c.unusual = length == 0 || !onlySpacing(insert)
			i += length
		case "*":
			times, length := bracedTokens(spec[i+1:])
			i += length
			repeated, length := bracedTokens(spec[i+1:])
			i += length
			count, err := strconv.Atoi(textOf(times))
			if err != nil || count > maxColumns {
				c.unusual = true
			}
			for range count {
				c.read(repeated)
			}
		case wordSpace:
		default:
			c.unusual = true
		}
		c.unusual = c.unusual || c.steps > maxColumnSteps || len(c.columns) > maxColumns
	}
}

func addRule(before byte) byte {
	if before == singleRule {
		return doubleRule
	}
	return singleRule
}

func bracedTokens(spec []token) (inside []token, length int) {
	depth := 0
	for i, t := range spec {
		switch t.text {
		case "{":
			depth++
		case "}":
			depth--
		}
		if depth == 0 {
			if i == 0 {
				return spec[:1], 1
			}
			return spec[1:i], i + 1
		}
	}
	return nil, 0
}

func onlySpacing(insert []token) bool {
	return !slices.ContainsFunc(insert, func(t token) bool { return gapOf(t.text) == 0 && t.text != wordSpace })
}

func (p *parser) rowsUntil(end string, g *grid) {
	outerTag := p.tag
	var rules []byte
	for {
		p.tag = node{}
		rules = append(rules, p.rowRule())
		cells := [][]node{p.list()}
		for p.peek().text == "&" && g.kind != linesGrid {
			p.next()
			cells = append(cells, p.list())
		}
		if !g.ownsTags && !p.tag.isEmpty() {
			outerTag = p.tag
			p.tag = node{}
		}
		isBlank := len(cells) == 1 && len(cells[0]) == 0 && p.tag.isEmpty()
		t := p.next().text
		if t != end || !isBlank || len(g.rows) == 0 {
			g.rows = append(g.rows, cells)
			g.tags = append(g.tags, p.tag)
		}
		if t == end {
			break
		}
		if t != `\\` && t != `\cr` && t != `\newline` {
			p.failAt(t)
			break
		}
		p.takeRawIf("*")
		p.skipRowSpacing()
	}
	if strings.Trim(string(rules), string(rune(noRule))) != "" {
		g.rowRules = string(rules)
	}
	p.tag = outerTag
}

func (p *parser) rowRule() byte {
	var rule byte = noRule
	for {
		switch p.peek().text {
		case `\hline`:
			rule = addRule(rule)
		case `\hdashline`:
			rule = dashedRule
		default:
			return rule
		}
		p.next()
	}
}

func (p *parser) skipRowSpacing() {
	if !p.rawNextIs("[") {
		return
	}
	closing := -1
	for i := len(p.unread) - 2; i >= max(0, len(p.unread)-12); i-- {
		if p.unread[i].text == "]" {
			closing = i
			break
		}
	}
	if closing < 0 {
		return
	}
	inside := slices.Clone(p.unread[closing+1 : len(p.unread)-1])
	slices.Reverse(inside)
	if _, ok := parseDimension(textOf(inside)); ok {
		p.unread = p.unread[:closing]
	}
}
