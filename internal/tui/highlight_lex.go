package tui

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type ink uint8

const (
	inkText ink = iota
	inkPunct
	inkComment
	inkString
	inkEscape
	inkConstant
	inkKeyword
	inkType
	inkCall
	inkFuncName
	inkTypeName
	inkProperty
	inkVariable
	inkLifetime
	inkCount
)

func inksOf(t *theme) [inkCount]style {
	return [inkCount]style{
		inkText:     {fg: t.text},
		inkPunct:    {fg: t.muted},
		inkComment:  {fg: t.note, attr: italic},
		inkString:   {fg: t.str},
		inkEscape:   {fg: t.num},
		inkConstant: {fg: t.num},
		inkKeyword:  {fg: t.key},
		inkType:     {fg: t.typ},
		inkCall:     {fg: t.fn},
		inkFuncName: {fg: t.fn, attr: bold},
		inkTypeName: {fg: t.typ, attr: bold},
		inkProperty: {fg: t.fn},
		inkVariable: {fg: t.typ},
		inkLifetime: {fg: t.typ, attr: italic},
	}
}

type kind uint8

const (
	inCode kind = iota
	inString
	inComment
	inCommentUntilLine
	inHeredoc
	inShell
	inShellParameter
	inMakeReference
	inDockerfile
	inMakefile
	inSession
	inMarkup
	inTag
	inJSXText
	inYAML
	inYAMLFlow
	inYAMLBlock
	inTOML
	inINI
	inJSON
	inCSS
	inNginx
	inLaTeX
	inMath
)

type frame struct {
	closer   string
	depth    uint16
	flags    uint16
	kind     kind
	lang     lang
	ink      ink
	subDepth uint8
}

type stack struct {
	frames      [8]frame
	embedCloser string
	size        uint8
	embedDepth  uint8
}

type lexer struct {
	stack
	src, line string
	i         int
	inks      []ink
	heredocs  []frame
	unpaired  uint8
	row       []span
}

func (f *frame) has(flag uint16) bool { return f.flags&flag != 0 }

func (f *frame) set(flag uint16, on bool) {
	if on {
		f.flags |= flag
	} else {
		f.flags &^= flag
	}
}

func (f *frame) deeper() {
	if f.depth < 30000 {
		f.depth++
	}
}

func (f *frame) shallower() {
	if f.depth > 0 {
		f.depth--
	}
}

func stackOf(f frame) stack {
	s := stack{size: 1}
	s.frames[0] = f
	return s
}

func (s *stack) top() *frame { return &s.frames[s.size-1] }

func (s *stack) push(f frame) {
	if int(s.size) < len(s.frames) {
		s.frames[s.size] = f
		s.size++
	}
}

func (s *stack) pop() {
	if s.size > 1 {
		s.dropTo(s.size - 1)
	}
}

func (s *stack) dropTo(size uint8) {
	for s.size > size {
		s.size--
		s.frames[s.size] = frame{}
	}
}

func (x *lexer) scanLine(l string) {
	x.src, x.line, x.i, x.unpaired = l, l, 0, 0
	x.inks = slices.Grow(x.inks[:0], len(l))[:len(l)]
	clear(x.inks)
	x.heredocs = x.heredocs[:0]
	x.stopAtEmbedCloser()
	stalls := 0
	for {
		if x.i >= len(x.src) {
			if len(x.src) == len(x.line) {
				break
			}
			x.leaveEmbedded()
			continue
		}
		before := x.i
		x.step()
		if x.i > before {
			stalls = 0
		} else if stalls++; stalls > 4 {
			x.i, stalls = before+1, 0
		}
	}
	x.finishLine()
}

func (x *lexer) step() {
	switch f := x.top(); f.kind {
	case inCode:
		x.code(f)
	case inString:
		x.stringBody(f, f.closer)
	case inComment:
		x.commentBody(f)
	case inCommentUntilLine:
		if x.i == 0 && f.closer != "" && strings.HasPrefix(x.src, f.closer) {
			x.pop()
		}
		x.paintRest(inkComment)
	case inHeredoc:
		x.heredocBody(f)
	case inShell:
		x.shell(f)
	case inShellParameter:
		x.shellParameter(f)
	case inMakeReference:
		x.makeReference(f)
	case inDockerfile:
		x.dockerfile(f)
	case inMakefile:
		x.makefile(f)
	case inSession:
		x.session(f)
	case inMarkup:
		x.markup(f)
	case inTag:
		x.tag(f)
	case inJSXText:
		x.jsxText(f)
	case inYAML:
		x.yaml()
	case inYAMLFlow:
		x.yamlFlow(f)
	case inYAMLBlock:
		x.yamlBlock(f)
	case inTOML:
		x.toml(f)
	case inINI:
		x.ini()
	case inJSON:
		x.json()
	case inCSS:
		x.css(f)
	case inNginx:
		x.nginx(f)
	case inLaTeX:
		x.latex()
	case inMath:
		x.math(f)
	}
}

func (x *lexer) finishLine() {
	for i := uint8(1); i < x.size; i++ {
		if x.frames[i].kind == inString && !x.frames[i].has(multiline) {
			x.dropTo(i)
			break
		}
	}
	for x.lineEnded(x.top()) && x.size > 1 {
		x.pop()
	}
	for i := len(x.heredocs) - 1; i >= 0; i-- {
		x.push(x.heredocs[i])
	}
}

func (x *lexer) lineEnded(f *frame) (done bool) {
	switch f.kind {
	case inShell:
		return x.shellLineEnded(f)
	case inCode:
		return f.has(codeSingleLine)
	case inDockerfile, inMakefile:
		isComment := strings.HasPrefix(strings.TrimLeft(x.line, " \t"), "#")
		if !isComment || !f.has(argumentsContinue) {
			f.set(argumentsContinue, endsWithBackslash(x.line))
		}
	}
	return false
}

func endsWithBackslash(l string) bool {
	return (len(l)-len(strings.TrimRight(l, `\`)))%2 == 1
}

func (x *lexer) openCode(l lang, closer string) {
	switch {
	case !l.isShell():
		x.push(frame{kind: inCode, lang: l, closer: closer})
	case closer == "}":
		x.push(frame{kind: inShellParameter, lang: l})
	default:
		x.push(frame{kind: inShell, lang: l, closer: closer, flags: expectsCommand})
	}
}

func (x *lexer) enterEmbedded(f frame, closer string) {
	x.embedDepth, x.embedCloser = x.size, closer
	x.push(f)
	x.stopAtEmbedCloser()
}

func (x *lexer) leaveEmbedded() {
	x.dropTo(x.embedDepth)
	x.src, x.embedCloser, x.embedDepth = x.line, "", 0
}

func (x *lexer) stopAtEmbedCloser() {
	if x.embedCloser == "" {
		return
	}
	if j := indexEndTag(x.line[x.i:], x.embedCloser); j >= 0 {
		x.src = x.line[:x.i+j]
	}
}

func indexEndTag(s, tag string) int {
	for at := 0; ; {
		j := strings.Index(s[at:], "</")
		if j < 0 || len(s)-at-j < len(tag) {
			return -1
		}
		at += j
		if strings.EqualFold(s[at:at+len(tag)], tag) {
			return at
		}
		at += 2
	}
}

func (x *lexer) appendSpans(out []span, styles *[inkCount]style) []span {
	l := x.line
	if l == "" {
		return out
	}
	inks := x.inks[:len(l)]
	from, current := 0, inks[0]
	for i, k := range inks {
		if k == current || l[i] == ' ' || styles[k] == styles[current] || !utf8.RuneStart(l[i]) || startsCombining(l[i:]) {
			continue
		}
		out = append(out, span{l[from:i], styles[current]})
		from, current = i, k
	}
	return append(out, span{l[from:], styles[current]})
}

func startsCombining(s string) bool {
	if s[0] < utf8.RuneSelf {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s)
	return r == '\u200d' || r >= 0xfe00 && r <= 0xfe0f || unicode.Is(unicode.M, r)
}

func (x *lexer) has(prefix string) bool { return strings.HasPrefix(x.src[x.i:], prefix) }

func (x *lexer) at(offset int) byte {
	if i := x.i + offset; i >= 0 && i < len(x.src) {
		return x.src[i]
	}
	return 0
}

func (x *lexer) paintTo(end int, k ink) {
	end = min(end, len(x.src))
	for ; x.i < end; x.i++ {
		x.inks[x.i] = k
	}
}

func (x *lexer) paint(n int, k ink) { x.paintTo(x.i+n, k) }

func (x *lexer) paintRest(k ink) { x.paintTo(len(x.src), k) }

func (x *lexer) paintUpTo(k ink, stops string) {
	end := x.i + 1
	for end < len(x.src) && strings.IndexByte(stops, x.src[end]) < 0 {
		end++
	}
	x.paintTo(end, k)
}

func (x *lexer) onlySpaceBefore() bool {
	i := x.i
	for i > 0 && (x.src[i-1] == ' ' || x.src[i-1] == '\t') {
		i--
	}
	return i == 0
}

func (x *lexer) afterSpace() bool { return x.i == 0 || x.at(-1) == ' ' || x.at(-1) == '\t' }

func (x *lexer) afterDot() bool {
	return x.at(-1) == '.' && x.at(-2) != '.' || x.at(-1) == '>' && x.at(-2) == '-'
}

func (x *lexer) atName(name string) bool {
	end := x.i + len(name)
	return x.has(name) && (end >= len(x.src) || !isNameByte(x.src[end]))
}

func isDigit(c byte) bool     { return c >= '0' && c <= '9' }
func isHex(c byte) bool       { return isDigit(c) || c|0x20 >= 'a' && c|0x20 <= 'f' }
func isNameStart(c byte) bool { return letter(c) || c == '_' || c >= 0x80 }
func isNameByte(c byte) bool  { return isNameStart(c) || isDigit(c) }

func nameEnd(s string, j int, extra string) int {
	for j < len(s) && (isNameByte(s[j]) || extra != "" && strings.IndexByte(extra, s[j]) >= 0) {
		j++
	}
	return j
}

func (x *lexer) paintName(k ink, extra string) string {
	name := x.src[x.i:nameEnd(x.src, x.i, extra)]
	x.paint(len(name), k)
	return name
}

func (x *lexer) skipSpaces() {
	for x.at(0) == ' ' || x.at(0) == '\t' {
		x.i++
	}
}

func nextNonSpace(s string, j int) (byte, int) {
	for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
		j++
	}
	if j < len(s) {
		return s[j], j
	}
	return 0, j
}

func (x *lexer) number() {
	s, j := x.src, x.i
	at := func(j int) byte {
		if j < len(s) {
			return s[j]
		}
		return 0
	}
	if s[j] == '0' && strings.IndexByte("xXbBoO", at(j+1)) >= 0 && isHex(at(j+2)) {
		j += 2
		for j < len(s) && (isNameByte(s[j]) || (s[j] == '.' || s[j] == '\'') && isHex(at(j+1))) {
			j++
		}
		x.paintTo(j, inkConstant)
		return
	}
	digits := func() {
		for j < len(s) && (isDigit(s[j]) || (s[j] == '_' || s[j] == '\'') && isDigit(at(j+1))) {
			j++
		}
	}
	digits()
	if at(j) == '.' && isDigit(at(j+1)) {
		j++
		digits()
	}
	if at(j)|0x20 == 'e' && (isDigit(at(j+1)) || (at(j+1) == '+' || at(j+1) == '-') && isDigit(at(j+2))) {
		j += 2
		digits()
	}
	x.paintTo(nameEnd(s, j, ""), inkConstant)
}

func (x *lexer) hexDigits(offset, most int) int {
	n := 0
	for n < most && isHex(x.at(offset+n)) {
		n++
	}
	return n
}

func (x *lexer) escape() {
	n := 2
	switch c := x.at(1); {
	case c == 0:
		n = 1
	case c == 'x':
		n += x.hexDigits(2, 2)
	case c == 'u' && x.at(2) == '{':
		if digits := x.hexDigits(3, 8); x.at(3+digits) == '}' {
			n = 4 + digits
		}
	case c == 'u':
		n += x.hexDigits(2, 4)
	case c == 'U':
		n += x.hexDigits(2, 8)
	case c >= '0' && c <= '7':
		for n < 4 && x.at(n) >= '0' && x.at(n) <= '7' {
			n++
		}
	case c >= utf8.RuneSelf:
		_, size := utf8.DecodeRuneInString(x.src[x.i+1:])
		n = 1 + size
	}
	x.paint(n, inkEscape)
}

func (x *lexer) charLiteralLength() int {
	if x.at(1) == '\\' {
		for end := 3; end < 13; end++ {
			if x.at(end) == '\'' {
				return end + 1
			}
		}
		return 0
	}
	if x.i+1 >= len(x.src) || x.at(1) == '\'' {
		return 0
	}
	if _, size := utf8.DecodeRuneInString(x.src[x.i+1:]); x.at(1+size) == '\'' {
		return size + 2
	}
	return 0
}

func (x *lexer) charLiteral() bool {
	n := x.charLiteralLength()
	if n == 0 {
		return false
	}
	end := x.i + n
	x.paint(1, inkString)
	if x.at(0) == '\\' {
		x.escape()
	}
	x.paintTo(end, inkString)
	return true
}

const longestRegex = 300

func (x *lexer) regexLiteral() bool {
	if c := x.at(1); x.at(0) != '/' || c == '/' || c == '*' || c == 0 {
		return false
	}
	inClass := false
	for j := x.i + 1; j < len(x.src) && j < x.i+longestRegex; j++ {
		switch x.src[j] {
		case '\\':
			j++
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '/':
			if !inClass {
				j++
				for j < len(x.src) && letter(x.src[j]) {
					j++
				}
				x.paintTo(j, inkString)
				return true
			}
		}
	}
	return false
}

const commentNests = 1 << 0

func (x *lexer) openComment(openerLength int, closer string, nests bool) {
	f := frame{kind: inComment, closer: closer, ink: inkComment}
	f.set(commentNests, nests)
	x.push(f)
	x.paint(openerLength, inkComment)
}

func nestedOpener(closer string) string {
	switch closer {
	case "*/":
		return "/*"
	case "-}":
		return "{-"
	case "*)":
		return "(*"
	case "|#":
		return "#|"
	case "=#":
		return "#="
	}
	return ""
}

func (x *lexer) commentBody(f *frame) {
	opener := ""
	if f.has(commentNests) {
		opener = nestedOpener(f.closer)
	}
	for x.i < len(x.src) {
		switch {
		case x.has(f.closer):
			x.paint(len(f.closer), f.ink)
			if f.depth == 0 {
				x.pop()
				return
			}
			f.depth--
		case opener != "" && x.has(opener):
			f.deeper()
			x.paint(len(opener), f.ink)
		default:
			x.paint(1, f.ink)
		}
	}
}

const (
	dollarName = 1 << iota
	dollarBrace
	dollarParen
	hashBrace
	bracePlaceholders
	backslashParen
	shellSubstitutions
	backslashEscapes
	backslashSkips
	backtickEscapes
	multiline
	doubledCloserEscapes

	endMayBeIndented
	endStandsAlone
	bodyIsScript

	interpolations = dollarName | dollarBrace | dollarParen | hashBrace | bracePlaceholders | backslashParen | shellSubstitutions
)

type quote struct {
	open, shut  string
	esc         byte
	multi       bool
	closedOnly  bool
	doubled     bool
	interpolate uint16
}

func (q *quote) flags() uint16 {
	f := q.interpolate
	switch q.esc {
	case '\\':
		f |= backslashEscapes
	case '`':
		f |= backtickEscapes
	}
	if q.multi {
		f |= multiline
	}
	if q.doubled {
		f |= doubledCloserEscapes
	}
	return f
}

func (x *lexer) openString(openerLength int, closer string, flags uint16, l lang) {
	x.push(frame{kind: inString, closer: closer, flags: flags, lang: l, ink: inkString})
	x.paint(openerLength, inkString)
}

func (x *lexer) closesOnThisLine(q *quote) bool {
	bit := uint8(1) << (q.shut[0] % 8)
	if x.unpaired&bit != 0 {
		return false
	}
	for j := x.i + len(q.open); j < len(x.src); j++ {
		if q.esc != 0 && x.src[j] == q.esc {
			j++
		} else if strings.HasPrefix(x.src[j:], q.shut) {
			return true
		}
	}
	x.unpaired |= bit
	return false
}

func (x *lexer) stringBody(f *frame, closer string) {
	for x.i < len(x.src) {
		c := x.src[x.i]
		if f.has(interpolations) && x.interpolate(f) {
			return
		}
		switch {
		case c == '\\' && f.has(backslashEscapes), c == '`' && f.has(backtickEscapes):
			x.escape()
		case c == '\\' && f.has(backslashSkips):
			x.paint(2, f.ink)
		case f.lang == langNix && (x.has("'''") || x.has("''$")):
			x.paint(3, inkEscape)
		case closer != "" && c == closer[0] && x.has(closer):
			n := len(closer)
			if f.has(doubledCloserEscapes) && strings.HasPrefix(x.src[x.i+n:], closer) {
				x.paint(2*n, inkEscape)
				continue
			}
			x.paint(n, f.ink)
			x.pop()
			return
		default:
			x.inks[x.i] = f.ink
			x.i++
		}
	}
}

func (x *lexer) interpolate(f *frame) bool {
	c, next := x.src[x.i], x.at(1)
	enter := func(openerLength int, closer string) {
		x.paint(openerLength, inkPunct)
		x.openCode(f.lang, closer)
	}
	switch {
	case f.has(shellSubstitutions) && (c == '$' || c == '`'):
		x.substitute(f.lang)
	case f.has(dollarBrace) && c == '$' && next == '{', f.has(hashBrace) && c == '#' && next == '{':
		enter(2, "}")
	case f.has(dollarParen) && c == '$' && next == '(', f.has(backslashParen) && c == '\\' && next == '(':
		enter(2, ")")
	case f.has(bracePlaceholders) && (c == '{' || c == '}') && next == c:
		x.paint(2, inkEscape)
	case f.has(bracePlaceholders) && c == '{':
		size := x.size
		enter(1, "}")
		if x.size > size {
			x.top().set(codeInPlaceholder, true)
		}
	case f.has(dollarName) && c == '$' && isNameStart(next):
		x.paintTo(nameEnd(x.src, x.i+1, ""), inkVariable)
	default:
		return false
	}
	return true
}

func (x *lexer) heredocBody(f *frame) {
	if x.i == 0 {
		t := x.src
		if f.has(endMayBeIndented) {
			t = strings.TrimLeft(t, " \t")
		}
		if rest, ok := strings.CutPrefix(t, f.closer); ok && (rest == "" || !f.has(endStandsAlone) && !isNameByte(rest[0])) {
			x.i = len(x.src) - len(t)
			x.paint(len(f.closer), inkKeyword)
			x.pop()
			return
		}
	}
	if f.has(bodyIsScript) {
		x.push(frame{kind: inShell, lang: f.lang, flags: expectsCommand | endsWithItsLine})
		return
	}
	x.stringBody(f, "")
}

func (x *lexer) heredoc(arrowLength int, l lang, flags uint16) bool {
	j := x.i + arrowLength
	for j < len(x.src) && x.src[j] == ' ' && flags&endStandsAlone != 0 {
		j++
	}
	var mark byte
	if j < len(x.src) && strings.IndexByte("'\"`\\", x.src[j]) >= 0 {
		mark, j = x.src[j], j+1
	}
	if j >= len(x.src) || !isNameStart(x.src[j]) {
		return false
	}
	end := nameEnd(x.src, j, "")
	endWord := x.src[j:end]
	flags |= multiline
	if mark == '\'' || mark == '\\' {
		flags &^= interpolations | backslashEscapes
	}
	if mark != 0 && mark != '\\' && end < len(x.src) && x.src[end] == mark {
		end++
	}
	x.paint(arrowLength, inkPunct)
	x.paintTo(end, inkKeyword)
	if len(x.heredocs) < 4 {
		x.heredocs = append(x.heredocs, frame{kind: inHeredoc, closer: endWord, flags: flags, lang: l, ink: inkString})
	}
	return true
}
