package tui

import "strings"

const (
	expectsCommand = 1 << iota
	argumentsContinue
	lineContinues
	endsWithItsLine
	awaitsIn
	declaring
	inTerminal
	namedParameter
	dockerPairs
	makeRecipe
)

const rootPrompts = 1

func (x *lexer) shellLineEnded(f *frame) bool {
	trimmed := strings.TrimRight(x.line, " \t")
	commentInside := f.has(argumentsContinue) && strings.HasPrefix(strings.TrimSpace(x.line), "#")
	if !commentInside {
		f.set(argumentsContinue, endsWithBackslash(x.line))
		f.set(lineContinues, strings.HasSuffix(trimmed, "|") || strings.HasSuffix(trimmed, "&&"))
	}
	return f.has(endsWithItsLine) && !f.has(argumentsContinue|lineContinues)
}

func (x *lexer) startShellLine(f *frame) {
	if f.has(inTerminal) && f.has(argumentsContinue|lineContinues) && x.has("> ") {
		x.paint(2, inkPunct)
	}
	if !f.has(argumentsContinue) {
		f.set(declaring|awaitsIn, false)
		f.set(expectsCommand, true)
	}
}

func (x *lexer) shell(f *frame) {
	if x.i == 0 {
		x.startShellLine(f)
	}
	for size := x.size; x.i < len(x.src) && x.size == size; {
		switch c := x.src[x.i]; {
		case c == ' ' || c == '\t':
			x.i++
		case f.closer != "" && f.depth == 0 && x.has(f.closer):
			x.paint(len(f.closer), inkPunct)
			x.pop()
		case c == '#' && (x.i == 0 || strings.IndexByte(" \t;(&|", x.src[x.i-1]) >= 0):
			x.paintRest(inkComment)
		case c == '\'':
			f.set(expectsCommand, false)
			x.openString(1, "'", multiline, f.lang)
		case x.has("$'"):
			f.set(expectsCommand, false)
			x.openString(2, "'", multiline|backslashEscapes, f.lang)
		case c == '"':
			f.set(expectsCommand, false)
			x.openString(1, `"`, multiline|backslashEscapes|shellSubstitutions, f.lang)
		case c == '$' || c == '`':
			f.set(expectsCommand, false)
			x.substitute(f.lang)
		case x.has("<<<"):
			x.paint(3, inkPunct)
		case x.has("<<"):
			if !x.shellHeredoc(f) {
				x.paint(2, inkPunct)
			}
		case x.has("<("), x.has(">("):
			x.paint(2, inkPunct)
			x.push(frame{kind: inShell, lang: f.lang, closer: ")", flags: expectsCommand})
		case x.has("{{") && f.lang == langJustShell:
			x.paint(2, inkPunct)
			x.push(frame{kind: inCode, lang: langJustExpression, closer: "}}"})
		case strings.IndexByte("|&;()<>", c) >= 0:
			x.shellOperator(f)
		default:
			x.shellWord(f)
		}
	}
}

func (x *lexer) shellOperator(f *frame) {
	switch x.at(0) {
	case '(':
		f.deeper()
		f.set(expectsCommand, true)
	case ')':
		f.shallower()
		f.set(expectsCommand, true)
	case '<', '>':
		f.set(expectsCommand, false)
	case '&':
		if x.at(-1) != '>' && x.at(-1) != '<' && x.at(1) != '>' {
			f.set(declaring, false)
			f.set(expectsCommand, true)
		}
	default:
		f.set(declaring, false)
		f.set(expectsCommand, true)
	}
	x.paint(1, inkPunct)
}

func (x *lexer) shellHeredoc(f *frame) bool {
	arrow, flags := 2, uint16(endStandsAlone|shellSubstitutions|backslashEscapes)
	if x.at(2) == '-' {
		arrow, flags = 3, flags|endMayBeIndented
	}
	if f.has(expectsCommand) && f.has(endsWithItsLine) && !f.has(inTerminal) {
		flags |= bodyIsScript
	}
	return x.heredoc(arrow, f.lang, flags)
}

func (x *lexer) shellWord(f *frame) {
	end := x.i
	for end < len(x.src) && strings.IndexByte(" \t;&|()<>\"'`$", x.src[end]) < 0 {
		if x.src[end] == '\\' {
			end++
		}
		end++
		if f.lang == langJustShell && strings.HasPrefix(x.src[min(end, len(x.src)):], "{{") {
			break
		}
	}
	end = min(max(end, x.i+1), len(x.src))
	name := x.src[x.i:end]
	switch name {
	case "{", "!":
		x.paintTo(end, inkPunct)
		f.set(expectsCommand, true)
		return
	case "}", "[", "[[", "]", "]]":
		x.paintTo(end, inkPunct)
		f.set(expectsCommand, false)
		return
	case `\`:
		x.paintTo(end, inkPunct)
		return
	}
	switch {
	case f.has(expectsCommand|declaring) && x.assignment(end):
	case f.has(expectsCommand):
		x.command(f, name, end)
	default:
		x.argument(f, name, end)
	}
}

func shellValueInk(s string) ink {
	if s == "true" || s == "false" {
		return inkConstant
	}
	if s == "" || !isDigit(s[0]) {
		return inkText
	}
	for i := range len(s) {
		if !isDigit(s[i]) && s[i] != '.' {
			return inkText
		}
	}
	return inkConstant
}

func (x *lexer) assignment(end int) bool {
	name := nameEnd(x.src, x.i, "")
	if name == x.i || name >= end || isDigit(x.at(0)) {
		return false
	}
	equals := strings.IndexByte(x.src[name:end], '=')
	if equals < 0 || equals > 0 && x.src[name] != '+' && x.src[name] != '[' {
		return false
	}
	x.paintTo(name, inkVariable)
	x.paint(equals+1, inkPunct)
	x.paintTo(end, shellValueInk(x.src[x.i:end]))
	return true
}

func (x *lexer) command(f *frame, name string, end int) {
	next, at := nextNonSpace(x.src, end)
	k, commandFollows := inkKeyword, false
	switch name {
	case "if", "then", "else", "elif", "while", "until", "do", "time", "eval", "exec":
		commandFollows = true
	case "case":
		f.subDepth++
		f.set(awaitsIn, true)
	case "for", "select":
		f.set(awaitsIn, true)
	case "esac":
		f.subDepth = max(f.subDepth, 1) - 1
	case "fi", "done", "end", "set", "unset", "source", "alias", "cd", "echo", "printf", "read", "trap", "shift", "return", "exit", "test", ".":
	case "function":
		x.paintTo(end, inkKeyword)
		x.skipSpaces()
		x.paintTo(nameEnd(x.src, x.i, "-:."), inkFuncName)
		f.set(expectsCommand, false)
		return
	case "export", "local", "declare", "readonly", "typeset":
		f.set(declaring, true)
	case "sudo", "env", "xargs", "nohup", "command":
		k, commandFollows = inkCall, next != '-'
	case "true", "false":
		k = inkConstant
	case "begin", "and", "or", "not", "switch":
		commandFollows = f.lang == langFish
		if !commandFollows {
			k = inkCall
		}
	default:
		k = inkCall
		switch {
		case strings.HasPrefix(x.src[at:], "()"):
			k = inkFuncName
		case f.subDepth > 0 && (next == ')' || next == '|'):
			k = inkText
		}
	}
	x.paintTo(end, k)
	f.set(expectsCommand, commandFollows)
}

func (x *lexer) argument(f *frame, name string, end int) {
	switch {
	case len(name) > 1 && name[0] == '-':
		x.flag(end)
	case name == "in" && f.has(awaitsIn):
		x.paintTo(end, inkKeyword)
		f.set(awaitsIn, false)
		f.set(expectsCommand, f.subDepth > 0)
	default:
		x.paintTo(end, shellValueInk(name))
	}
}

func (x *lexer) flag(end int) {
	equals := strings.IndexByte(x.src[x.i:end], '=')
	if equals < 0 {
		x.paintTo(end, inkType)
		return
	}
	x.paint(equals, inkType)
	x.paint(1, inkPunct)
	x.paintTo(end, shellValueInk(x.src[x.i:end]))
}

func (x *lexer) substitute(l lang) {
	switch {
	case x.at(0) == '`':
		x.paint(1, inkPunct)
		x.push(frame{kind: inShell, lang: l, closer: "`", flags: expectsCommand})
	case l == langMakeShell:
		x.makeDollar(l)
	case x.has("$(("):
		x.paint(2, inkPunct)
		x.push(frame{kind: inCode, lang: langArithmetic, closer: ")"})
	case x.has("$("):
		x.paint(2, inkPunct)
		x.push(frame{kind: inShell, lang: l, closer: ")", flags: expectsCommand})
	case x.has("${"):
		x.paint(2, inkPunct)
		x.push(frame{kind: inShellParameter, lang: l})
	case isNameStart(x.at(1)):
		x.paintTo(nameEnd(x.src, x.i+1, ""), inkVariable)
	case isDigit(x.at(1)) || x.at(1) != 0 && strings.IndexByte("@#?$!*-", x.at(1)) >= 0:
		x.paint(2, inkVariable)
	default:
		x.paint(1, x.top().ink)
	}
}

func (x *lexer) shellParameter(f *frame) {
	for size := x.size; x.i < len(x.src) && x.size == size; {
		switch c := x.src[x.i]; {
		case c == '}':
			x.paint(1, inkPunct)
			x.pop()
		case c == '$' || c == '`':
			f.set(namedParameter, true)
			x.substitute(f.lang)
		case c == '\'':
			x.openString(1, "'", multiline, f.lang)
		case c == '"':
			x.openString(1, `"`, multiline|backslashEscapes|shellSubstitutions, f.lang)
		case !f.has(namedParameter) && (isNameByte(c) || strings.IndexByte("@*?", c) >= 0):
			f.set(namedParameter, true)
			x.paintTo(max(nameEnd(x.src, x.i, ""), x.i+1), inkVariable)
		case strings.IndexByte(":-+=?#%/!^,[]@*", c) >= 0:
			x.paint(1, inkPunct)
		default:
			x.paint(1, inkText)
		}
	}
}

func (x *lexer) makeDollar(l lang) {
	switch {
	case x.has("$$("):
		x.paint(3, inkPunct)
		x.push(frame{kind: inShell, lang: l, closer: ")", flags: expectsCommand})
	case x.has("$${"):
		x.paint(3, inkPunct)
		x.push(frame{kind: inShellParameter, lang: l})
	case x.has("$$") && isNameStart(x.at(2)):
		x.paintTo(nameEnd(x.src, x.i+2, ""), inkVariable)
	default:
		x.makeVariable(l)
	}
}

func isMakeFunction(name string) bool {
	switch name {
	case "shell", "wildcard", "patsubst", "subst", "filter", "filter-out", "foreach", "if", "or", "and", "call", "eval", "value",
		"origin", "info", "warning", "error", "dir", "notdir", "basename", "suffix", "addprefix", "addsuffix", "join",
		"word", "words", "wordlist", "firstword", "lastword", "strip", "findstring", "sort", "abspath", "realpath", "file", "flavor":
		return true
	}
	return false
}

func (x *lexer) makeVariable(l lang) {
	opener := x.at(1)
	if opener != '(' && opener != '{' {
		k := inkVariable
		switch opener {
		case '$':
			k = inkEscape
		case 0, ' ', '"', '\'':
			x.paint(1, x.top().ink)
			return
		}
		x.paint(2, k)
		return
	}
	x.paint(2, inkPunct)
	end := nameEnd(x.src, x.i, "-.")
	k := inkVariable
	if end < len(x.src) && x.src[end] == ' ' && isMakeFunction(x.src[x.i:end]) {
		k = inkKeyword
	}
	x.paintTo(end, k)
	x.push(frame{kind: inMakeReference, lang: l, closer: matchingCloser(opener)})
}

func (x *lexer) makeReference(f *frame) {
	for size := x.size; x.i < len(x.src) && x.size == size; {
		switch c := x.src[x.i]; {
		case c == f.closer[0] && f.depth == 0:
			x.paint(1, inkPunct)
			x.pop()
		case c == '(' || c == '{':
			f.deeper()
			x.paint(1, inkPunct)
		case c == ')' || c == '}':
			f.shallower()
			x.paint(1, inkPunct)
		case c == '$':
			x.makeVariable(f.lang)
		case c == ',' || c == ':' || c == '=':
			x.paint(1, inkPunct)
		default:
			x.paint(1, inkText)
		}
	}
}

func (x *lexer) makefile(f *frame) {
	if x.i == 0 && !f.has(argumentsContinue) && x.makeLineStart(f) {
		return
	}
	x.makeValue(f)
}

func isMakeConditional(word string) bool {
	switch word {
	case "ifeq", "ifneq", "ifdef", "ifndef", "else", "endif":
		return true
	}
	return false
}

func isMakeDirective(word string) bool {
	switch word {
	case "include", "-include", "sinclude", "define", "endef", "export", "unexport", "override", "vpath", "undefine":
		return true
	}
	return isMakeConditional(word)
}

func (x *lexer) makeLineStart(f *frame) bool {
	indented := x.at(0) == ' ' || x.at(0) == '\t'
	x.skipSpaces()
	if x.i >= len(x.src) {
		return true
	}
	if x.at(0) == '#' {
		x.paintRest(inkComment)
		return true
	}
	end := x.i
	for end < len(x.src) && (x.src[end] == '-' || letter(x.src[end])) {
		end++
	}
	word := x.src[x.i:end]
	standsAlone := end == len(x.src) || x.src[end] == ' ' || x.src[end] == '('
	switch {
	case standsAlone && isMakeDirective(word) && f.lang == langMakeShell:
		x.paintTo(end, inkKeyword)
		if word == "define" {
			x.skipSpaces()
			x.paintName(inkFuncName, "-.")
		}
		if !isMakeConditional(word) {
			f.set(makeRecipe, false)
		}
		if word == "export" || word == "override" {
			x.skipSpaces()
			x.makeHead(f)
		}
	case indented && f.has(makeRecipe):
		for x.at(0) == '@' || x.at(0) == '-' || x.at(0) == '+' {
			x.paint(1, inkPunct)
		}
		x.push(frame{kind: inShell, lang: f.lang, flags: expectsCommand | endsWithItsLine})
	case f.lang == langJustShell:
		x.justLine(f)
	default:
		x.makeHead(f)
	}
	return true
}

func makeSeparators(s string) (colon, assign int) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '{':
			depth++
		case ')', '}':
			depth--
		case '#':
			return -1, -1
		case '=':
			if depth == 0 {
				for i > 0 && strings.IndexByte("?+!", s[i-1]) >= 0 {
					i--
				}
				return -1, i
			}
		case ':':
			if depth == 0 {
				end := i
				for end < len(s) && s[end] == ':' {
					end++
				}
				if end < len(s) && s[end] == '=' {
					return -1, i
				}
				return i, -1
			}
		}
	}
	return -1, -1
}

func (x *lexer) makeHead(f *frame) {
	colon, assign := makeSeparators(x.src[x.i:])
	switch {
	case assign >= 0:
		x.assignmentName(x.i + assign)
		f.set(makeRecipe, false)
	case colon >= 0:
		x.ruleTargets(x.i + colon)
		f.set(makeRecipe, true)
	default:
		x.makeValue(f)
	}
}

func (x *lexer) assignmentName(operator int) {
	for x.i < operator && x.at(0) != '$' {
		x.paint(1, inkVariable)
	}
	if x.i < operator {
		return
	}
	for x.i < len(x.src) && strings.IndexByte(":?+!=", x.at(0)) >= 0 {
		last := x.at(0) == '='
		x.paint(1, inkPunct)
		if last {
			return
		}
	}
}

func (x *lexer) ruleTargets(colon int) {
	for x.i < colon {
		switch x.at(0) {
		case ' ', '\t':
			x.i++
		case '$':
			return
		default:
			end := x.i + 1
			for end < colon && strings.IndexByte(" \t$", x.src[end]) < 0 {
				end++
			}
			k := inkFuncName
			if x.at(0) == '.' && isUpper(x.at(1)) {
				k = inkKeyword
			}
			x.paintTo(end, k)
		}
	}
	x.paint(1, inkPunct)
}

func justColon(s string) int {
	inQuote := byte(0)
	for i := range len(s) {
		switch c := s[i]; {
		case inQuote != 0:
			if c == inQuote {
				inQuote = 0
			}
		case c == '"' || c == '\'':
			inQuote = c
		case c == ':':
			return i
		}
	}
	return -1
}

func (x *lexer) justLine(f *frame) {
	f.set(makeRecipe, false)
	if x.at(0) == '[' {
		x.paint(1, inkPunct)
		x.paintName(inkCall, "-")
		return
	}
	end := nameEnd(x.src, x.i, "-")
	switch word := x.src[x.i:end]; word {
	case "alias", "set", "export", "import", "mod":
		if end < len(x.src) && x.src[end] == ' ' {
			x.paintTo(end, inkKeyword)
			x.skipSpaces()
			x.paintName(inkVariable, "-")
			return
		}
	}
	colon := justColon(x.src[x.i:])
	switch {
	case colon >= 0 && strings.HasPrefix(x.src[x.i+colon:], ":="):
		x.assignmentName(x.i + colon)
	case colon >= 0:
		if x.at(0) == '@' {
			x.paint(1, inkPunct)
		}
		x.paintName(inkFuncName, "-")
		f.set(makeRecipe, true)
	default:
		x.makeValue(f)
	}
}

func (x *lexer) makeValue(f *frame) {
	switch c := x.at(0); {
	case c == ' ' || c == '\t':
		x.i++
	case c == '#':
		x.paintRest(inkComment)
	case c == '$':
		x.makeVariable(f.lang)
	case c == '"' || c == '\'':
		text := quote{open: x.src[x.i : x.i+1], shut: x.src[x.i : x.i+1]}
		if !x.closesOnThisLine(&text) {
			x.paint(1, inkPunct)
			return
		}
		x.openString(1, text.shut, 0, f.lang)
	case c == ';' && f.has(makeRecipe):
		x.paint(1, inkPunct)
		x.push(frame{kind: inShell, lang: f.lang, flags: expectsCommand | endsWithItsLine})
	case x.has("{{") && f.lang == langJustShell:
		x.paint(2, inkPunct)
		x.push(frame{kind: inCode, lang: langJustExpression, closer: "}}"})
	case strings.IndexByte(":=;|&<>,()\\", c) >= 0:
		x.paint(1, inkPunct)
	default:
		x.paintUpTo(inkText, " \t$\"'#:=;(),{")
	}
}

func isDockerInstruction(word []byte) bool {
	switch string(word) {
	case "from", "run", "cmd", "label", "maintainer", "expose", "env", "add", "copy", "entrypoint",
		"volume", "user", "workdir", "arg", "onbuild", "stopsignal", "healthcheck", "shell":
		return true
	}
	return false
}

func (x *lexer) dockerfile(f *frame) {
	if x.i == 0 {
		if strings.HasPrefix(strings.TrimLeft(x.src, " \t"), "#") {
			x.paintRest(inkComment)
			return
		}
		if !f.has(argumentsContinue) && x.dockerInstruction(f) {
			return
		}
	}
	x.dockerArgument(f)
}

func (x *lexer) dockerInstruction(f *frame) bool {
	x.skipSpaces()
	for {
		var buf [12]byte
		end := nameEnd(x.src, x.i, "")
		if end-x.i > len(buf) {
			return x.i > 0
		}
		word := appendLower(buf[:0], x.src[x.i:end])
		if !isDockerInstruction(word) {
			return x.i > 0
		}
		f.set(dockerPairs, false)
		x.paintTo(end, inkKeyword)
		x.skipSpaces()
		switch string(word) {
		case "onbuild":
			continue
		case "env", "arg", "label":
			f.set(dockerPairs, true)
		case "run", "cmd", "entrypoint":
			x.dockerFlags()
			x.dockerCommand()
		case "healthcheck":
			x.dockerFlags()
			if x.atName("CMD") {
				x.paint(3, inkKeyword)
				x.skipSpaces()
				x.dockerCommand()
			}
		default:
			x.dockerFlags()
		}
		return true
	}
}

func (x *lexer) dockerCommand() {
	if x.at(0) != '[' {
		x.push(frame{kind: inShell, lang: langShell, flags: expectsCommand | endsWithItsLine})
	}
}

func (x *lexer) dockerFlags() {
	for x.has("--") {
		end := len(x.src)
		if space := strings.IndexByte(x.src[x.i:], ' '); space >= 0 {
			end = x.i + space
		}
		x.flag(end)
		x.skipSpaces()
	}
}

func (x *lexer) dockerArgument(f *frame) {
	switch c := x.at(0); {
	case c == ' ' || c == '\t':
		x.i++
	case c == '"':
		x.openString(1, `"`, multiline|backslashEscapes|dollarName|dollarBrace, langShell)
	case c == '\'':
		x.openString(1, "'", 0, langShell)
	case c == '$':
		x.substitute(langShell)
	case strings.IndexByte("[]{},=\\", c) >= 0:
		x.paint(1, inkPunct)
	default:
		end := x.i + 1
		for end < len(x.src) && strings.IndexByte(" \t$\"'[],=", x.src[end]) < 0 {
			end++
		}
		word := x.src[x.i:end]
		k := shellValueInk(word)
		switch {
		case f.has(dockerPairs) && end < len(x.src) && x.src[end] == '=':
			k = inkProperty
		case strings.EqualFold(word, "as"):
			k = inkKeyword
		case strings.HasPrefix(word, "--"):
			k = inkType
		}
		x.paintTo(end, k)
	}
}

func (x *lexer) session(f *frame) {
	n, powershell := promptLength(x.src, f.has(rootPrompts))
	if x.i > 0 || n < 0 {
		x.paintRest(inkText)
		return
	}
	x.paint(n, inkPunct)
	if powershell {
		x.push(frame{kind: inCode, lang: langPowerShell, flags: codeSingleLine})
		return
	}
	x.push(frame{kind: inShell, lang: f.lang, flags: expectsCommand | endsWithItsLine | inTerminal})
}

func promptLength(l string, rootToo bool) (length int, powershell bool) {
	skip := 0
	if strings.HasPrefix(l, "(") {
		if i := strings.Index(l[:min(len(l), 40)], ") "); i > 0 {
			skip = i + 2
		}
	}
	rest := l[skip:]
	if strings.HasPrefix(rest, "PS ") || strings.HasPrefix(rest, "PS>") {
		if i := strings.IndexByte(rest, '>'); i > 0 {
			n := skip + i + 1
			if n < len(l) && l[n] == ' ' {
				n++
			}
			return n, true
		}
	}
	for i := range min(len(rest), 80) {
		c := rest[i]
		isMarker := c == '$' || c == '%' || c == '#' && rootToo
		if isMarker && (i+1 == len(rest) || rest[i+1] == ' ') && looksLikePrompt(rest[:i]) {
			return skip + min(i+2, len(rest)), false
		}
	}
	return -1, false
}

func looksLikePrompt(before string) bool {
	if before == "" {
		return true
	}
	trimmed := strings.TrimRight(before, " ")
	firstWord, _, _ := strings.Cut(before, " ")
	switch {
	case strings.Contains(firstWord, "@"):
		return true
	case before[0] == '[':
		return strings.HasSuffix(trimmed, "]")
	case before[0] == '~', before[0] == '/', strings.HasPrefix(before, "bash-"), strings.HasPrefix(before, "sh-"):
		return !strings.Contains(trimmed, " ")
	}
	return false
}
