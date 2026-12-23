package tex

import "slices"

type macro struct {
	parameters      int
	firstIsOptional bool
	firstByDefault  []token
	body            []token
}

type replacedMacro struct {
	name    string
	old     macro
	existed bool
}

const (
	maxExpansions     = 1000
	maxExpandedTokens = 50_000
	maxParameters     = 9
)

func (p *parser) peek() token {
	for len(p.unread) > 0 {
		t := p.unread[len(p.unread)-1]
		if t.text == wordSpace && !p.inWords {
			p.takeRaw()
			continue
		}
		m, isMacro := p.macros[t.text]
		if !isMacro || t.keepsItsMeaning {
			return t
		}
		p.takeRaw()
		p.expand(t, m)
	}
	return token{}
}

func (p *parser) next() token {
	p.peek()
	return p.takeRaw()
}

func (p *parser) takeRaw() token {
	if len(p.unread) == 0 {
		return token{}
	}
	t := p.unread[len(p.unread)-1]
	p.unread = p.unread[:len(p.unread)-1]
	return t
}

func (p *parser) rawNextIs(text string) bool {
	return len(p.unread) > 0 && p.unread[len(p.unread)-1].text == text
}

func (p *parser) takeRawIf(text string) bool {
	if !p.rawNextIs(text) {
		return false
	}
	p.takeRaw()
	return true
}

func (p *parser) unreadTokens(tokens []token) {
	for _, t := range slices.Backward(tokens) {
		p.unread = append(p.unread, t)
	}
}

func (p *parser) expand(call token, m macro) {
	p.expansions++
	if p.expansions > maxExpansions {
		p.fail("the macros never end")
		return
	}
	var arguments [maxParameters + 1][]token
	for i := 1; i <= m.parameters; i++ {
		switch {
		case i > 1 || !m.firstIsOptional:
			arguments[i] = p.rawArgument(call.text)
		case p.takeRawIf("["):
			arguments[i] = p.rawUntil("]")
		default:
			arguments[i] = m.firstByDefault
		}
	}
	expanded := p.substitute(call, m, &arguments)
	if len(expanded) > 0 {
		expanded[0].spaceBefore = call.spaceBefore
	}
	p.expandedTokens += len(expanded)
	if p.expandedTokens > maxExpandedTokens {
		p.fail("the macros grow too large")
	}
	if p.err == nil {
		p.unreadTokens(expanded)
	}
}

func (p *parser) substitute(call token, m macro, arguments *[maxParameters + 1][]token) []token {
	var out []token
	for i := 0; i < len(m.body); i++ {
		t := m.body[i]
		if t.text != "#" {
			out = append(out, t)
			continue
		}
		i++
		if i == len(m.body) || !isDigit(m.body[i].text) || int(m.body[i].text[0]-'0') > m.parameters {
			p.fail("%s uses an argument it doesn't take", call.text)
			return nil
		}
		at := len(out)
		out = append(out, arguments[m.body[i].text[0]-'0']...)
		if len(out) > at && t.spaceBefore {
			out[at].spaceBefore = true
		}
		if len(out) > maxExpandedTokens {
			p.fail("the macros grow too large")
			return nil
		}
	}
	return out
}

func (p *parser) rawArgument(of string) []token {
	t := p.takeRaw()
	switch t.text {
	case endOfFormula, "}":
		p.fail("%s needs an argument", of)
		return nil
	case "{":
		return p.rawUntil("}")
	}
	return []token{t}
}

func (p *parser) rawUntil(end string) []token {
	var out []token
	for depth := 0; ; {
		t := p.takeRaw()
		switch t.text {
		case endOfFormula:
			p.fail("a %s is missing", end)
			return nil
		case end:
			if depth > 0 {
				break
			}
			if t.spaceBefore {
				out = append(out, token{text: wordSpace})
			}
			return out
		}
		switch t.text {
		case "{":
			depth++
		case "}":
			depth--
		}
		out = append(out, t)
	}
}

func (p *parser) defineWithLet() {
	name := p.rawMacroName(`\let`)
	p.takeRawIf("=")
	t := p.takeRaw()
	meaning, isMacro := p.macros[t.text]
	if !isMacro {
		meaning = macro{body: []token{{text: t.text, keepsItsMeaning: true}}}
	}
	p.define(name, meaning)
}

func (p *parser) defineWithDef(command string) {
	name := p.rawMacroName(command)
	var m macro
	for !p.rawNextIs("{") {
		if hash, number := p.takeRaw(), p.takeRaw(); hash.text != "#" || number.text != digit(m.parameters+1) {
			p.fail("the arguments of %s are too unusual", name)
			return
		}
		m.parameters++
	}
	m.body = p.rawArgument(command)
	p.define(name, m)
}

func (p *parser) defineWithNewCommand(command string) {
	p.takeRawIf("*")
	name := p.rawMacroName(command)
	var m macro
	if p.takeRawIf("[") {
		count := p.rawUntil("]")
		if len(count) != 1 || !isDigit(count[0].text) {
			p.fail("the arguments of %s are too unusual", name)
			return
		}
		m.parameters = int(count[0].text[0] - '0')
	}
	if p.takeRawIf("[") {
		m.firstIsOptional = true
		m.firstByDefault = p.rawUntil("]")
	}
	m.body = p.rawArgument(command)
	_, exists := p.macros[name]
	if !exists || command != `\providecommand` {
		p.define(name, m)
	}
}

func (p *parser) defineOperator(command string) {
	body := []token{{text: `\operatorname`}}
	if p.takeRawIf("*") {
		body = append(body, token{text: "*"})
	}
	name := p.rawMacroName(command)
	body = append(body, token{text: "{"})
	body = append(body, p.rawArgument(command)...)
	p.define(name, macro{body: append(body, token{text: "}"})})
}

func digit(n int) string {
	if n < 0 || n > 9 {
		return ""
	}
	return "0123456789"[n : n+1]
}

func (p *parser) rawMacroName(of string) string {
	argument := p.rawArgument(of)
	if len(argument) == 0 || !isCommand(argument[0].text) {
		p.fail("%s needs a command to define", of)
		return ""
	}
	return argument[0].text
}

func (p *parser) define(name string, m macro) {
	if p.err != nil {
		return
	}
	if p.macros == nil {
		p.macros = map[string]macro{}
	}
	old, existed := p.macros[name]
	p.replacedMacros = append(p.replacedMacros, replacedMacro{name, old, existed})
	p.macros[name] = m
}

func (p *parser) restoreMacros(count int) {
	for len(p.replacedMacros) > count {
		last := p.replacedMacros[len(p.replacedMacros)-1]
		p.replacedMacros = p.replacedMacros[:len(p.replacedMacros)-1]
		if last.existed {
			p.macros[last.name] = last.old
		} else {
			delete(p.macros, last.name)
		}
	}
}
