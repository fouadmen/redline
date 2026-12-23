package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type byteSet [4]uint64

func (s *byteSet) add(c byte)      { s[c>>6] |= 1 << (c & 63) }
func (s *byteSet) has(c byte) bool { return s[c>>6]&(1<<(c&63)) != 0 }

type grammar struct {
	id           lang
	words        vocabulary
	line         []string
	block        []blockComment
	quotes       []quote
	innerBytes   string
	finalBytes   string
	capitalTypes bool
	pascalCalls  bool
	pascalNames  bool
	typeFirst    bool
	tagNames     bool
	juxtaposes   bool
	foldCase     bool
	macros       bool
	receivers    bool
	jsx          bool
	keywordKeys  bool
	hook         func(x *lexer, f *frame) bool
	typeAt       func(x *lexer, end int) bool
	openers      byteSet
}

func (g *grammar) noteOpeners() {
	for _, marker := range g.line {
		g.openers.add(marker[0])
	}
	for _, b := range g.block {
		g.openers.add(b.open[0])
	}
	for _, q := range g.quotes {
		g.openers.add(q.open[0])
	}
}

type blockComment struct {
	open, shut string
	nests      bool
}

const (
	codeAfterValue = 1 << iota
	codeInPlaceholder
	codeSingleLine
)

func (x *lexer) code(f *frame) {
	g := f.lang.grammar()
	for size := x.size; x.i < len(x.src) && x.size == size; {
		c := x.src[x.i]
		switch {
		case c == ' ' || c == '\t':
			x.i++
		case f.closer != "" && f.depth == 0 && x.has(f.closer):
			x.paint(len(f.closer), closerInk(f.closer))
			x.pop()
		case g.hook != nil && g.hook(x, f):
		case g.openers.has(c) && (x.codeComment(g) || x.codeQuote(g, f)):
		case isDigit(c) || c == '.' && isDigit(x.at(1)) && !f.has(codeAfterValue):
			x.number()
			f.set(codeAfterValue, true)
		case isNameStart(c):
			x.codeName(g, f)
		default:
			x.codePunct(g, f)
		}
	}
}

func closerInk(closer string) ink {
	if closer == "?>" {
		return inkKeyword
	}
	return inkPunct
}

func (x *lexer) codeComment(g *grammar) bool {
	for _, b := range g.block {
		if x.has(b.open) {
			x.openComment(len(b.open), b.shut, b.nests)
			return true
		}
	}
	for _, marker := range g.line {
		if x.has(marker) {
			x.paintRest(inkComment)
			return true
		}
	}
	return false
}

func (x *lexer) codeQuote(g *grammar, f *frame) bool {
	for i := range g.quotes {
		q := &g.quotes[i]
		if x.has(q.open) && (!q.closedOnly || x.closesOnThisLine(q)) {
			f.set(codeAfterValue, true)
			x.openString(len(q.open), q.shut, q.flags(), g.id)
			return true
		}
	}
	return false
}

func (x *lexer) codeName(g *grammar, f *frame) {
	end := nameEnd(x.src, x.i+1, g.innerBytes)
	if g.finalBytes != "" && end < len(x.src) && strings.IndexByte(g.finalBytes, x.src[end]) >= 0 && (end+1 == len(x.src) || x.src[end+1] != '=') {
		end++
	}
	k := x.inkForName(g, f, x.src[x.i:end], end)
	if g.macros && k == inkCall && end < len(x.src) && x.src[end] == '!' {
		end++
	}
	x.paintTo(end, k)
}

func (x *lexer) inkForName(g *grammar, f *frame, name string, end int) ink {
	known, ok := g.lookup(name)
	member := x.afterDot()
	next, _ := nextNonSpace(x.src, end)
	isKey := g.keywordKeys && next == ':' && x.followsBraceOrComma()
	if ok && !member && !isKey && (!known.is(softKeyword) || spaceThenName(x.src, end)) {
		f.set(codeAfterValue, known.ink() != inkKeyword)
		if pending := known.definition(); pending != inkText {
			f.ink, f.subDepth = pending, 0
		}
		if name == "extends" || name == "implements" {
			f.ink = inkText
		}
		return known.ink()
	}
	f.set(codeAfterValue, true)
	if pending := f.ink; pending != inkText && f.subDepth == 0 && !nameContinues(x.src, end) {
		f.ink = inkText
		if pending == inkTypeName && g.tagNames && usesTagName(x.src, end) {
			return inkType
		}
		return pending
	}
	switch {
	case g.macros && end+1 < len(x.src) && x.src[end] == '!' && x.src[end+1] != '=':
		return inkCall
	case g.capitalTypes && looksLikeType(name) && (!g.pascalCalls || !member && next != '(') && (!g.pascalNames || x.standsAsType(end)):
		return inkType
	case g.typeAt != nil && g.typeAt(x, end):
		return inkType
	case next == '(' && !g.juxtaposes:
		if g.typeFirst && x.followsTypeName() {
			return inkFuncName
		}
		return inkCall
	}
	return inkText
}

func (g *grammar) lookup(name string) (word, bool) {
	var buf [24]byte
	if g.foldCase && len(name) <= len(buf) {
		w, ok := g.words[string(appendLower(buf[:0], name))]
		return w, ok
	}
	w, ok := g.words[name]
	return w, ok
}

func appendLower(b []byte, s string) []byte {
	for i := range len(s) {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b = append(b, c)
	}
	return b
}

func spaceThenName(s string, end int) bool {
	next, at := nextNonSpace(s, end)
	return at > end && (isNameByte(next) || strings.IndexByte("\"'`{*#[@<", next) >= 0)
}

func (x *lexer) followsBraceOrComma() bool {
	before := strings.TrimRight(x.src[:x.i], " ")
	return strings.HasSuffix(before, "{") || strings.HasSuffix(before, ",")
}

func usesTagName(s string, end int) bool {
	next, at := nextNonSpace(s, end)
	if isNameStart(next) {
		return !strings.HasPrefix(s[at:], "final")
	}
	return next != 0 && strings.IndexByte("*&)>,", next) >= 0
}

const longestTypeArguments = 100

func skipTypeArguments(s string, at int) int {
	depth := 0
	for j := at; j < len(s) && j < at+longestTypeArguments; j++ {
		switch {
		case s[j] == '<':
			depth++
		case depth == 0:
			return at
		case s[j] == '>':
			depth--
			if depth == 0 {
				return j + 1
			}
		}
	}
	return at
}

func (x *lexer) standsAsType(end int) bool {
	if x.followsTypeName() {
		return false
	}
	next, _ := nextNonSpace(x.src, end)
	if isNameStart(next) || next != 0 && strings.IndexByte("<[?>.){", next) >= 0 {
		return true
	}
	before := strings.TrimRight(x.src[:x.i], " ")
	return strings.HasSuffix(before, "new") || strings.HasSuffix(before, ":")
}

func nameContinues(s string, end int) bool {
	end = skipTypeArguments(s, end)
	return end+1 < len(s) && (s[end] == '.' && isNameStart(s[end+1]) || s[end] == ':' && s[end+1] == ':')
}

func looksLikeType(name string) bool {
	r, size := utf8.DecodeRuneInString(name)
	if !unicode.IsUpper(r) {
		return false
	}
	if size == len(name) {
		return true
	}
	for i := size; i < len(name); i++ {
		if name[i] >= 'a' && name[i] <= 'z' {
			return true
		}
	}
	return false
}

func (x *lexer) followsTypeName() bool {
	s, i := x.src, x.i
	skipPointers := func() {
		for i > 0 && (s[i-1] == '*' || s[i-1] == '&') {
			i--
		}
	}
	skipPointers()
	pointerOnName, spaced := i < x.i, false
	for i > 0 && s[i-1] == ' ' {
		i, spaced = i-1, true
	}
	if !spaced {
		return false
	}
	if !pointerOnName {
		skipPointers()
	}
	if i == 0 {
		return false
	}
	switch c := s[i-1]; {
	case c == '>' || c == ']':
		return i >= 2 && strings.IndexByte(" -=", s[i-2]) < 0
	case isNameByte(c):
		return x.inks[i-1] == inkText || x.inks[i-1] == inkType
	}
	return false
}

func (x *lexer) codePunct(g *grammar, f *frame) {
	c := x.src[x.i]
	afterValue := false
	switch c {
	case '(', '[', '{':
		f.deeper()
		receiver := g.receivers && c == '(' && x.at(-1) == ' '
		if f.ink != inkText && (f.subDepth > 0 || receiver) {
			f.subDepth++
		}
	case ')', ']', '}':
		f.shallower()
		f.subDepth = max(f.subDepth, 1) - 1
		afterValue = c != '}'
	case '<':
		if f.ink != inkText {
			f.subDepth++
		}
	case '>':
		f.subDepth = max(f.subDepth, 1) - 1
	}
	if f.ink != inkText && f.subDepth == 0 && strings.IndexByte("*<>.:)&!", c) < 0 {
		f.ink = inkText
	}
	f.set(codeAfterValue, afterValue)
	x.paint(1, inkPunct)
}
