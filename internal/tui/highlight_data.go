package tui

import "strings"

func isKeyColon(s string, i int) bool {
	return s[i] == ':' && (i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\t')
}

func (x *lexer) endOfQuoted(from int) int {
	mark := x.src[from]
	for j := from + 1; j < len(x.src); j++ {
		switch {
		case mark == '"' && x.src[j] == '\\':
			j++
		case x.src[j] == mark:
			return j + 1
		}
	}
	return -1
}

func (x *lexer) quotedKeyEnd() int {
	end := x.endOfQuoted(x.i)
	if end < 0 {
		return -1
	}
	if next, _ := nextNonSpace(x.src, end); next != ':' {
		return -1
	}
	return end
}

func (x *lexer) paintQuoted(end int, k ink) {
	x.paint(1, k)
	for x.i < end {
		if x.at(0) == '\\' {
			x.escape()
		} else {
			x.paint(1, k)
		}
	}
}

func (x *lexer) yamlKeyEnd() int {
	switch x.at(0) {
	case '"', '\'':
		return x.quotedKeyEnd()
	case '#', '[', '{', '&', '*', '!', '|', '>', '%', '@', '`', 0:
		return -1
	}
	for j := x.i; j < len(x.src); j++ {
		if x.src[j] == '#' && j > 0 && x.src[j-1] == ' ' {
			return -1
		}
		if isKeyColon(x.src, j) {
			return len(strings.TrimRight(x.src[:j], " \t"))
		}
	}
	return -1
}

func (x *lexer) yaml() {
	if x.i > 0 {
		x.yamlValue(0)
		return
	}
	if x.has("---") || x.has("...") {
		x.paint(3, inkPunct)
	}
	if x.at(0) == '%' {
		x.paintRest(inkComment)
		return
	}
	x.skipSpaces()
	column := x.i
	for x.at(0) == '-' && (x.at(1) == ' ' || x.at(1) == 0) {
		column = x.i
		x.paint(1, inkPunct)
		x.skipSpaces()
	}
	if end := x.yamlKeyEnd(); end >= 0 {
		column = x.i
		x.paintTo(end, inkProperty)
		x.skipSpaces()
		x.paint(1, inkPunct)
	}
	x.yamlValue(column)
}

func isBlockHeader(s string) bool {
	rest := strings.TrimLeft(s[1:], "+-0123456789")
	rest = strings.TrimLeft(rest, " \t")
	return rest == "" || rest[0] == '#'
}

func (x *lexer) yamlValue(column int) {
	for x.i < len(x.src) {
		switch c := x.at(0); {
		case c == ' ' || c == '\t':
			x.i++
		case c == '#' && x.afterSpace():
			x.paintRest(inkComment)
		case (c == '&' || c == '*' || c == '!') && x.at(1) != ' ' && x.at(1) != 0:
			x.paintUpTo(inkType, " \t")
		case (c == '|' || c == '>') && isBlockHeader(x.src[x.i:]):
			x.paintUpTo(inkPunct, " \t#")
			x.skipSpaces()
			x.paintRest(inkComment)
			x.push(frame{kind: inYAMLBlock, depth: uint16(min(column, 30000))})
			return
		case c == '"':
			x.openString(1, `"`, multiline|backslashEscapes, langNone)
			return
		case c == '\'':
			x.openString(1, "'", multiline|doubledCloserEscapes, langNone)
			return
		case c == '[' || c == '{':
			x.paint(1, inkPunct)
			x.push(frame{kind: inYAMLFlow, depth: 1})
			return
		default:
			x.yamlPlain("")
		}
	}
}

func (x *lexer) yamlPlain(stops string) {
	end := x.i + 1
	for ; end < len(x.src); end++ {
		c := x.src[end]
		if c == '#' && x.src[end-1] == ' ' || strings.IndexByte(stops, c) >= 0 || stops != "" && isKeyColon(x.src, end) {
			break
		}
	}
	word := strings.TrimRight(x.src[x.i:end], " \t")
	k := yamlScalarInk(word)
	if next, _ := nextNonSpace(x.src, end); stops != "" && next == ':' {
		k = inkProperty
	}
	x.paint(len(word), k)
}

func yamlScalarInk(s string) ink {
	switch s {
	case "true", "false", "True", "False", "TRUE", "FALSE", "null", "Null", "NULL", "~",
		"yes", "no", "Yes", "No", "on", "off", "On", "Off":
		return inkConstant
	}
	if looksNumeric(s) {
		return inkConstant
	}
	return inkText
}

func looksNumeric(s string) bool {
	s = strings.TrimLeft(s, "+-")
	switch s {
	case "inf", "nan", ".inf", ".nan":
		return true
	}
	if !startsNumber(s) {
		return false
	}
	if len(s) > 2 && s[0] == '0' && strings.IndexByte("xXbBoO", s[1]) >= 0 {
		return strings.Trim(s[2:], "0123456789abcdefABCDEF_") == ""
	}
	if isDate(s) {
		return true
	}
	last := s[len(s)-1]
	return (isDigit(last) || last == '.') && strings.Trim(s, "0123456789_.eE+-") == "" && strings.Count(s, ".") <= 1
}

func startsNumber(s string) bool {
	return s != "" && (isDigit(s[0]) || len(s) > 1 && s[0] == '.' && isDigit(s[1]))
}

func isDate(s string) bool {
	isDay := len(s) >= 10 && s[4] == '-' && s[7] == '-'
	isTime := len(s) >= 5 && s[2] == ':'
	return (isDay || isTime) && strings.Trim(s, "0123456789-:.+TZtz ") == ""
}

func (x *lexer) yamlFlow(f *frame) {
	for size := x.size; x.i < len(x.src) && x.size == size; {
		switch c := x.at(0); {
		case c == ' ' || c == '\t':
			x.i++
		case c == '#' && x.afterSpace():
			x.paintRest(inkComment)
		case c == '[' || c == '{':
			f.deeper()
			x.paint(1, inkPunct)
		case c == ']' || c == '}':
			x.paint(1, inkPunct)
			f.shallower()
			if f.depth == 0 {
				x.pop()
			}
		case c == ',' || c == ':' || c == '?':
			x.paint(1, inkPunct)
		case c == '"' || c == '\'':
			switch end := x.quotedKeyEnd(); {
			case end >= 0:
				x.paintQuoted(end, inkProperty)
			case c == '"':
				x.openString(1, `"`, multiline|backslashEscapes, langNone)
			default:
				x.openString(1, "'", multiline|doubledCloserEscapes, langNone)
			}
		case c == '&' || c == '*' || c == '!':
			x.paintUpTo(inkType, " \t,[]{}")
		default:
			x.yamlPlain(",[]{}")
		}
	}
}

func (x *lexer) yamlBlock(f *frame) {
	if x.i == 0 {
		indent := len(x.src) - len(strings.TrimLeft(x.src, " \t"))
		if indent <= int(f.depth) && indent < len(x.src) {
			x.pop()
			return
		}
	}
	x.paintRest(inkString)
}

func (x *lexer) tomlHeader() {
	for x.at(0) == '[' {
		x.paint(1, inkPunct)
	}
	end := len(x.src)
	if k := strings.IndexByte(x.src[x.i:], ']'); k >= 0 {
		end = x.i + k
	}
	x.paintTo(end, inkTypeName)
	for x.at(0) == ']' {
		x.paint(1, inkPunct)
	}
}

func (x *lexer) toml(f *frame) {
	if x.i == 0 && f.depth == 0 {
		x.skipSpaces()
		if x.at(0) == '[' {
			x.tomlHeader()
		}
	}
	for size := x.size; x.i < len(x.src) && x.size == size; {
		switch c := x.at(0); {
		case c == ' ' || c == '\t':
			x.i++
		case c == '#':
			x.paintRest(inkComment)
		case x.has(`"""`):
			x.openString(3, `"""`, multiline|backslashEscapes, langNone)
		case x.has("'''"):
			x.openString(3, "'''", multiline, langNone)
		case c == '"' || c == '\'':
			x.tomlQuoted()
		case c == '[' || c == '{':
			f.deeper()
			x.paint(1, inkPunct)
		case c == ']' || c == '}':
			f.shallower()
			x.paint(1, inkPunct)
		default:
			x.tomlBare()
		}
	}
}

func (x *lexer) tomlQuoted() {
	end := x.endOfQuoted(x.i)
	if end < 0 {
		x.paintRest(inkString)
		return
	}
	k := inkString
	if next, _ := nextNonSpace(x.src, end); next == '=' || next == '.' {
		k = inkProperty
	}
	if x.at(0) == '"' {
		x.paintQuoted(end, k)
		return
	}
	x.paintTo(end, k)
}

func (x *lexer) tomlBare() {
	end := x.i
	for end < len(x.src) && (isNameByte(x.src[end]) || strings.IndexByte("+-.:", x.src[end]) >= 0) {
		end++
	}
	if end == x.i {
		x.paint(1, inkPunct)
		return
	}
	k := inkText
	switch next, _ := nextNonSpace(x.src, end); {
	case next == '=':
		k = inkProperty
	case x.src[x.i:end] == "true" || x.src[x.i:end] == "false" || looksNumeric(x.src[x.i:end]) || isDigit(x.at(0)):
		k = inkConstant
	}
	x.paintTo(end, k)
}

func (x *lexer) ini() {
	if x.i == 0 && x.iniKey() {
		return
	}
	switch c := x.at(0); {
	case c == ' ' || c == '\t':
		x.i++
	case (c == '#' || c == ';') && x.afterSpace():
		x.paintRest(inkComment)
	case c == '"' || c == '\'':
		text := quote{open: x.src[x.i : x.i+1], shut: x.src[x.i : x.i+1], esc: '\\'}
		if !x.closesOnThisLine(&text) {
			x.paint(1, inkText)
			return
		}
		x.openString(1, text.shut, backslashEscapes, langNone)
	case c == '$' && (x.at(1) == '{' || isNameStart(x.at(1))):
		x.substitute(langShell)
	default:
		end := x.i + 1
		for end < len(x.src) && strings.IndexByte(" \t$\"'", x.src[end]) < 0 {
			end++
		}
		x.paintTo(end, yamlScalarInk(x.src[x.i:end]))
	}
}

func (x *lexer) iniKey() bool {
	x.skipSpaces()
	switch x.at(0) {
	case '#', ';':
		x.paintRest(inkComment)
		return true
	case '[':
		x.tomlHeader()
		return true
	}
	if x.has("export ") {
		x.paint(len("export"), inkKeyword)
		x.skipSpaces()
	}
	equals := strings.IndexByte(x.src[x.i:], '=')
	if colon := strings.IndexByte(x.src[x.i:], ':'); equals < 0 || colon >= 0 && colon < equals {
		equals = colon
	}
	if equals < 0 {
		return x.i > 0
	}
	at := x.i + equals
	x.paintTo(len(strings.TrimRight(x.src[:at], " \t")), inkProperty)
	x.paintTo(at, inkText)
	x.paint(1, inkPunct)
	return true
}

func (x *lexer) json() {
	switch c := x.at(0); {
	case c == ' ' || c == '\t':
		x.i++
	case x.has("//"):
		x.paintRest(inkComment)
	case x.has("/*"):
		x.openComment(2, "*/", false)
	case c == '"' || c == '\'':
		x.jsonString()
	case isDigit(c):
		x.number()
	case (c == '-' || c == '+' || c == '.') && isDigit(x.at(1)):
		x.paint(1, inkConstant)
		x.number()
	case isNameStart(c) || c == '$':
		x.jsonWord()
	default:
		x.paint(1, inkPunct)
	}
}

func (x *lexer) jsonString() {
	end := x.endOfQuoted(x.i)
	if end < 0 {
		x.paintRest(inkString)
		return
	}
	k := inkString
	if next, _ := nextNonSpace(x.src, end); next == ':' {
		k = inkProperty
	}
	x.paintQuoted(end, k)
}

func (x *lexer) jsonWord() {
	end := nameEnd(x.src, x.i+1, "$-")
	k := inkText
	switch x.src[x.i:end] {
	case "true", "false", "null", "Infinity", "NaN":
		k = inkConstant
	}
	if next, _ := nextNonSpace(x.src, end); next == ':' {
		k = inkProperty
	}
	x.paintTo(end, k)
}

const (
	cssInSelector = 1 << iota
	cssInValue
	cssInAtRule

	cssStatement = cssInSelector | cssInValue | cssInAtRule
)

const longestSelectorScan = 400

func (x *lexer) css(f *frame) {
	switch c := x.at(0); {
	case c == ' ' || c == '\t':
		x.i++
	case x.has("/*"):
		x.openComment(2, "*/", false)
	case x.has("//") && f.lang == langSCSS && x.at(-1) != ':':
		x.paintRest(inkComment)
	case c == '"' || c == '\'':
		x.openString(1, x.src[x.i:x.i+1], backslashEscapes, langNone)
	case x.has("#{"):
		f.subDepth++
		x.paint(2, inkPunct)
	case c == '{':
		f.deeper()
		x.cssBoundary(f)
	case c == '}' && f.subDepth > 0:
		f.subDepth--
		x.paint(1, inkPunct)
	case c == '}':
		f.shallower()
		x.cssBoundary(f)
	case c == ';':
		x.cssBoundary(f)
	case !f.has(cssStatement):
		x.cssStatementStart(f)
	case f.has(cssInSelector):
		x.cssSelector()
	default:
		x.cssValue(f)
	}
}

func (x *lexer) cssBoundary(f *frame) {
	f.set(cssStatement, false)
	x.paint(1, inkPunct)
}

func (x *lexer) cssStatementStart(f *frame) {
	switch c := x.at(0); {
	case c == '@' && !x.has("@{"):
		f.set(cssInAtRule, true)
		x.paint(1, inkKeyword)
		name := x.paintName(inkKeyword, "-")
		x.skipSpaces()
		switch name {
		case "mixin", "function":
			x.paintName(inkFuncName, "-")
		case "include":
			x.paintName(inkCall, "-.")
		}
	case c == '$' || x.has("--"):
		f.set(cssInValue, true)
		x.paint(1, inkVariable)
		x.paintName(inkVariable, "-")
	case x.looksLikeSelector(f):
		f.set(cssInSelector, true)
	default:
		x.paintName(inkProperty, "-")
		x.skipSpaces()
		if x.at(0) == ':' {
			f.set(cssInValue, true)
			x.paint(1, inkPunct)
			return
		}
		f.set(cssInValue, true)
	}
}

func (x *lexer) looksLikeSelector(f *frame) bool {
	parens := 0
	for j := x.i; j < len(x.src) && j < x.i+longestSelectorScan; j++ {
		switch c := x.src[j]; {
		case c == '#' && j+1 < len(x.src) && x.src[j+1] == '{':
			if k := strings.IndexByte(x.src[j:], '}'); k > 0 {
				j += k
			}
		case c == '"' || c == '\'':
			if end := x.endOfQuoted(j); end > 0 {
				j = end - 1
			}
		case c == '(':
			parens++
		case c == ')':
			parens--
		case c == '{':
			return true
		case (c == ';' || c == '}') && parens <= 0:
			return false
		}
	}
	trimmed := strings.TrimRight(x.src, " \t")
	declares := strings.HasSuffix(trimmed, ":") || strings.Contains(x.src[x.i:], ": ")
	return f.depth == 0 || strings.HasSuffix(trimmed, ",") || strings.IndexByte(".#&*>+~[:", x.at(0)) >= 0 || !declares
}

func (x *lexer) cssSelector() {
	switch c := x.at(0); {
	case (c == '.' || c == '%') && isNameStart(x.at(1)) || c == '.' && x.at(1) == '-' || c == '#':
		x.paintTo(nameEnd(x.src, x.i+1, "-"), inkType)
	case c == ':':
		end := x.i + 1
		if x.at(1) == ':' {
			end++
		}
		x.paintTo(nameEnd(x.src, end, "-"), inkCall)
	case c == '[':
		x.paint(1, inkPunct)
		x.paintName(inkProperty, "-")
	case c == '$':
		x.paint(1, inkVariable)
		x.paintName(inkVariable, "-")
	case isDigit(c):
		x.number()
		if x.at(0) == '%' {
			x.paint(1, inkConstant)
		}
	case isNameStart(c):
		x.paintName(inkKeyword, "-")
	default:
		x.paint(1, inkPunct)
	}
}

func (x *lexer) cssValue(f *frame) {
	switch c := x.at(0); {
	case c == '#' && isHex(x.at(1)):
		x.paintTo(nameEnd(x.src, x.i+1, ""), inkConstant)
	case isDigit(c) || (c == '.' || c == '-' || c == '+') && (isDigit(x.at(1)) || x.at(1) == '.' && isDigit(x.at(2))):
		if !isDigit(c) {
			x.paint(1, inkConstant)
		}
		x.number()
		if x.at(0) == '%' {
			x.paint(1, inkConstant)
		}
	case (c == '$' || c == '@') && isNameStart(x.at(1)):
		x.paint(1, inkVariable)
		x.paintName(inkVariable, "-")
	case c == '!' && isNameStart(x.at(1)):
		x.paint(1, inkKeyword)
		x.paintName(inkKeyword, "-")
	case isNameStart(c) || c == '-' && (isNameStart(x.at(1)) || x.at(1) == '-'):
		x.cssWord(f)
	default:
		x.paint(1, inkPunct)
	}
}

func (x *lexer) cssWord(f *frame) {
	end := nameEnd(x.src, x.i+1, "-")
	word := x.src[x.i:end]
	next, _ := nextNonSpace(x.src, end)
	k := inkText
	switch {
	case end < len(x.src) && x.src[end] == '(':
		k = inkCall
	case strings.HasPrefix(word, "--"):
		k = inkVariable
	case !f.has(cssInAtRule):
	case word == "and" || word == "or" || word == "not" || word == "only" || word == "from" || word == "to" || word == "as" || word == "if":
		k = inkKeyword
	case next == ':':
		k = inkProperty
	}
	x.paintTo(end, k)
}

const nginxInDirective = 1

func (x *lexer) nginx(f *frame) {
	switch c := x.at(0); {
	case c == ' ' || c == '\t':
		x.i++
	case c == '#' && (x.afterSpace() || strings.IndexByte(";{}", x.at(-1)) >= 0):
		x.paintRest(inkComment)
	case c == '"' || c == '\'':
		f.set(nginxInDirective, true)
		x.openString(1, x.src[x.i:x.i+1], multiline|backslashEscapes, langNone)
	case c == '$':
		f.set(nginxInDirective, true)
		x.substitute(langShell)
	case c == '{' || c == '}' || c == ';':
		f.set(nginxInDirective, false)
		x.paint(1, inkPunct)
	default:
		end := x.i + 1
		for end < len(x.src) && strings.IndexByte(" \t;{}$\"'", x.src[end]) < 0 {
			end++
		}
		x.paintTo(end, nginxWordInk(f, x.src[x.i:end]))
		f.set(nginxInDirective, true)
	}
}

func nginxWordInk(f *frame, word string) ink {
	switch {
	case !f.has(nginxInDirective):
		return inkKeyword
	case word == "on" || word == "off":
		return inkConstant
	case word == "~" || word == "~*" || word == "=" || word == "^~":
		return inkPunct
	case isDigit(word[0]) && strings.Trim(word, "0123456789.:kKmMgGsSdhwy") == "":
		return inkConstant
	}
	return inkText
}

func (x *lexer) latexCommand(k ink) {
	if !letter(x.at(1)) {
		x.paint(2, inkEscape)
		return
	}
	end := x.i + 1
	for end < len(x.src) && letter(x.src[end]) {
		end++
	}
	if end < len(x.src) && x.src[end] == '*' {
		end++
	}
	name := x.src[x.i:end]
	environment := name == `\begin` || name == `\end`
	if environment {
		k = inkKeyword
	}
	x.paintTo(end, k)
	if environment && x.at(0) == '{' {
		x.paint(1, inkPunct)
		if end := strings.IndexAny(x.src[x.i:], `}\`); end > 0 {
			x.paint(end, inkType)
		}
	}
}

func (x *lexer) latex() {
	switch c := x.at(0); {
	case c == '%':
		x.paintRest(inkComment)
	case x.has(`\[`):
		x.push(frame{kind: inMath, closer: `\]`})
		x.paint(2, inkString)
	case x.has(`\(`):
		x.push(frame{kind: inMath, closer: `\)`})
		x.paint(2, inkString)
	case c == '\\':
		x.latexCommand(inkKeyword)
	case x.has("$$"):
		x.push(frame{kind: inMath, closer: "$$"})
		x.paint(2, inkString)
	case c == '$':
		x.push(frame{kind: inMath, closer: "$"})
		x.paint(1, inkString)
	case strings.IndexByte("{}[]&~^_", c) >= 0:
		x.paint(1, inkPunct)
	default:
		x.paintUpTo(inkText, `%\${}[]&~^_`)
	}
}

func (x *lexer) math(f *frame) {
	switch c := x.at(0); {
	case x.has(f.closer):
		x.paint(len(f.closer), inkString)
		x.pop()
	case c == '%':
		x.paintRest(inkComment)
	case c == '\\':
		x.latexCommand(inkCall)
	case isDigit(c):
		x.number()
	case strings.IndexByte("{}[]()&~^_=+-*/<>|,", c) >= 0:
		x.paint(1, inkPunct)
	default:
		x.paint(1, inkText)
	}
}
