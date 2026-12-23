package mdparse

import (
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type element struct {
	name         string
	openedIn     []int32
	container    *Cont
	centered     bool
	headingLevel int8
	itemCount    int
	tabTitles    []string
	needsTitle   bool
}

type htmlReader struct {
	refs       *Refs
	out        []Block
	open       []element
	nextID     int32
	around     []Cont
	line       int
	text       strings.Builder
	textStart  int
	textEnd    int
	isMarkdown bool
}

const firstHTMLContainerID = 1 << 30

func (r *htmlReader) readAll(blocks []Block, isLastPage bool) []Block {
	needsReading := func(b Block) bool { return b.Kind == KHTML || b.Kind == KHidden || isComponentWithText(&b, r.refs) }
	if len(r.open) == 0 && !slices.ContainsFunc(blocks, needsReading) {
		return blocks
	}
	r.out = takeSpareBlocks()
	for i := 0; i < len(blocks); i++ {
		b := blocks[i]
		r.closeElementsOutside(b.Path)
		switch {
		case b.Kind == KHTML:
			for i+1 < len(blocks) && joinTableParts(&b, &blocks[i+1]) {
				i++
			}
			r.readBlock(b, b.Code, false)
		case isComponentWithText(&b, r.refs):
			r.readBlock(b, strings.Split(b.Text, "\n"), true)
		default:
			r.around = b.Path
			r.place(b)
		}
	}
	if isLastPage {
		r.closeElementsTo(0)
	}
	moveMarkersOffHiddenBlocks(r.out)
	return r.out
}

func isComponentWithText(b *Block, refs *Refs) bool {
	if b.Kind != KParagraph && b.Kind != KListItem || !strings.HasPrefix(b.Text, "<") {
		return false
	}
	end := scanTag(b.Text, 0, true)
	if end <= 0 {
		return false
	}
	t := readTag(b.Text[:end], refs)
	switch {
	case t.closes:
		return false
	case t.isComponent():
		role, _ := t.role()
		wrapsParagraph := !t.alone && strings.HasSuffix(b.Text, "</"+t.name+">")
		return role != unknownRole || refs.MDX && wrapsParagraph
	}
	return refs.MDX && htmlBlockTags[t.lowerName]
}

func joinTableParts(b, next *Block) bool {
	if next.Kind != KHTML || len(next.Path) != len(b.Path) {
		return false
	}
	source := strings.ToLower(strings.Join(b.Code, "\n"))
	if strings.Count(source, "<table") <= strings.Count(source, "</table") {
		return false
	}
	blankLines := make([]string, next.Start-b.End-1)
	b.Code = slices.Concat(b.Code, blankLines, next.Code)
	b.End = next.End
	return true
}

func (r *htmlReader) closeElementsOutside(path []Cont) {
	for n := len(r.open); n > 0; n-- {
		if r.open[n-1].surrounds(path) {
			return
		}
		r.closeElementsTo(n - 1)
	}
}

func (e *element) surrounds(path []Cont) bool {
	if len(e.openedIn) > len(path) {
		return false
	}
	for i, id := range e.openedIn {
		if path[i].ID != id {
			return false
		}
	}
	return true
}

func (r *htmlReader) openElement(e element) {
	e.openedIn = make([]int32, len(r.around))
	for i, c := range r.around {
		e.openedIn[i] = c.ID
	}
	if e.container != nil {
		r.nextID++
		e.container.ID, e.container.Line, e.container.First = r.nextID, int32(r.line), true
	}
	r.open = append(r.open, e)
}

func (r *htmlReader) closeElementsTo(n int) {
	for len(r.open) > n {
		last := len(r.open) - 1
		if r.open[last].needsTitle {
			r.placeTitle(last, 0)
		}
		r.open = r.open[:last]
	}
}

func (r *htmlReader) placeTitle(index, extraLines int) {
	e := &r.open[index]
	e.needsTitle = false
	inner, around := slices.Clone(r.open[index+1:]), r.around
	depth := min(len(e.openedIn), len(around))
	r.open, r.around = r.open[:index+1], around[:depth:depth]
	start := int(e.container.Line)
	if len(r.out) > 0 {
		start = max(start, r.out[len(r.out)-1].Start)
	}
	r.place(Block{Kind: KOpen, Start: start, End: start + extraLines, Text: e.container.Box.Title, Detail: &Detail{URL: e.container.Box.URL}})
	r.open = append(r.open, inner...)
	r.around = slices.Concat(r.around, around[depth:])
}

func (r *htmlReader) place(b Block) {
	for i := range r.open {
		if r.open[i].needsTitle {
			r.placeTitle(i, 0)
		}
	}
	b.Path = r.pathThroughElements()
	b.Center = b.Center || slices.ContainsFunc(r.open, func(e element) bool { return e.centered })
	b.takeMarker()
	if b.Detail == nil {
		b.Detail = &noDetail
	}
	r.forgetFirst()
	r.out = append(r.out, b)
}

func (r *htmlReader) pathThroughElements() []Cont {
	path := make([]Cont, 0, len(r.around)+len(r.open))
	taken := 0
	for _, e := range r.open {
		if depth := min(len(e.openedIn), len(r.around)); depth > taken {
			path = append(path, r.around[taken:depth]...)
			taken = depth
		}
		if e.container != nil {
			path = append(path, *e.container)
		}
	}
	return append(path, r.around[taken:]...)
}

func (r *htmlReader) forgetFirst() {
	for _, e := range r.open {
		if e.container != nil {
			e.container.First = false
		}
	}
	if slices.ContainsFunc(r.around, func(c Cont) bool { return c.First }) {
		r.around = slices.Clone(r.around)
		for i := range r.around {
			r.around[i].First = false
		}
	}
}

func (r *htmlReader) readBlock(b Block, code []string, isMarkdown bool) {
	markerLinesAbove := b.End - b.Start + 1 - len(code)
	r.around, r.isMarkdown, r.line = b.Path, isMarkdown, b.Start+max(markerLinesAbove, 0)
	firstNew := len(r.out)
	for source := strings.Join(code, "\n"); source != ""; {
		used := r.readToken(source)
		r.line += strings.Count(source[:used], "\n")
		source = source[used:]
	}
	r.endText()
	for n := len(r.open); n > 0 && r.open[n-1].headingLevel > 0; n-- {
		r.closeElementsTo(n - 1)
	}
	r.hideUnusedLines(b, firstNew)
}

func (r *htmlReader) hideUnusedLines(b Block, firstNew int) {
	used := make([]bool, b.End-b.Start+1)
	for _, placed := range r.out[firstNew:] {
		for line := max(placed.Start, b.Start); line <= min(placed.End, b.End); line++ {
			used[line-b.Start] = true
		}
	}
	for from := 0; from < len(used); from++ {
		if used[from] {
			continue
		}
		to := from
		for to+1 < len(used) && !used[to+1] {
			to++
		}
		hidden := Block{Kind: KHidden, Start: b.Start + from, End: b.Start + to, Path: slices.Clone(r.around), Detail: &noDetail}
		at := firstNew
		for at < len(r.out) && r.out[at].Start < hidden.Start {
			at++
		}
		r.out = slices.Insert(r.out, at, hidden)
		r.forgetFirst()
		from = to
	}
}

func (r *htmlReader) addText(s string, lastLine int) {
	if s == "" {
		return
	}
	if r.text.Len() == 0 {
		r.textStart = r.line
	}
	r.text.WriteString(s)
	r.textEnd = lastLine
}

func trimBreaks(s string) string {
	for {
		trimmed := strings.TrimSpace(s)
		if end := breakAt(trimmed); end > 0 {
			trimmed = trimmed[end:]
		}
		if start := strings.LastIndexByte(trimmed, '<'); start >= 0 && start+breakAt(trimmed[start:]) == len(trimmed) {
			trimmed = trimmed[:start]
		}
		if trimmed == s {
			return s
		}
		s = trimmed
	}
}

func breakAt(s string) (end int) {
	if len(s) < 4 || !strings.EqualFold(s[:3], "<br") {
		return 0
	}
	i := skipSpace(s, 3)
	if i < len(s) && s[i] == '/' {
		i++
	}
	if i < len(s) && s[i] == '>' {
		return i + 1
	}
	return 0
}

func (r *htmlReader) endText() {
	if r.text.Len() == 0 {
		return
	}
	text := trimBreaks(r.text.String())
	r.text.Reset()
	if !hasVisibleText(text, r.refs) {
		return
	}
	b := Block{Kind: KParagraph, Start: r.textStart, End: max(r.textStart, r.textEnd), Text: text}
	for i := len(r.open) - 1; i >= 0; i-- {
		switch e := &r.open[i]; {
		case e.headingLevel > 0:
			b.Kind, b.Level, b.Text = KHeading, e.headingLevel, strings.ReplaceAll(text, "\n", " ")
		case e.name == "dt":
			b.Kind = KTerm
		case e.name == "figcaption" || e.name == "caption":
			b.Text = "<em>" + text + "</em>"
		case e.name == "summary" && r.titleDetails(i, text):
			return
		default:
			continue
		}
		break
	}
	r.place(b)
}

func (r *htmlReader) titleDetails(summaryIndex int, title string) bool {
	for i := summaryIndex - 1; i >= 0; i-- {
		if r.open[i].needsTitle {
			r.open[i].container.Box.Title = title
			r.open[i].container.Line = int32(r.textStart)
			r.placeTitle(i, 0)
			return true
		}
	}
	return false
}

func hasVisibleText(s string, refs *Refs) bool {
	return slices.ContainsFunc(ParseInline(s, refs), func(sp Span) bool {
		return sp.Style&SImage != 0 || strings.TrimSpace(sp.Text) != ""
	})
}

const markdownMarks = "\\`*_[]<~=+^${"

func escapeKeepingEntities(s string) string { return escapeBytes(s, markdownMarks) }

func collapseSpaces(s string) string {
	words := strings.Join(strings.Fields(s), " ")
	if words == "" {
		return " "
	}
	if isSpace(s[0]) {
		words = " " + words
	}
	if isSpace(s[len(s)-1]) {
		words += " "
	}
	return words
}

func (r *htmlReader) readToken(source string) (used int) {
	switch {
	case source[0] == '<':
		if used := scanDeclaration(source); used > 0 {
			return used
		}
		if used := max(scanTag(source, 0, true), scanTag(source, 0, false)); used > 0 {
			return used + r.readTagToken(source[:used], source[used:])
		}
		r.addText(`\<`, r.line)
		return 1
	case source[0] == '{' && r.refs.MDX:
		if used := scanBraces(source, 0); used > 0 {
			if value, known := r.refs.valueOf(source[1 : used-1]); !known || strings.TrimSpace(value) != "" {
				r.addText(source[:used], r.line)
			}
			return used
		}
	}
	used = r.plainTextEnd(source)
	r.readPlainText(source[:used])
	return used
}

func scanDeclaration(s string) int {
	for _, d := range [][2]string{{"<!--", "-->"}, {"<![CDATA[", "]]>"}, {"<!", ">"}, {"<?", "?>"}} {
		if !strings.HasPrefix(s, d[0]) {
			continue
		}
		if end := strings.Index(s, d[1]); end >= 0 {
			return end + len(d[1])
		}
		return len(s)
	}
	return 0
}

func (r *htmlReader) plainTextEnd(source string) int {
	end := 1
	for end < len(source) && source[end] != '<' && (source[end] != '{' || !r.refs.MDX) {
		if source[end] == '`' && r.isMarkdown {
			ticks := countRun(source, end, '`')
			if j := strings.Index(source[end+ticks:], source[end:end+ticks]); j >= 0 {
				end += j + ticks
			}
			end += ticks
			continue
		}
		end++
	}
	return end
}

func (r *htmlReader) readPlainText(text string) {
	if strings.TrimSpace(text) == "" {
		if r.text.Len() > 0 {
			r.text.WriteByte(' ')
		}
		return
	}
	lastLine := r.line + strings.Count(strings.TrimRight(text, " \n"), "\n")
	if r.isMarkdown {
		r.addText(text, lastLine)
		return
	}
	startOfToken := r.line
	if r.text.Len() == 0 {
		leading := text[:len(text)-len(strings.TrimLeft(text, " \n"))]
		r.line += strings.Count(leading, "\n")
	}
	r.addText(escapeKeepingEntities(collapseSpaces(text)), lastLine)
	r.line = startOfToken
}

func (r *htmlReader) readTagToken(source, after string) (extraUsed int) {
	t := readTag(source, r.refs)
	switch {
	case t.closes:
		r.readClosingTag(&t, source)
		return 0
	case t.isComponent():
		r.readComponent(&t, source)
		return 0
	}
	return r.readOpeningTag(&t, source, after)
}

func (r *htmlReader) readClosingTag(t *tag, source string) {
	for i := len(r.open) - 1; i >= 0; i-- {
		if r.open[i].name == t.lowerName {
			r.endText()
			r.closeElementsTo(i)
			return
		}
	}
	isInline := !t.isComponent() && !groupingTags[t.lowerName] && !htmlBlockTags[t.lowerName] && t.name != ""
	if isInline {
		r.addText(source, r.line)
	}
}

var (
	invisibleTags = setOf("script style template head noscript math")
	embeddingTags = setOf("iframe video audio embed object")
	groupingTags  = setOf(`p div center section article header footer main nav aside address form figure figcaption body html hgroup
		dl dir menu menuitem search dialog summary dt caption thead tbody tfoot tr td th colgroup col`)
)

func (t *tag) centers() bool {
	style := strings.ReplaceAll(t.attr("style"), " ", "")
	return t.lowerName == "center" || strings.EqualFold(t.attr("align"), "center") || strings.Contains(style, "text-align:center")
}

func headingLevel(name string) int8 {
	if len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6' {
		return int8(name[1] - '0')
	}
	return 0
}

func untilClosingTag(after, name string) (inside string, used int, closed bool) {
	end := indexFold(after, "</"+name)
	if end < 0 {
		return after, len(after), false
	}
	if width := strings.IndexByte(after[end:], '>'); width >= 0 {
		return after[:end], end + width + 1, true
	}
	return after[:end], len(after), true
}

func (r *htmlReader) readOpeningTag(t *tag, source, after string) (extraUsed int) {
	name := t.lowerName
	switch {
	case invisibleTags[name] && t.alone:
		return 0
	case invisibleTags[name]:
		_, used, _ := untilClosingTag(after, name)
		return used
	case name == "svg":
		_, used, _ := untilClosingTag(after, name)
		r.addText("<em>drawing</em>", r.line)
		return used
	case embeddingTags[name]:
		return r.addEmbeddedLink(t, after)
	}
	level := headingLevel(name)
	if level == 0 && !htmlBlockTags[name] && !groupingTags[name] && name != "pre" {
		r.addText(source, r.line)
		return 0
	}
	r.endText()
	switch name {
	case "pre":
		inside, used, _ := untilClosingTag(after, name)
		r.placeCode(t, inside)
		return used
	case "table":
		if used := tableEnd(after); used > 0 {
			r.placeTable(after[:used], t.centers())
			return used
		}
		r.openElement(element{name: name, centered: t.centers()})
	case "hr":
		r.place(Block{Kind: KRule, Start: r.line, End: r.line})
	case "ul", "ol":
		start, err := strconv.Atoi(t.attr("start"))
		if err != nil {
			start = 1
		}
		r.openElement(element{name: name, itemCount: start - 1})
	case "li":
		r.closeNearest("li", "ul", "ol")
		r.openElement(element{name: name, container: &Cont{Kind: CItem, Marker: r.nextItemMarker()}})
	case "blockquote":
		r.openElement(element{name: name, container: &Cont{Kind: CQuote}})
	case "dt", "dd":
		r.closeNearest("dd", "dl")
		r.closeNearest("dt", "dl")
		e := element{name: name}
		if name == "dd" {
			e.container = &Cont{Kind: CDefinition}
		}
		r.openElement(e)
	case "details":
		box := &Box{Name: name, Title: "Details", CanFold: true, Closed: !t.has("open")}
		r.openElement(element{name: name, needsTitle: true, container: &Cont{Kind: CFold, Box: box}})
	default:
		if name == "p" {
			r.closeNearest("p")
		}
		if !t.alone {
			r.openElement(element{name: name, headingLevel: level, centered: t.centers()})
		}
	}
	return 0
}

func (r *htmlReader) closeNearest(name string, butNotBeyond ...string) {
	for i := len(r.open) - 1; i >= 0 && !slices.Contains(butNotBeyond, r.open[i].name); i-- {
		if r.open[i].name == name {
			r.closeElementsTo(i)
			return
		}
	}
}

func (r *htmlReader) nextItemMarker() string {
	for i := len(r.open) - 1; i >= 0; i-- {
		list := &r.open[i]
		if list.name != "ol" && list.name != "ul" {
			continue
		}
		if list.itemCount++; list.name == "ol" {
			return strconv.Itoa(list.itemCount) + "."
		}
		break
	}
	return "-"
}

func (r *htmlReader) addEmbeddedLink(t *tag, after string) (extraUsed int) {
	inside, used, closed := untilClosingTag(after, t.lowerName)
	if t.alone || !closed {
		inside, used = "", 0
	}
	address := t.attr("src", "data")
	if at := indexFold(inside, "<source"); address == "" && at >= 0 {
		if end := scanTag(inside, at, false); end > 0 {
			source := readTag(inside[at:end], r.refs)
			address = source.attr("src")
		}
	}
	title := t.attr("title")
	if title == "" {
		title = t.lowerName
	}
	r.addText(`<a href="`+html.EscapeString(address)+`">▶ `+escapeKeepingEntities(html.EscapeString(title))+`</a> `, r.line)
	return used
}

var (
	anyTag        = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`<[^>]*>`) })
	languageClass = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`(?:language|lang|highlight-source)-([\w+#-]+)`)
	})
)

func (t *tag) codeLanguage() string {
	if m := languageClass().FindStringSubmatch(t.attr("class", "className")); m != nil {
		return m[1]
	}
	return t.attr("lang", "language")
}

func (r *htmlReader) placeCode(pre *tag, inside string) {
	lang := pre.codeLanguage()
	if trimmed := strings.TrimLeft(inside, " \n"); strings.HasPrefix(trimmed, "<code") {
		if end := scanTag(trimmed, 0, false); end > 0 {
			code := readTag(trimmed[:end], r.refs)
			if codeLang := code.codeLanguage(); codeLang != "" {
				lang = codeLang
			}
		}
	}
	text := html.UnescapeString(anyTag().ReplaceAllString(inside, ""))
	lines := strings.Split(strings.Trim(text, "\n"), "\n")
	r.place(Block{Kind: KCode, Start: r.line, End: r.line + strings.Count(inside, "\n"), Detail: &Detail{Code: lines, Lang: lang}})
}

func moveMarkersOffHiddenBlocks(blocks []Block) {
	for i := range blocks {
		hidden := &blocks[i]
		if hidden.Kind != KHidden {
			continue
		}
		for depth := range hidden.Path {
			container := &hidden.Path[depth]
			if !container.First || container.Kind == CQuote {
				continue
			}
			if i+1 < len(blocks) {
				if next := &blocks[i+1]; len(next.Path) > depth && next.Path[depth].ID == container.ID {
					container.First, next.Path[depth].First = false, true
					next.takeMarker()
					continue
				}
			}
			if container.Kind == CItem && depth == len(hidden.Path)-1 {
				hidden.Kind = KParagraph
				hidden.takeMarker()
			}
		}
	}
}
