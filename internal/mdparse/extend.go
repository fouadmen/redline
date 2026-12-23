package mdparse

import (
	"regexp"
	"strings"
	"sync"
)

const longestFormula = 400

func (p *parser) emitTitle() (string, outcome) {
	title := p.innermost().Box.Title
	p.emit(Block{Kind: KOpen, Start: p.lineNumber(), End: p.lineNumber(), Text: title})
	return "", lineConsumed
}

func (p *parser) openFootnote(s blockStart) (string, outcome) {
	label, rest, ok := footnoteLabel(s.text)
	if !ok {
		return "", notABlock
	}
	p.closeTo(s.depth)
	p.push(openContainer{Cont: Cont{Kind: CFootnote, Box: &Box{Name: label}}, continuation: whileIndentedByFour, indent: 4})
	if _, defined := p.doc.Refs.Notes[label]; !defined {
		p.doc.Refs.Notes[label] = Note{Line: p.lineNumber()}
	}
	return strings.TrimLeft(rest, " "), containerOpened
}

func footnoteLabel(s string) (label, rest string, ok bool) {
	if !strings.HasPrefix(s, "[^") {
		return "", "", false
	}
	end := strings.Index(s, "]:")
	if end < 3 || strings.ContainsAny(s[2:end], " []") {
		return "", "", false
	}
	return foldLabel(s[2:end]), s[end+2:], true
}

func (p *parser) addContents(s blockStart) (string, outcome) {
	if p.leaf == paragraphLeaf {
		return "", notABlock
	}
	switch strings.ToLower(strings.TrimSpace(s.text)) {
	case "[toc]", "[[toc]]", "[[_toc_]]":
		return p.emitLine(s.depth, Block{Kind: KContents})
	}
	return "", notABlock
}

func (p *parser) addAbbreviation(s blockStart) (string, outcome) {
	if p.leaf == paragraphLeaf || !strings.HasPrefix(s.text, "*[") {
		return "", notABlock
	}
	short, long, ok := strings.Cut(s.text[2:], "]: ")
	if !ok || short == "" || isBlank(long) || strings.IndexByte(short, ']') >= 0 {
		return "", notABlock
	}
	return p.emitLine(s.depth, Block{Kind: KRefDef, Detail: &Detail{Label: short, URL: strings.TrimSpace(long)}})
}

func (p *parser) addMath(s blockStart) (string, outcome) {
	code, extraLines, ok := p.formula(s)
	if !ok {
		return "", notABlock
	}
	p.closeTo(s.depth)
	start := p.lineNumber()
	p.lineIndex += extraLines
	p.emit(Block{Kind: KMath, Start: start, End: p.lineNumber(), Detail: &Detail{Code: code, Lang: "math"}})
	return "", lineConsumed
}

var mathEnvironment = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^\\begin\{((?:equation|align|gather|alignat|multline|eqnarray|displaymath|math)\*?)\}`)
})

func formulaEnd(firstLine string) (textBefore, end string, ok bool) {
	switch {
	case strings.HasPrefix(firstLine, "$$"):
		return firstLine[2:], "$$", true
	case strings.TrimSpace(firstLine) == `\[`:
		return "", `\]`, true
	case strings.HasPrefix(firstLine, `\begin{`):
		if m := mathEnvironment().FindStringSubmatch(firstLine); m != nil {
			return firstLine, `\end{` + m[1] + "}", true
		}
	}
	return "", "", false
}

func (p *parser) formula(s blockStart) (code []string, extraLines int, ok bool) {
	line, end, ok := formulaEnd(s.text)
	if !ok {
		return nil, 0, false
	}
	endIsPartOfFormula := strings.HasPrefix(end, `\end`)
	for ; extraLines < longestFormula; extraLines++ {
		if extraLines > 0 {
			if line, ok = p.sourceInside(p.lineIndex+extraLines, s.depth); !ok {
				return nil, 0, false
			}
		}
		line = strings.TrimRight(line, " ")
		at := strings.Index(line, end)
		if at < 0 {
			code = append(code, line)
			continue
		}
		if at+len(end) != len(line) {
			return nil, 0, false
		}
		if !endIsPartOfFormula {
			line = line[:at]
		}
		code = withoutBlankEdges(append(code, line))
		return code, extraLines, len(code) > 0
	}
	return nil, 0, false
}

func withoutBlankEdges(lines []string) []string {
	for len(lines) > 0 && isBlank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && isBlank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}

var calloutNames = setOf(`note tip important warning caution info danger error success check done question help faq
	abstract summary tldr todo hint attention bug example quote cite failure fail missing alert callout admonition seealso
	secondary versionadded versionchanged deprecated`)

func (b *Box) kind() ContKind {
	switch {
	case b.Closed || b.CanFold || b.Name == "details":
		return CFold
	case calloutNames[b.Name]:
		return CCallout
	}
	return CBox
}

func calloutMark(s string) (*Box, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "[!") {
		return nil, false
	}
	end := strings.IndexByte(s, ']')
	if end < 3 {
		return nil, false
	}
	name, _, _ := strings.Cut(strings.ToLower(s[2:end]), "|")
	if nameEnd(name, 0, true) != len(name) {
		return nil, false
	}
	title := s[end+1:]
	if startsWithAny(title, "([:") {
		return nil, false
	}
	b := &Box{Name: name}
	if startsWithAny(title, "+-") {
		b.CanFold, b.Closed = true, title[0] == '-'
		title = title[1:]
	}
	b.Title = strings.TrimSpace(title)
	return b, true
}

func startsWithAny(s, bytes string) bool {
	return s != "" && strings.IndexByte(bytes, s[0]) >= 0
}

var indentedBoxLine = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^(!!!|\?\?\?\+?|===[!+]?) +(?:([\w-]+)(?: +[\w-]+)*(?: +"(.*)")?|"(.*)") *$`)
})

func (p *parser) openIndentedBox(s blockStart) (string, outcome) {
	if len(s.text) < 5 || s.text[1] != s.text[0] || s.text[2] != s.text[0] {
		return "", notABlock
	}
	m := indentedBoxLine().FindStringSubmatch(s.text)
	if m == nil || !p.indentedTextFollows(s.depth) {
		return "", notABlock
	}
	mark, name, titleAfterName, titleAlone := m[1], strings.ToLower(m[2]), m[3], m[4]
	box := &Box{Name: name, Title: titleAfterName + titleAlone}
	switch {
	case mark[0] == '=' && titleAlone == "":
		return "", notABlock
	case mark[0] == '=':
		box.Name = "tab"
	case mark[0] == '?':
		box.CanFold, box.Closed = true, mark == "???"
	}
	if box.Name == "" {
		box.Name = "note"
	}
	p.closeTo(s.depth)
	p.push(openContainer{Cont: Cont{Kind: box.kind(), Box: box}, continuation: whileIndentedByFour, indent: 4})
	return p.emitTitle()
}

func (p *parser) indentedTextFollows(depth int) bool {
	next := p.lineIndex + 1
	for next < len(p.doc.Lines) && isBlank(p.source(next)) {
		next++
	}
	line, ok := p.sourceInside(next, depth)
	return ok && indentOf(line) >= 4
}

func (p *parser) closeColonBox(s blockStart) (string, outcome) {
	colons := countRun(s.text, 0, ':')
	if colons < 3 || !isBlank(s.text[colons:]) {
		return "", notABlock
	}
	for i := s.depth - 1; i >= 0; i-- {
		if box := p.containers[i]; box.continuation == untilColons && box.colons <= colons {
			p.emitLine(i+1, Block{Kind: KHidden})
			p.containers = p.containers[:i]
			return "", lineConsumed
		}
	}
	return "", notABlock
}

func (p *parser) openColonBox(s blockStart) (string, outcome) {
	colons := countRun(s.text, 0, ':')
	if colons < 3 {
		return "", notABlock
	}
	box, ok := readDirective(strings.Trim(s.text[colons:], ": "))
	if !ok {
		return "", notABlock
	}
	p.closeTo(s.depth)
	p.push(openContainer{Cont: Cont{Kind: box.kind(), Box: box}, continuation: untilColons, colons: colons})
	return p.emitTitle()
}

func readDirective(s string) (*Box, bool) {
	b := &Box{}
	if s != "" && isAlpha(s[0]) {
		end := nameEnd(s, 0, false)
		if end < len(s) && !startsWithAny(s[end:], " [{") {
			return nil, false
		}
		b.Name, s = s[:end], strings.TrimSpace(s[end:])
		if end := strings.LastIndexByte(s, ']'); s != "" && s[0] == '[' && end > 0 {
			b.Title, s = s[1:end], strings.TrimSpace(s[end+1:])
		}
	}
	if end := strings.IndexByte(s, '}'); s != "" && s[0] == '{' && end > 0 {
		b.readBracedAttributes(s[1:end])
		s = strings.TrimSpace(s[end+1:])
	}
	if b.Name == "" {
		return nil, false
	}
	b.Title = strings.TrimSpace(b.Title + " " + s)
	if b.Title == "" {
		b.Title = b.attr("title", "label", "summary")
	}
	b.Name = strings.ToLower(b.Name)
	b.Closed = b.Name == "details" || b.attr("collapse") == "true"
	return b, true
}

func (b *Box) readBracedAttributes(s string) {
	for _, word := range splitOutsideQuotes(s) {
		name, value, hasValue := strings.Cut(word, "=")
		switch {
		case hasValue:
			b.Attrs = append(b.Attrs, Attr{name, strings.Trim(value, `"'`)})
		case b.Name == "" && word[0] != '#':
			b.Name = strings.TrimPrefix(strings.TrimPrefix(word, "."), "callout-")
		}
	}
}

func splitOutsideQuotes(s string) []string {
	quote := rune(0)
	return strings.FieldsFunc(s, func(r rune) bool {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
			return false
		case r == '"' || r == '\'':
			quote = r
			return false
		}
		return r == ' ' || r == ','
	})
}

func (p *parser) openDefinition(s blockStart) (string, outcome) {
	if len(s.text) < 3 || s.text[1] != ' ' || isBlank(s.text[1:]) || !p.markTermsAbove(s) {
		return "", notABlock
	}
	padding := 1 + indentOf(s.text[1:])
	if padding > 4 {
		padding = 2
	}
	p.closeTo(s.depth)
	p.push(openContainer{Cont: Cont{Kind: CDefinition}, continuation: untilOutdented, indent: s.indent + padding})
	return s.text[padding:], containerOpened
}

func (p *parser) markTermsAbove(s blockStart) bool {
	followsDefinition := len(p.containers) > s.depth && p.containers[s.depth].Kind == CDefinition
	if followsDefinition {
		return true
	}
	if p.inParagraph(s) {
		return p.turnParagraphIntoTerms()
	}
	if p.leaf == paragraphLeaf || len(p.doc.Blocks) == 0 {
		return false
	}
	above := &p.doc.Blocks[len(p.doc.Blocks)-1]
	if len(above.Path) > s.depth && above.Path[s.depth].Kind == CDefinition {
		return true
	}
	oneLineParagraph := above.Kind == KParagraph && above.Text != "" && above.Start == above.End
	if !oneLineParagraph || len(above.Path) != s.depth || above.End < p.lineNumber()-2 {
		return false
	}
	above.Kind = KTerm
	return true
}

func (p *parser) turnParagraphIntoTerms() bool {
	p.takeReferences()
	if len(p.lines) == 0 {
		return false
	}
	for i, line := range p.lines {
		p.emit(Block{Kind: KTerm, Start: p.leafStart + i, End: p.leafStart + i, Text: strings.TrimSpace(line)})
	}
	p.leaf, p.lines = noLeaf, p.lines[:0]
	return true
}
