package tui

import "strings"

const (
	hashCloser       = `"################`
	tripleHashCloser = `"""################`
)

func (x *lexer) annotation() bool {
	end := nameEnd(x.src, x.i+1, ".-")
	if end == x.i+1 {
		return false
	}
	x.paintTo(end, inkCall)
	return true
}

func (x *lexer) dollarVariable() bool {
	if !isNameStart(x.at(1)) {
		return false
	}
	x.paintTo(nameEnd(x.src, x.i+1, ""), inkVariable)
	return true
}

func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }

func matchingCloser(opener byte) string {
	switch opener {
	case '(':
		return ")"
	case '[':
		return "]"
	case '{':
		return "}"
	case '<':
		return ">"
	}
	return ""
}

func annotationHook(x *lexer, _ *frame) bool {
	switch {
	case x.has("@interface "):
		x.paint(1, inkPunct)
		return true
	case x.at(0) == '@':
		return x.annotation()
	}
	return false
}

func isTypeParameter(name string) bool {
	return len(name) == 1 && strings.Contains("TKVUE", name)
}

func goTypePosition(x *lexer, end int) bool {
	s := x.src
	if !looksLikeType(s[x.i:end]) {
		return false
	}
	if isTypeParameter(s[x.i:end]) {
		return true
	}
	if end < len(s) && s[end] == '{' {
		return true
	}
	i := x.i
	if i > 1 && s[i-1] == '.' {
		for i--; i > 0 && isNameByte(s[i-1]); {
			i--
		}
	}
	if i == 0 {
		return false
	}
	switch s[i-1] {
	case '*':
		return i == 1 || strings.IndexByte(" ([]*", s[i-2]) >= 0
	case ']':
		return true
	case ' ':
		return x.followsGoName(i - 1)
	}
	return false
}

func (x *lexer) followsGoName(space int) bool {
	j := space
	for j > 0 && x.src[j-1] == ' ' {
		j--
	}
	if j == 0 {
		return false
	}
	switch c := x.src[j-1]; {
	case c == ')':
		return true
	case isNameByte(c):
		return x.inks[j-1] != inkKeyword || strings.HasSuffix(x.src[:j], "chan")
	}
	return false
}

func cTypeName(x *lexer, end int) bool {
	return end-x.i > 2 && strings.HasSuffix(x.src[x.i:end], "_t")
}

func (x *lexer) bracketedAttribute(f *frame) bool {
	var opener int
	switch {
	case x.has("#!["):
		opener = 3
	case x.has("#["):
		opener = 2
	default:
		return false
	}
	x.paint(opener, inkPunct)
	f.deeper()
	x.paintTo(nameEnd(x.src, x.i, ":"), inkCall)
	return true
}

func rustHook(x *lexer, f *frame) bool {
	switch x.at(0) {
	case '#':
		return x.bracketedAttribute(f)
	case '\'':
		x.rustQuote(f)
		return true
	case 'r', 'b', 'c':
		return x.rustPrefix(f)
	case 'a':
		if x.afterDot() && x.atName("await") {
			x.paintName(inkKeyword, "")
			return true
		}
	}
	return false
}

func (x *lexer) rustQuote(f *frame) {
	f.set(codeAfterValue, true)
	switch {
	case x.charLiteral():
	case isNameStart(x.at(1)):
		x.paintTo(nameEnd(x.src, x.i+1, ""), inkLifetime)
	default:
		x.paint(1, inkPunct)
	}
}

func (x *lexer) rustPrefix(f *frame) bool {
	r := x.i
	if x.at(0) != 'r' {
		r++
	}
	if r < len(x.src) && x.src[r] == 'r' {
		at := r + 1
		for at < len(x.src) && x.src[at] == '#' {
			at++
		}
		if hashes := at - r - 1; at < len(x.src) && x.src[at] == '"' && hashes < len(hashCloser) {
			f.set(codeAfterValue, true)
			x.openString(at+1-x.i, hashCloser[:hashes+1], multiline, f.lang)
			return true
		}
	}
	switch {
	case x.has("r#") && isNameStart(x.at(2)):
		x.paintTo(nameEnd(x.src, x.i+2, ""), inkText)
	case x.has("b'"):
		x.paint(1, inkString)
		x.charLiteral()
	case x.has(`b"`), x.has(`c"`):
		x.openString(2, `"`, multiline|backslashEscapes, f.lang)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func javascriptHook(x *lexer, f *frame) bool {
	afterValue := f.has(codeAfterValue)
	switch c := x.at(0); {
	case c == '@':
		return x.annotation()
	case c == '/' && !afterValue && x.regexLiteral():
	case c == '<' && !afterValue && f.lang.grammar().jsx && x.opensJSXTag():
		f.set(codeAfterValue, true)
		x.openTag(frame{kind: inTag, flags: tagJSX, lang: f.lang})
		return true
	case c == '#' && x.i == 0 && x.at(1) == '!':
		x.paintRest(inkComment)
	case c == '#' && isNameStart(x.at(1)):
		x.paintTo(nameEnd(x.src, x.i+1, ""), inkText)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func (x *lexer) opensJSXTag() bool {
	switch c := x.at(1); {
	case c == '>':
		return true
	case c == '/':
		return isNameStart(x.at(2))
	case !isNameStart(c):
		return false
	}
	next, at := nextNonSpace(x.src, nameEnd(x.src, x.i+1, "-.:"))
	return next != ',' && next != '=' && !strings.HasPrefix(x.src[at:], "extends ")
}

func objcHook(x *lexer, f *frame) bool {
	if x.at(0) == '@' && letter(x.at(1)) {
		x.paint(1, inkKeyword)
		x.paintName(inkKeyword, "")
		return true
	}
	return cHook(x, f)
}

func cHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case c == '#' && x.onlySpaceBefore():
		x.directive()
		return true
	case x.has("[[") && isNameStart(x.at(2)):
		x.paint(2, inkPunct)
		f.deeper()
		f.deeper()
		x.paintTo(nameEnd(x.src, x.i, ":"), inkCall)
		return true
	case c == 'R' || c == 'u' || c == 'U' || c == 'L':
		return x.cppRawString(f)
	}
	return false
}

func (x *lexer) directive() {
	_, start := nextNonSpace(x.src, x.i+1)
	end := nameEnd(x.src, start, "")
	name := x.src[start:end]
	x.paintTo(end, inkKeyword)
	x.skipSpaces()
	switch name {
	case "include", "import":
		if k := strings.IndexByte(x.src[x.i:], '>'); x.at(0) == '<' && k > 0 {
			x.paint(k+1, inkString)
		}
	case "define":
		x.paintName(inkFuncName, "")
	}
}

func (x *lexer) cppRawString(f *frame) bool {
	end := nameEnd(x.src, x.i, "")
	switch x.src[x.i:end] {
	case "R", "u8R", "uR", "UR", "LR":
	default:
		return false
	}
	if end >= len(x.src) || x.src[end] != '"' {
		return false
	}
	paren := strings.IndexByte(x.src[end:min(len(x.src), end+18)], '(')
	if paren < 0 {
		return false
	}
	delimiter := x.src[end+1 : end+paren]
	f.set(codeAfterValue, true)
	x.openString(end+paren+1-x.i, ")"+delimiter+`"`, multiline, f.lang)
	return true
}

func (x *lexer) formatSpecifier(f *frame) bool {
	if !f.has(codeInPlaceholder) || f.depth != 0 || x.at(0) != ':' {
		return false
	}
	nested, end := 0, x.i
scan:
	for ; end < len(x.src); end++ {
		switch x.src[end] {
		case '{':
			nested++
		case '}':
			if nested == 0 {
				break scan
			}
			nested--
		}
	}
	x.paintTo(end, inkString)
	return true
}

func csharpHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case c == '#' && x.onlySpaceBefore():
		x.paint(1, inkKeyword)
		x.paintName(inkKeyword, "")
	case c == '[' && x.onlySpaceBefore() && isAttribute(x.src[x.i+1:]):
		x.paint(1, inkPunct)
		f.deeper()
		x.paintName(inkCall, ".")
	case c == '$' || c == '@':
		return x.csharpString(f)
	default:
		return x.formatSpecifier(f)
	}
	return true
}

func isAttribute(s string) bool {
	end := nameEnd(s, 0, ".")
	return end > 0 && isNameStart(s[0]) && end < len(s) && strings.IndexByte("](,", s[end]) >= 0
}

func (x *lexer) csharpString(f *frame) bool {
	at, flags := x.i, uint16(backslashEscapes)
	for ; at < len(x.src) && at < x.i+2 && (x.src[at] == '$' || x.src[at] == '@'); at++ {
		if x.src[at] == '$' {
			flags |= bracePlaceholders
		} else {
			flags = flags&^backslashEscapes | multiline | doubledCloserEscapes
		}
	}
	switch {
	case strings.HasPrefix(x.src[at:], `"""`):
		x.openString(at+3-x.i, `"""`, multiline|flags&bracePlaceholders, f.lang)
	case strings.HasPrefix(x.src[at:], `"`):
		x.openString(at+1-x.i, `"`, flags, f.lang)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func swiftHook(x *lexer, f *frame) bool {
	switch x.at(0) {
	case '@':
		return x.annotation()
	case '$':
		x.paintTo(nameEnd(x.src, x.i+1, ""), inkVariable)
	case '#':
		return x.swiftHash(f)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func (x *lexer) swiftHash(f *frame) bool {
	if isNameStart(x.at(1)) {
		x.paint(1, inkKeyword)
		x.paintName(inkKeyword, "")
		return true
	}
	at := x.i
	for at < len(x.src) && at < x.i+len(hashCloser) && x.src[at] == '#' {
		at++
	}
	hashes := at - x.i
	switch {
	case hashes > 8 || at >= len(x.src) || x.src[at] != '"':
		return false
	case strings.HasPrefix(x.src[at:], `"""`):
		x.openString(hashes+3, tripleHashCloser[:hashes+3], multiline, f.lang)
	default:
		x.openString(hashes+1, hashCloser[:hashes+1], 0, f.lang)
	}
	f.set(codeAfterValue, true)
	return true
}

func scalaHook(x *lexer, f *frame) bool {
	if x.at(0) == '@' {
		return x.annotation()
	}
	end := nameEnd(x.src, x.i, "")
	switch x.src[x.i:end] {
	case "s", "f", "raw":
	default:
		return false
	}
	switch {
	case strings.HasPrefix(x.src[end:], `"""`):
		x.openString(end+3-x.i, `"""`, multiline|dollarName|dollarBrace, f.lang)
	case strings.HasPrefix(x.src[end:], `"`):
		x.openString(end+1-x.i, `"`, backslashEscapes|dollarName|dollarBrace, f.lang)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func dartHook(x *lexer, f *frame) bool {
	switch {
	case x.at(0) == '@':
		return x.annotation()
	case x.at(0) == 'r' && (x.at(1) == '"' || x.at(1) == '\''):
		closer, flags := x.src[x.i+1:x.i+2], uint16(0)
		if x.at(2) == x.at(1) && x.at(3) == x.at(1) {
			closer, flags = x.src[x.i+1:x.i+4], multiline
		}
		x.openString(1+len(closer), closer, flags, f.lang)
		f.set(codeAfterValue, true)
		return true
	}
	return false
}

func phpHook(x *lexer, f *frame) bool {
	switch {
	case x.at(0) == '$':
		if !x.dollarVariable() {
			return false
		}
	case x.has("<<<"):
		return x.heredoc(3, f.lang, dollarName|dollarBrace|backslashEscapes|endMayBeIndented)
	case x.has("<?"):
		x.paint(2, inkKeyword)
		x.paintName(inkKeyword, "")
	case x.has("?>"):
		x.paint(2, inkKeyword)
		if f.closer == "?>" {
			x.pop()
		} else {
			x.push(frame{kind: inMarkup})
		}
		return true
	case x.has("#["):
		return x.bracketedAttribute(f)
	case x.has("//"), x.at(0) == '#':
		end := len(x.src)
		if k := strings.Index(x.src[x.i:], "?>"); k >= 0 {
			end = x.i + k
		}
		x.paintTo(end, inkComment)
		return true
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func isSizedInteger(name string) bool {
	for i := 1; i < len(name); i++ {
		if !isDigit(name[i]) {
			return false
		}
	}
	return len(name) > 1
}

func zigHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case c == '@' && isNameStart(x.at(1)):
		x.paintTo(nameEnd(x.src, x.i+1, ""), inkCall)
	case x.has(`\\`):
		x.paintRest(inkString)
	case (c == 'i' || c == 'u') && isSizedInteger(x.src[x.i:nameEnd(x.src, x.i, "")]):
		x.paintName(inkType, "")
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func graphqlHook(x *lexer, _ *frame) bool {
	switch x.at(0) {
	case '$':
		return x.dollarVariable()
	case '@':
		return x.annotation()
	}
	return false
}

func hclHook(x *lexer, f *frame) bool {
	if x.has("<<") {
		arrow := 2
		if x.at(2) == '-' {
			arrow = 3
		}
		return x.heredoc(arrow, f.lang, dollarBrace|endMayBeIndented)
	}
	if !isNameStart(x.at(0)) || !x.onlySpaceBefore() {
		return false
	}
	end := nameEnd(x.src, x.i, "-")
	next, at := nextNonSpace(x.src, end)
	switch {
	case next == '=' && !strings.HasPrefix(x.src[at:], "=="):
		x.paintTo(end, inkProperty)
	case next == '{' || next == '"' || isNameStart(next) && strings.HasSuffix(strings.TrimSpace(x.src), "{"):
		x.paintTo(end, inkKeyword)
	default:
		return false
	}
	return true
}

func isPrismaBlock(name string) bool {
	switch name {
	case "model", "enum", "datasource", "generator", "type", "view":
		return true
	}
	return false
}

func prismaHook(x *lexer, f *frame) bool {
	if x.at(0) == '@' {
		from := x.i + 1
		if x.at(1) == '@' {
			from++
		}
		x.paintTo(nameEnd(x.src, from, "."), inkCall)
		return true
	}
	if !isNameStart(x.at(0)) || !x.onlySpaceBefore() {
		return false
	}
	end := nameEnd(x.src, x.i, "")
	next, _ := nextNonSpace(x.src, end)
	switch {
	case isPrismaBlock(x.src[x.i:end]) && isNameStart(next):
		x.paintTo(end, inkKeyword)
		f.ink, f.subDepth = inkTypeName, 0
	case next == '=':
		x.paintTo(end, inkProperty)
	default:
		x.paintTo(end, inkText)
	}
	return true
}

func pythonHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case c == '@' && x.onlySpaceBefore():
		return x.annotation()
	case c == '!' && f.has(codeInPlaceholder) && strings.IndexByte("rsa", x.at(1)) >= 0 && (x.at(2) == '}' || x.at(2) == ':'):
		x.paint(2, inkPunct)
		return true
	case isNameStart(c):
		return x.pythonName(f)
	}
	return x.formatSpecifier(f)
}

func isStringPrefix(s string) bool {
	if len(s) == 0 || len(s) > 2 {
		return false
	}
	for i := range len(s) {
		if strings.IndexByte("rRbBuUfFtT", s[i]) < 0 {
			return false
		}
	}
	return true
}

func (x *lexer) pythonName(f *frame) bool {
	end := nameEnd(x.src, x.i, "")
	name := x.src[x.i:end]
	if end < len(x.src) && (x.src[end] == '"' || x.src[end] == '\'') && isStringPrefix(name) {
		x.pythonString(f, name)
		return true
	}
	if name != "match" && name != "case" && name != "type" || x.onlySpaceBefore() {
		return false
	}
	k := inkText
	if next, _ := nextNonSpace(x.src, end); next == '(' {
		k = inkCall
	}
	x.paintTo(end, k)
	f.set(codeAfterValue, true)
	return true
}

func (x *lexer) pythonString(f *frame, prefix string) {
	at := x.i + len(prefix)
	closer, flags := x.src[at:at+1], uint16(backslashEscapes)
	if strings.HasPrefix(x.src[at:], `"""`) || strings.HasPrefix(x.src[at:], "'''") {
		closer, flags = x.src[at:at+3], flags|multiline
	}
	if strings.ContainsAny(prefix, "rR") {
		flags = flags&^backslashEscapes | backslashSkips
	}
	if strings.ContainsAny(prefix, "fFtT") {
		flags |= bracePlaceholders
	}
	f.set(codeAfterValue, true)
	x.openString(len(prefix)+len(closer), closer, flags, f.lang)
}

func rubyHook(x *lexer, f *frame) bool {
	afterValue := f.has(codeAfterValue)
	c := x.at(0)
	switch {
	case x.i == 0 && x.has("=begin"):
		x.push(frame{kind: inCommentUntilLine, closer: "=end"})
		x.paintRest(inkComment)
		return true
	case x.i == 0 && x.src == "__END__":
		x.push(frame{kind: inCommentUntilLine})
		x.paintRest(inkComment)
		return true
	case c == '@' || c == '$':
		x.rubyVariable()
	case x.has("::"):
		x.paint(2, inkPunct)
		return true
	case c == ':' && isNameStart(x.at(1)) && x.at(-1) != ':':
		end := nameEnd(x.src, x.i+1, "")
		if end < len(x.src) && (x.src[end] == '?' || x.src[end] == '!') {
			end++
		}
		x.paintTo(end, inkConstant)
	case c == '%' && !afterValue:
		return x.percentLiteral(f)
	case x.has("<<"):
		return x.rubyHeredoc(f)
	case c == '/' && !afterValue && x.regexLiteral():
	case c == '?' && !afterValue && isNameByte(x.at(1)) && !isNameByte(x.at(2)):
		x.paint(2, inkConstant)
	case isNameStart(c):
		return x.symbolKey(f)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func (x *lexer) rubyVariable() {
	from := x.i + 1
	if from < len(x.src) && x.src[from] == '@' {
		from++
	}
	end := nameEnd(x.src, from, "")
	if end == from && x.at(0) == '$' {
		end++
	}
	x.paintTo(end, inkVariable)
}

func (x *lexer) symbolKey(f *frame) bool {
	end := nameEnd(x.src, x.i, "")
	if end < len(x.src) && (x.src[end] == '?' || x.src[end] == '!') {
		end++
	}
	if end >= len(x.src) || x.src[end] != ':' || end+1 < len(x.src) && strings.IndexByte(" ,)", x.src[end+1]) < 0 {
		return false
	}
	x.paintTo(end+1, inkConstant)
	f.set(codeAfterValue, false)
	return true
}

func (x *lexer) percentLiteral(f *frame) bool {
	at := x.i + 1
	if at < len(x.src) && strings.IndexByte("qQwWiIxr", x.src[at]) >= 0 {
		at++
	}
	if at >= len(x.src) {
		return false
	}
	closer := matchingCloser(x.src[at])
	if x.src[at] == '|' {
		closer = "|"
	}
	if closer == "" {
		return false
	}
	x.openString(at+1-x.i, closer, multiline|backslashEscapes, f.lang)
	f.set(codeAfterValue, true)
	return true
}

func (x *lexer) rubyHeredoc(f *frame) bool {
	arrow, flags := 2, uint16(backslashEscapes|hashBrace)
	switch {
	case x.has("<<~"), x.has("<<-"):
		arrow, flags = 3, flags|endMayBeIndented
	case !isUpper(x.at(2)) && x.at(2) != '\'' && x.at(2) != '"':
		return false
	}
	return x.heredoc(arrow, f.lang, flags)
}

func elixirHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case c == '@':
		return x.annotation()
	case c == '~' && letter(x.at(1)):
		return x.sigil(f)
	case x.has("::"):
		x.paint(2, inkPunct)
		return true
	case c == ':' && isNameStart(x.at(1)) && x.at(-1) != ':':
		x.paintTo(nameEnd(x.src, x.i+1, "?!@"), inkConstant)
	case c == '?' && !f.has(codeAfterValue) && x.at(1) != ' ' && x.at(1) != 0:
		n := 2
		if x.at(1) == '\\' {
			n = 3
		}
		x.paint(n, inkConstant)
	case isNameStart(c):
		return x.symbolKey(f)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func (x *lexer) sigil(f *frame) bool {
	at := x.i + 2
	closer := matchingCloser(x.at(2))
	switch {
	case strings.HasPrefix(x.src[at:], `"""`):
		closer, at = `"""`, at+2
	case closer == "" && strings.IndexByte(`/|"'`, x.at(2)) >= 0 && x.at(2) != 0:
		closer = x.src[at : at+1]
	case closer == "":
		return false
	}
	f.set(codeAfterValue, true)
	flags := uint16(multiline | backslashEscapes)
	if x.at(1) == 'r' || x.at(1) == 'R' {
		flags = multiline | backslashSkips
		if end, closed := endOfDelimited(x.src, at+1, closer); closed {
			x.paintTo(nameEnd(x.src, end, ""), inkString)
			return true
		}
	}
	x.openString(at+1-x.i, closer, flags, f.lang)
	return true
}

func haskellHook(x *lexer, _ *frame) bool {
	switch c := x.at(0); {
	case x.has("--"):
		return x.haskellComment()
	case c == '\'':
		if !x.charLiteral() {
			x.paint(1, inkPunct)
		}
		return true
	case x.i == 0 && isNameStart(c):
		return x.typeSignature()
	}
	return false
}

const haskellSymbols = `!#$%&*+./<=>?@\^|~:-`

func (x *lexer) haskellComment() bool {
	end := x.i
	for end < len(x.src) && x.src[end] == '-' {
		end++
	}
	if end == len(x.src) || strings.IndexByte(haskellSymbols, x.src[end]) < 0 {
		x.paintRest(inkComment)
		return true
	}
	for end < len(x.src) && strings.IndexByte(haskellSymbols, x.src[end]) >= 0 {
		end++
	}
	x.paintTo(end, inkPunct)
	return true
}

func (x *lexer) typeSignature() bool {
	end := nameEnd(x.src, x.i, "'")
	_, at := nextNonSpace(x.src, end)
	if !strings.HasPrefix(x.src[at:], "::") {
		return false
	}
	x.paintTo(end, inkFuncName)
	return true
}

func ocamlHook(x *lexer, f *frame) bool {
	switch {
	case x.at(0) == '\'':
		if !x.charLiteral() {
			x.paintTo(nameEnd(x.src, x.i+1, "'"), inkType)
		}
	case x.has("{|"):
		x.openString(2, "|}", multiline, f.lang)
	case x.atName("let"):
		x.letBinding(f)
	default:
		return false
	}
	f.set(codeAfterValue, false)
	return true
}

func (x *lexer) letBinding(f *frame) {
	x.paint(3, inkKeyword)
	x.skipSpaces()
	if x.atName("rec") {
		x.paint(3, inkKeyword)
		x.skipSpaces()
	}
	end := nameEnd(x.src, x.i, "'")
	if _, isKeyword := f.lang.grammar().words[x.src[x.i:end]]; end == x.i || isKeyword {
		return
	}
	k := inkText
	if next, _ := nextNonSpace(x.src, end); next != '=' && next != ':' && next != ',' && next != 0 {
		k = inkFuncName
	}
	x.paintTo(end, k)
}

func luaLongBracket(s string) (int, string) {
	if len(s) < 2 || s[0] != '[' {
		return 0, ""
	}
	closers := [...]string{"]]", "]=]", "]==]", "]===]"}
	level := 0
	for level+1 < len(s) && s[level+1] == '=' {
		level++
	}
	if level >= len(closers) || level+1 >= len(s) || s[level+1] != '[' {
		return 0, ""
	}
	return level + 2, closers[level]
}

func luaHook(x *lexer, f *frame) bool {
	switch {
	case x.has("--["):
		if n, closer := luaLongBracket(x.src[x.i+2:]); n > 0 {
			x.openComment(n+2, closer, false)
			return true
		}
	case x.at(0) == '[':
		if n, closer := luaLongBracket(x.src[x.i:]); n > 0 {
			x.openString(n, closer, multiline, f.lang)
			f.set(codeAfterValue, true)
			return true
		}
	}
	return false
}

func rRawCloser(quoteMark, opener byte) string {
	if quoteMark == '"' {
		switch opener {
		case '(':
			return `)"`
		case '[':
			return `]"`
		case '{':
			return `}"`
		}
	}
	if quoteMark == '\'' && opener == '(' {
		return `)'`
	}
	return ""
}

func rHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case (c == 'r' || c == 'R') && rRawCloser(x.at(1), x.at(2)) != "":
		x.openString(3, rRawCloser(x.at(1), x.at(2)), multiline, f.lang)
	case c == '`':
		k := strings.IndexByte(x.src[x.i+1:], '`')
		if k < 0 {
			return false
		}
		x.paint(k+2, inkText)
	case isNameStart(c):
		return x.assignedFunction()
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func (x *lexer) assignedFunction() bool {
	end := nameEnd(x.src, x.i, ".")
	_, at := nextNonSpace(x.src, end)
	rest, ok := strings.CutPrefix(x.src[at:], "<-")
	if !ok {
		rest, ok = strings.CutPrefix(x.src[at:], "=")
	}
	if !ok {
		return false
	}
	_, at = nextNonSpace(rest, 0)
	if !strings.HasPrefix(rest[at:], "function") {
		return false
	}
	x.paintTo(end, inkFuncName)
	return true
}

func juliaHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case c == '@':
		return x.annotation()
	case c == '\'':
		if f.has(codeAfterValue) || !x.charLiteral() {
			x.paint(1, inkPunct)
		}
	case x.has("::"):
		x.paint(2, inkPunct)
		return true
	case c == ':' && !f.has(codeAfterValue) && isNameStart(x.at(1)):
		x.paintTo(nameEnd(x.src, x.i+1, "!"), inkConstant)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func perlHook(x *lexer, f *frame) bool {
	afterValue := f.has(codeAfterValue)
	c := x.at(0)
	switch {
	case x.i == 0 && c == '=' && isNameStart(x.at(1)):
		x.push(frame{kind: inCommentUntilLine, closer: "=cut"})
		x.paintRest(inkComment)
		return true
	case x.i == 0 && (x.src == "__END__" || x.src == "__DATA__"):
		x.push(frame{kind: inCommentUntilLine})
		x.paintRest(inkComment)
		return true
	case c == '$' || c == '@' || c == '%' && !afterValue:
		if !x.perlVariable() {
			return false
		}
	case x.has("<<") && (x.at(2) == '"' || x.at(2) == '\'' || x.at(2) == '~' || isUpper(x.at(2))):
		arrow, flags := 2, uint16(dollarName|dollarBrace|backslashEscapes)
		if x.at(2) == '~' {
			arrow, flags = 3, flags|endMayBeIndented
		}
		return x.heredoc(arrow, f.lang, flags)
	case c == '/' && !afterValue && x.regexLiteral():
	case isNameStart(c):
		return x.perlQuoteLike(f)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func (x *lexer) perlVariable() bool {
	sigil, from := x.at(0), x.i+1
	if sigil == '$' && x.at(1) == '#' {
		from++
	}
	end := nameEnd(x.src, from, ":")
	if end == from {
		if sigil == '%' || from >= len(x.src) || strings.IndexByte(`_@!&$./,;\0`, x.src[from]) < 0 {
			return false
		}
		end++
	}
	x.paintTo(end, inkVariable)
	return true
}

func endOfDelimited(s string, from int, closer string) (int, bool) {
	for j := from; j < len(s); j++ {
		if s[j] == '\\' {
			j++
		} else if strings.HasPrefix(s[j:], closer) {
			return j + len(closer), true
		}
	}
	return len(s), false
}

func (x *lexer) perlQuoteLike(f *frame) bool {
	end := nameEnd(x.src, x.i, "")
	parts := 1
	switch x.src[x.i:end] {
	case "m", "q", "qq", "qw", "qr", "qx":
	case "s", "y", "tr":
		parts = 2
	default:
		return false
	}
	if x.afterDot() || end >= len(x.src) || isNameByte(x.src[end]) || strings.IndexByte(" =,;)}>", x.src[end]) >= 0 {
		return false
	}
	closer := matchingCloser(x.src[end])
	bracketed := closer != ""
	if !bracketed {
		closer = x.src[end : end+1]
	}
	f.set(codeAfterValue, true)
	at, closed := endOfDelimited(x.src, end+1, closer)
	if !closed {
		x.openString(end+1-x.i, closer, multiline|backslashEscapes, f.lang)
		return true
	}
	if parts == 2 {
		if bracketed {
			_, at = nextNonSpace(x.src, at)
			at++
		}
		at, _ = endOfDelimited(x.src, at, closer)
	}
	for at < len(x.src) && letter(x.src[at]) {
		at++
	}
	x.paintTo(at, inkString)
	return true
}

func sqlHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case c == '$':
		end := nameEnd(x.src, x.i+1, "")
		switch {
		case end < len(x.src) && x.src[end] == '$' && (end == x.i+1 || isNameStart(x.at(1))):
			x.paintTo(end+1, inkPunct)
		case end > x.i+1:
			x.paintTo(end, inkVariable)
		default:
			return false
		}
	case x.has("::"):
		x.paint(2, inkPunct)
		return true
	case (c == ':' || c == '@') && isNameStart(x.at(1)):
		x.paintTo(nameEnd(x.src, x.i+1, ""), inkVariable)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func isLispSymbolByte(c byte) bool { return c != 0 && strings.IndexByte(" \t()[]{}\"';`,~@^", c) < 0 }

func lispSymbolEnd(s string, j int) int {
	for j < len(s) && (isLispSymbolByte(s[j]) || s[j] == '\'') {
		j++
	}
	return j
}

func lispHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case c == ';', x.has("#|"):
		return false
	case c == '(':
		x.paint(1, inkPunct)
		f.deeper()
		x.lispHead(f)
	case x.has(`#"`):
		x.openString(2, `"`, multiline|backslashEscapes, f.lang)
	case x.has(`#\`):
		x.paintTo(nameEnd(x.src, x.i+3, "-"), inkConstant)
	case c == '\\':
		x.paintTo(nameEnd(x.src, x.i+2, ""), inkConstant)
	case c == ':' && isLispSymbolByte(x.at(1)):
		x.paintTo(lispSymbolEnd(x.src, x.i+1), inkConstant)
	case isDigit(c) && looksNumeric(x.src[x.i:lispSymbolEnd(x.src, x.i)]):
		x.number()
	case (c == '-' || c == '+') && isDigit(x.at(1)):
		x.paint(1, inkConstant)
		x.number()
	case isLispSymbolByte(c):
		x.lispSymbol(f)
	default:
		return false
	}
	return true
}

const (
	lispParametersNext = 1 + iota
	lispNameThenParameters
)

func (x *lexer) lispHead(f *frame) {
	if c := x.at(0); !isLispSymbolByte(c) || isDigit(c) || c == ':' || c == '#' || c == '\\' {
		return
	}
	quoted := x.at(-2) == '\'' || x.at(-2) == '`'
	end := lispSymbolEnd(x.src, x.i)
	name := x.src[x.i:end]
	known, ok := f.lang.grammar().words[name]
	if f.subDepth == lispParametersNext {
		x.paintTo(end, inkText)
		f.subDepth = 0
		return
	}
	switch name {
	case "defun", "defmacro", "defmethod", "defgeneric":
		f.subDepth = lispNameThenParameters
	case "lambda":
		f.subDepth = lispParametersNext
	}
	switch {
	case f.ink != inkText:
		x.paintTo(end, f.ink)
		f.ink = inkText
	case quoted:
		x.paintTo(end, inkText)
	case ok:
		x.paintTo(end, known.ink())
		f.ink = known.definition()
	default:
		x.paintTo(end, inkCall)
	}
}

func (x *lexer) lispSymbol(f *frame) {
	end := lispSymbolEnd(x.src, x.i)
	known := f.lang.grammar().words[x.src[x.i:end]]
	k := inkText
	switch {
	case f.ink != inkText:
		k, f.ink = f.ink, inkText
	case known.ink() == inkConstant:
		k = inkConstant
	}
	if f.subDepth == lispNameThenParameters {
		f.subDepth = lispParametersNext
	} else {
		f.subDepth = 0
	}
	x.paintTo(end, k)
}

func isPowershellOperator(name []byte) bool {
	switch string(name) {
	case "eq", "ne", "gt", "ge", "lt", "le", "like", "notlike", "match", "notmatch", "contains", "notcontains",
		"in", "notin", "replace", "and", "or", "not", "xor", "band", "bor", "is", "isnot", "as", "f", "join", "split":
		return true
	}
	return false
}

func powershellHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case c == '$':
		if !x.powershellVariable() {
			return false
		}
	case x.has(`@"`):
		x.openString(2, `"@`, multiline|backtickEscapes|dollarName|dollarBrace|dollarParen, f.lang)
	case x.has("@'"):
		x.openString(2, "'@", multiline, f.lang)
	case c == '-' && isNameStart(x.at(1)) && (x.afterSpace() || x.at(-1) == '('):
		x.powershellDash()
	case c == '[' && x.powershellType():
	case c == '#' && (isNameByte(x.at(-1)) || x.at(-1) == '/'):
		x.paint(1, inkPunct)
	case isNameStart(c):
		return x.cmdlet(f)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func (x *lexer) powershellVariable() bool {
	end := nameEnd(x.src, x.i+1, ":")
	if end == x.i+1 {
		return false
	}
	k := inkVariable
	if name := x.src[x.i+1 : end]; strings.EqualFold(name, "true") || strings.EqualFold(name, "false") || strings.EqualFold(name, "null") {
		k = inkConstant
	}
	x.paintTo(end, k)
	return true
}

func (x *lexer) powershellDash() {
	end := nameEnd(x.src, x.i+1, "")
	k := inkType
	var buf [12]byte
	if end-x.i-1 <= len(buf) && isPowershellOperator(appendLower(buf[:0], x.src[x.i+1:end])) {
		k = inkKeyword
	}
	x.paintTo(end, k)
}

func (x *lexer) powershellType() bool {
	end := nameEnd(x.src, x.i+1, ".")
	if end == x.i+1 || isDigit(x.at(1)) {
		return false
	}
	for strings.HasPrefix(x.src[end:], "[]") {
		end += 2
	}
	if end >= len(x.src) || x.src[end] != ']' {
		return false
	}
	x.paint(1, inkPunct)
	x.paintTo(end, inkType)
	x.paint(1, inkPunct)
	return true
}

func (x *lexer) cmdlet(f *frame) bool {
	end := nameEnd(x.src, x.i, "-")
	if f.ink != inkText || !strings.Contains(x.src[x.i:end], "-") {
		return false
	}
	x.paintTo(end, inkCall)
	return true
}

func nixPathEnd(s string, j int) int {
	for j < len(s) && strings.IndexByte(" \t;(){}[],", s[j]) < 0 {
		j++
	}
	return j
}

func nixHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case x.has("''"):
		x.openString(2, "''", multiline|dollarBrace, f.lang)
	case x.has("./"), x.has("../"), x.has("~/"), c == '/' && isNameStart(x.at(1)) && x.afterSpace():
		x.paintTo(nixPathEnd(x.src, x.i), inkString)
	case c == '<' && isNameStart(x.at(1)):
		end := nameEnd(x.src, x.i+1, "-/.")
		if end >= len(x.src) || x.src[end] != '>' {
			return false
		}
		x.paintTo(end+1, inkString)
	case isNameStart(c) && x.at(-1) != '.':
		return x.nixAttribute(f)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func (x *lexer) nixAttribute(f *frame) bool {
	end := nameEnd(x.src, x.i, "-'.")
	next, at := nextNonSpace(x.src, end)
	if _, isKeyword := f.lang.grammar().words[x.src[x.i:end]]; isKeyword || next != '=' || strings.HasPrefix(x.src[at:], "==") {
		return false
	}
	x.paintTo(end, inkProperty)
	return true
}

func vimHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case c == '"':
		text := quote{open: `"`, shut: `"`, esc: '\\'}
		if x.onlySpaceBefore() || !x.closesOnThisLine(&text) {
			x.paintRest(inkComment)
			return true
		}
		x.openString(1, `"`, backslashEscapes, f.lang)
	case x.has("function!"):
		x.paint(len("function!"), inkKeyword)
		f.ink, f.subDepth = inkFuncName, 0
		return true
	case c == '<' && x.vimKey():
	case c == '&' && isNameStart(x.at(1)):
		x.paintTo(nameEnd(x.src, x.i+1, ""), inkVariable)
	case x.at(1) == ':' && c != 0 && strings.IndexByte("gbwtslav", c) >= 0:
		x.paintTo(nameEnd(x.src, x.i+2, "#"), inkVariable)
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}

func (x *lexer) vimKey() bool {
	end := nameEnd(x.src, x.i+1, "-")
	if end == x.i+1 || end >= len(x.src) || x.src[end] != '>' {
		return false
	}
	x.paintTo(end+1, inkEscape)
	return true
}

func arithmeticHook(x *lexer, f *frame) bool {
	switch c := x.at(0); {
	case c == '$' && x.dollarVariable():
	case isNameStart(c):
		x.paintName(inkVariable, "")
	default:
		return false
	}
	f.set(codeAfterValue, true)
	return true
}
