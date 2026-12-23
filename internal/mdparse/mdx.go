package mdparse

import (
	"regexp"
	"strings"
	"sync"
)

const mostLinesInATag = 400

func (p *parser) gatherLines(s blockStart, scan func(string) int) (text string, end, extraLines int) {
	text = s.text
	for {
		end = scan(text)
		if end != needMore || extraLines == mostLinesInATag {
			return text, max(end, 0), extraLines
		}
		next, ok := p.sourceInside(p.lineIndex+extraLines+1, s.depth)
		if !ok {
			return text, 0, extraLines
		}
		extraLines++
		text += "\n" + next
	}
}

func (p *parser) addTags(s blockStart) (string, outcome) {
	if !p.mdx {
		return "", notABlock
	}
	text, end, extraLines := p.gatherLines(s, scanLineOfTags)
	if end == 0 {
		return "", notABlock
	}
	p.closeTo(s.depth)
	start := p.lineNumber()
	p.lineIndex += extraLines
	p.emit(Block{Kind: KHTML, Start: start, End: p.lineNumber(), Detail: &Detail{Code: strings.Split(text, "\n")}})
	return "", lineConsumed
}

func scanLineOfTags(text string) int {
	for i := 0; i < len(text); {
		end := scanTag(text, i, true)
		if end == 0 && i > 0 && text[i] == '{' {
			end = scanBraces(text, i)
		}
		if end <= 0 {
			return end
		}
		i = end + indentOf(text[end:])
	}
	return len(text)
}

func (p *parser) addExpression(s blockStart) (string, outcome) {
	if !p.mdx {
		return "", notABlock
	}
	text, end, extraLines := p.gatherLines(s, func(text string) int { return scanBraces(text, 0) })
	if end == 0 || !isBlank(text[end:]) {
		return "", notABlock
	}
	p.closeTo(s.depth)
	b := Block{Kind: KExpr, Start: p.lineNumber(), Detail: &Detail{Lang: "jsx"}}
	p.lineIndex += extraLines
	b.End = p.lineNumber()
	switch value, known := p.book.Refs.valueOf(text[1 : end-1]); {
	case known && value == "":
		b.Kind = KHidden
	case known:
		b.Kind, b.Text, b.Lang = KParagraph, Escape(value), ""
	default:
		b.Code = strings.Split(text[:end], "\n")
	}
	p.emit(b)
	return "", lineConsumed
}

func (p *parser) addModule(s blockStart) (string, outcome) {
	isModule := strings.HasPrefix(s.text, "import ") || strings.HasPrefix(s.text, "export ")
	if !p.mdx || !isModule || len(p.containers) > 0 || p.leaf == paragraphLeaf {
		return "", notABlock
	}
	start := p.lineNumber()
	code := []string{s.text}
	for p.hasLine(p.lineIndex + 1) {
		next := p.source(p.lineIndex + 1)
		if isBlank(next) && bracesBalance(strings.Join(code, "\n")) {
			break
		}
		code = append(code, next)
		p.lineIndex++
	}
	for isBlank(code[len(code)-1]) {
		code = code[:len(code)-1]
		p.lineIndex--
	}
	p.emit(Block{Kind: KModule, Start: start, End: p.lineNumber(), Detail: &Detail{Code: code, Lang: "jsx"}})
	p.keepExportedValues(strings.Join(code, "\n"))
	return "", lineConsumed
}

func bracesBalance(code string) bool {
	return scanBraces("{"+code+"\n}", 0) == len(code)+3
}

var exportedValue = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile("(?m)^export +const +(\\w+)(?:\\s*:[^=\n]+)? *= *(\"[^\"\n]*\"|'[^'\n]*'|`[^`$]*`|-?[\\d.]+|true|false) *;? *$")
})

func (p *parser) keepExportedValues(code string) {
	if p.refsKnown {
		return
	}
	for _, m := range exportedValue().FindAllStringSubmatch(code, -1) {
		value, _ := unquote(m[2])
		p.book.Refs.Vars[m[1]] = value
	}
}

func (r *Refs) valueOf(expression string) (value string, known bool) {
	s := strings.TrimSpace(expression)
	for strings.HasPrefix(s, "/*") {
		_, afterComment, ok := strings.Cut(s, "*/")
		if !ok {
			return "", false
		}
		s = strings.TrimSpace(afterComment)
	}
	if s == "" {
		return "", true
	}
	if text, quoted := unquote(s); quoted {
		isPlain := strings.IndexByte(text, s[0]) < 0 && strings.IndexByte(text, '\\') < 0 && (s[0] != '`' || !strings.Contains(text, "${"))
		return text, isPlain
	}
	if strings.Trim(s, "0123456789.") == "" {
		return s, true
	}
	value, known = r.Vars[s]
	return value, known
}
