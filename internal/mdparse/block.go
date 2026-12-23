package mdparse

import (
	"slices"
	"strings"
)

type continuation uint8

const (
	untilOutdented continuation = iota
	whileQuoted
	whileIndentedByFour
	untilColons
)

type openContainer struct {
	Cont
	continuation   continuation
	indent         int
	colons         int
	onlyMarkerSeen bool
}

type leafKind uint8

const (
	noLeaf leafKind = iota
	paragraphLeaf
	indentedLeaf
	fenceLeaf
	htmlLeaf
	tableLeaf
)

type parser struct {
	doc        *Doc
	mdx        bool
	lineIndex  int
	containers []openContainer
	nextID     int32

	leaf         leafKind
	leafStart    int
	lines        []string
	lazyLines    int
	closingFence string
	fenceIndent  int
	fenceInfo    string
	htmlEnds     []string
	table        Block
}

type blockStart struct {
	text   string
	indent int
	depth  int
}

type outcome uint8

const (
	notABlock outcome = iota
	containerOpened
	lineConsumed
)

type opener func(*parser, blockStart) (rest string, _ outcome)

var openersByFirstByte [256][]opener

func init() {
	for firstBytes, openers := range map[string][]opener{
		">":           {(*parser).openQuote},
		"#":           {(*parser).addHeading},
		"`~":          {(*parser).openFence},
		"<":           {(*parser).openHTML, (*parser).addTags},
		"=":           {(*parser).underlineHeading, (*parser).openIndentedBox},
		"-":           {(*parser).underlineHeading, (*parser).addRule, (*parser).openItem},
		"*":           {(*parser).addAbbreviation, (*parser).addRule, (*parser).openItem},
		"_":           {(*parser).addRule},
		"+0123456789": {(*parser).openItem},
		"[":           {(*parser).openFootnote, (*parser).addContents},
		"$\\":         {(*parser).addMath},
		":":           {(*parser).openDefinition, (*parser).closeColonBox, (*parser).openColonBox},
		"!?":          {(*parser).openIndentedBox},
		"{":           {(*parser).addExpression},
		"ie":          {(*parser).addModule},
	} {
		for i := range len(firstBytes) {
			openersByFirstByte[firstBytes[i]] = openers
		}
	}
}

func parseBlocks(src string, mdx bool) *Doc {
	d := &Doc{Lines: Lines(src), Refs: &Refs{Links: map[string]Ref{}, Notes: map[string]Note{}, Vars: map[string]string{}, MDX: mdx}}
	p := &parser{doc: d, mdx: mdx}
	for p.lineIndex = p.readFrontMatter(); p.lineIndex < len(d.Lines); p.lineIndex++ {
		p.readLine(p.source(p.lineIndex))
	}
	p.closeTo(0)
	return d
}

func (p *parser) source(index int) string {
	line := p.doc.Lines[index]
	if index == 0 {
		line = strings.TrimPrefix(line, "\ufeff")
	}
	return expandTabs(line)
}

func (p *parser) sourceInside(index, depth int) (string, bool) {
	if index >= len(p.doc.Lines) {
		return "", false
	}
	line := p.source(index)
	for i := range p.containers[:depth] {
		rest, ok := p.containers[i].continues(line, p.mdx)
		if !ok {
			return "", false
		}
		line = rest
	}
	return line, true
}

func (p *parser) readLine(line string) {
	depth := 0
	for depth < len(p.containers) {
		rest, ok := p.containers[depth].continues(line, p.mdx)
		if !ok {
			break
		}
		line = rest
		depth++
	}
	if depth == len(p.containers) && p.appendToVerbatimLeaf(line) {
		return
	}
	for {
		indent := indentOf(line)
		switch {
		case indent == len(line):
			p.readBlankLine(depth)
			return
		case indent >= 4 && !p.mdx && p.leaf == paragraphLeaf:
			p.readText(line, depth)
			return
		case indent >= 4 && !p.mdx:
			p.closeTo(depth)
			p.startLeaf(indentedLeaf)
			p.lines = append(p.lines, line[4:])
			return
		}
		rest, result := p.openBlock(blockStart{line[indent:], indent, depth})
		switch result {
		case notABlock:
			p.readText(line, depth)
			return
		case lineConsumed:
			return
		}
		line, depth = rest, len(p.containers)
	}
}

func (c *openContainer) continues(line string, mdx bool) (rest string, ok bool) {
	indent := indentOf(line)
	blank := indent == len(line)
	switch c.continuation {
	case whileQuoted:
		if blank || line[indent] != '>' || indent >= 4 && !mdx {
			return line, false
		}
		return strings.TrimPrefix(line[indent+1:], " "), true
	case untilOutdented, whileIndentedByFour:
		if blank {
			return "", !c.onlyMarkerSeen
		}
		if indent < c.indent {
			return line, false
		}
		return line[c.indent:], true
	}
	return line, true
}

func (p *parser) openBlock(s blockStart) (string, outcome) {
	for _, open := range openersByFirstByte[s.text[0]] {
		if rest, result := open(p, s); result != notABlock {
			return rest, result
		}
	}
	return p.openTable(s)
}

func (p *parser) readBlankLine(depth int) {
	p.closeTo(depth)
	if depth == 0 {
		return
	}
	if last := &p.containers[depth-1]; last.First && last.continuation == untilOutdented && last.Line == int32(p.lineNumber()) {
		last.onlyMarkerSeen = true
	}
}

func (p *parser) readText(line string, depth int) {
	inside := depth == len(p.containers)
	switch {
	case p.leaf == tableLeaf && inside:
		p.table.Rows = append(p.table.Rows, splitRow(line))
		return
	case p.leaf != paragraphLeaf:
		p.closeTo(depth)
		p.startLeaf(paragraphLeaf)
	case !inside:
		p.lazyLines++
	}
	p.lines = append(p.lines, strings.TrimLeft(line, " "))
}

func (p *parser) lineNumber() int { return p.lineIndex + 1 }

func (p *parser) inParagraph(s blockStart) bool {
	return p.leaf == paragraphLeaf && s.depth == len(p.containers)
}

func (p *parser) startLeaf(kind leafKind) {
	p.leaf, p.leafStart, p.lines, p.lazyLines = kind, p.lineNumber(), p.lines[:0], 0
}

func (p *parser) appendToVerbatimLeaf(line string) (taken bool) {
	switch p.leaf {
	case fenceLeaf:
		if p.closesFence(line) {
			p.endFence(p.lineNumber(), false)
		} else {
			p.lines = append(p.lines, stripIndent(line, p.fenceIndent))
		}
		return true
	case htmlLeaf:
		if len(p.htmlEnds) == 0 && isBlank(line) {
			p.endLeaf()
			return true
		}
		p.appendHTML(line)
		return true
	case indentedLeaf:
		if isBlank(line) || indentOf(line) >= 4 {
			p.lines = append(p.lines, stripIndent(line, 4))
			return true
		}
		p.endLeaf()
	}
	return false
}

func (p *parser) closesFence(line string) bool {
	fence := strings.TrimSpace(line)
	return len(fence) >= len(p.closingFence) && onlyRun(fence, p.closingFence[0]) && (indentOf(line) < 4 || p.mdx)
}

func (p *parser) appendHTML(line string) {
	p.lines = append(p.lines, line)
	if slices.ContainsFunc(p.htmlEnds, func(end string) bool { return indexFold(line, end) >= 0 }) {
		p.endLeaf()
	}
}

func (p *parser) endFence(end int, unclosed bool) {
	lang, info := splitFenceInfo(unescape(p.fenceInfo))
	b := Block{Kind: KCode, Start: p.leafStart, End: end, Unclosed: unclosed, Detail: &Detail{Code: p.keepLines(p.leafStart), Lang: lang, Info: info}}
	p.leaf = noLeaf
	p.emit(b)
}

func (p *parser) keepLines(firstIndex int) []string {
	if last := firstIndex + len(p.lines); last <= len(p.doc.Lines) && slices.Equal(p.doc.Lines[firstIndex:last], p.lines) {
		return p.doc.Lines[firstIndex:last:last]
	}
	return slices.Clone(p.lines)
}

func (p *parser) dropTrailingBlankLines() {
	for n := len(p.lines); n > 0 && isBlank(p.lines[n-1]); n-- {
		p.lines = p.lines[:n-1]
	}
}

func (p *parser) endLeaf() {
	leaf := p.leaf
	p.leaf = noLeaf
	lastLine := func() int { return p.leafStart + len(p.lines) - 1 }
	switch leaf {
	case fenceLeaf:
		p.dropTrailingBlankLines()
		p.endFence(lastLine()+1, true)
	case indentedLeaf:
		p.dropTrailingBlankLines()
		p.emit(Block{Kind: KCode, Start: p.leafStart, End: lastLine(), Detail: &Detail{Code: slices.Clone(p.lines)}})
	case htmlLeaf:
		p.dropTrailingBlankLines()
		p.emit(Block{Kind: KHTML, Start: p.leafStart, End: lastLine(), Detail: &Detail{Code: p.keepLines(p.leafStart - 1)}})
	case tableLeaf:
		p.table.End = p.table.Start + 1 + len(p.table.Rows)
		p.emit(p.table)
	case paragraphLeaf:
		p.takeReferences()
		if len(p.lines) > 0 {
			p.emit(Block{Kind: KParagraph, Start: p.leafStart, End: lastLine(), Text: joinLines(p.lines)})
		}
	}
	p.lines = p.lines[:0]
}

func joinLines(lines []string) string {
	last := strings.TrimRight(lines[len(lines)-1], " ")
	if len(lines) == 1 {
		return last
	}
	return strings.Join(lines[:len(lines)-1], "\n") + "\n" + last
}

func (p *parser) takeReferences() {
	for len(p.lines) > 0 && strings.HasPrefix(p.lines[0], "[") {
		label, ref, used, ok := parseReference(p.lines)
		if !ok {
			return
		}
		key := foldLabel(label)
		if _, defined := p.doc.Refs.Links[key]; !defined {
			p.doc.Refs.Links[key] = ref
		}
		p.emit(Block{Kind: KRefDef, Start: p.leafStart, End: p.leafStart + used - 1, Detail: &Detail{Label: label, URL: ref.URL}})
		p.lines, p.leafStart = p.lines[used:], p.leafStart+used
	}
}

func (p *parser) push(c openContainer) {
	p.nextID++
	c.ID, c.Line, c.First = p.nextID, int32(p.lineNumber()), true
	p.containers = append(p.containers, c)
}

func (p *parser) innermost() *openContainer { return &p.containers[len(p.containers)-1] }

func (p *parser) closeTo(depth int) {
	p.endLeaf()
	for len(p.containers) > depth {
		if c := p.innermost(); c.First {
			placeholder := Block{Kind: KParagraph, Start: int(c.Line), End: int(c.Line)}
			if c.Kind == CQuote {
				placeholder.Kind = KHidden
			}
			p.emit(placeholder)
		}
		p.containers = p.containers[:len(p.containers)-1]
	}
}

func (p *parser) emit(b Block) {
	if n := len(p.containers); n > 0 {
		if last := p.innermost(); b.Kind == KParagraph && last.First && last.Kind == CItem {
			last.Task, b.Text = splitTaskMark(b.Text)
		}
		b.Path = make([]Cont, n)
		for i := range p.containers {
			c := &p.containers[i]
			b.Path[i] = c.Cont
			if c.First {
				b.Start = min(b.Start, int(c.Line))
				c.First, c.onlyMarkerSeen = false, false
			}
		}
		b.takeMarker()
	}
	p.doc.addBlock(b)
}

func (p *parser) emitLine(depth int, b Block) (string, outcome) {
	p.closeTo(depth)
	b.Start, b.End = p.lineNumber(), p.lineNumber()
	p.emit(b)
	return "", lineConsumed
}

func (b *Block) takeMarker() {
	if len(b.Path) == 0 {
		return
	}
	item := b.Path[len(b.Path)-1]
	if item.Kind != CItem || !item.First {
		return
	}
	if b.Kind == KParagraph {
		b.Kind = KListItem
	}
	b.Marker, b.Task, b.Ordered = item.Marker, item.Task, isDigit(item.Marker[0])
}

func splitTaskMark(s string) (Task, string) {
	if len(s) < 4 || s[0] != '[' || s[2] != ']' || !isSpace(s[3]) || isBlank(s[3:]) {
		return NoTask, s
	}
	rest := strings.TrimLeft(s[3:], " \n")
	switch s[1] {
	case ' ':
		return TaskOpen, rest
	case 'x', 'X':
		return TaskDone, rest
	}
	return NoTask, s
}

func (p *parser) openQuote(s blockStart) (string, outcome) {
	p.closeTo(s.depth)
	p.push(openContainer{Cont: Cont{Kind: CQuote}, continuation: whileQuoted})
	rest := strings.TrimPrefix(s.text[1:], " ")
	box, ok := calloutMark(rest)
	if !ok {
		return rest, containerOpened
	}
	callout := p.innermost()
	callout.Kind, callout.Box = box.kind(), box
	return p.emitTitle()
}

func (p *parser) addHeading(s blockStart) (string, outcome) {
	level, text, ok := numberSignHeading(s.text)
	if !ok {
		return "", notABlock
	}
	return p.emitLine(s.depth, Block{Kind: KHeading, Level: level, Text: text})
}

func (p *parser) openFence(s blockStart) (string, outcome) {
	length, info, ok := fenceAt(s.text)
	if !ok {
		return "", notABlock
	}
	p.closeTo(s.depth)
	p.startLeaf(fenceLeaf)
	p.closingFence, p.fenceInfo, p.fenceIndent = s.text[:length], info, s.indent
	return "", lineConsumed
}

func splitFenceInfo(info string) (lang, rest string) {
	if strings.HasPrefix(info, "{") && strings.HasSuffix(info, "}") {
		braced := strings.TrimLeft(info[1:len(info)-1], ".")
		if i := strings.IndexAny(braced, " ,"); i > 0 {
			return braced[:i], strings.Trim(braced[i:], " ,")
		}
		return braced, ""
	}
	lang, rest, _ = strings.Cut(info, " ")
	if i := strings.IndexByte(lang, '{'); i > 0 {
		return lang[:i], strings.TrimSpace(info[i:])
	}
	return lang, strings.TrimSpace(rest)
}

func (p *parser) openHTML(s blockStart) (string, outcome) {
	if p.mdx {
		return "", notABlock
	}
	ends, ok := htmlBlockStart(s.text, p.leaf == paragraphLeaf)
	if !ok {
		return "", notABlock
	}
	p.closeTo(s.depth)
	p.startLeaf(htmlLeaf)
	p.htmlEnds = ends
	p.appendHTML(strings.Repeat(" ", s.indent) + s.text)
	return "", lineConsumed
}

func (p *parser) underlineHeading(s blockStart) (string, outcome) {
	underline := s.text[0]
	if !p.inParagraph(s) || !onlyRun(s.text, underline) {
		return "", notABlock
	}
	p.takeReferences()
	if len(p.lines) == 0 {
		p.leaf = noLeaf
		return "", notABlock
	}
	heading := Block{Kind: KHeading, Start: p.leafStart, End: p.lineNumber(), Level: 1, Text: joinLines(p.lines)}
	if underline == '-' {
		heading.Level = 2
	}
	p.leaf = noLeaf
	p.emit(heading)
	return "", lineConsumed
}

func (p *parser) addRule(s blockStart) (string, outcome) {
	if !isRule(s.text) {
		return "", notABlock
	}
	return p.emitLine(s.depth, Block{Kind: KRule})
}

func (p *parser) openItem(s blockStart) (string, outcome) {
	marker := listMarker(s.text)
	if marker == "" {
		return "", notABlock
	}
	text := s.text[len(marker):]
	blank, padding := isBlank(text), indentOf(text)
	startsAList := !blank && (len(marker) == 1 || marker == "1." || marker == "1)")
	if p.inParagraph(s) && !startsAList {
		return "", notABlock
	}
	if blank || padding > 4 && !p.mdx {
		padding = 1
	}
	p.closeTo(s.depth)
	p.push(openContainer{Cont: Cont{Kind: CItem, Marker: marker}, continuation: untilOutdented, indent: s.indent + len(marker) + padding})
	return text[min(padding, len(text)):], containerOpened
}

func (p *parser) openTable(s blockStart) (string, outcome) {
	if !p.inParagraph(s) && (p.leaf != paragraphLeaf || p.lazyLines == 0) || len(p.lines) == 0 {
		return "", notABlock
	}
	headerLine := p.lines[len(p.lines)-1]
	if strings.IndexByte(s.text, '|') < 0 && strings.IndexByte(headerLine, '|') < 0 {
		return "", notABlock
	}
	aligns, ok := delimiterRow(s.text)
	if !ok {
		return "", notABlock
	}
	header := splitRow(headerLine)
	if len(header) != len(aligns) {
		return "", notABlock
	}
	if p.lines = p.lines[:len(p.lines)-1]; len(p.lines) == 0 {
		p.leaf = noLeaf
	}
	p.closeTo(s.depth)
	p.startLeaf(tableLeaf)
	p.table = Block{Kind: KTable, Start: p.lineNumber() - 1, Detail: &Detail{Header: header, Align: aligns}}
	return "", lineConsumed
}
