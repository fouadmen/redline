// Package mdparse is a small, line-oriented Markdown parser built for
// reviewing. Every block it produces knows exactly which source lines it
// came from, which is what lets comments stay anchored to the document.
package mdparse

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Kind is the type of a block.
type Kind int

const (
	KHeading Kind = iota
	KParagraph
	KListItem
	KCode
	KTable
	KRule
	KHTML
	KFrontMatter
	KRefDef
)

func (k Kind) String() string {
	switch k {
	case KHeading:
		return "heading"
	case KParagraph:
		return "paragraph"
	case KListItem:
		return "list item"
	case KCode:
		return "code"
	case KTable:
		return "table"
	case KRule:
		return "rule"
	case KHTML:
		return "html"
	case KFrontMatter:
		return "front matter"
	case KRefDef:
		return "reference"
	}
	return "block"
}

// Align is a table column alignment.
type Align int

const (
	AlignNone Align = iota
	AlignLeft
	AlignCenter
	AlignRight
)

// Block is one reviewable unit of the document.
type Block struct {
	Kind  Kind
	Start int // first source line, 1-based
	End   int // last source line, inclusive

	Level   int    // heading level 1-6
	Path    []Cont // the quotes and list items this block sits in, outermost first
	Text    string // inline markdown (heading title, paragraph, list item)
	Code    []string
	Lang    string
	Ordered bool
	Marker  string // list marker as written, e.g. "-", "3."
	Task    int    // 0 = not a task, 1 = open, 2 = done
	Header  []string
	Rows    [][]string
	Align   []Align
	Slug    string
	Label   string // reference definition label
	URL     string // reference definition target

	Unclosed bool // a fenced code block that never closed
	Section  int  // index of the heading block this block lives under, -1 if none
}

// Cont is a container around a block: a blockquote or a list item.
type Cont struct {
	Quote  bool
	Marker string // list marker as written, for an item
	Task   int    // same as Block.Task
	First  bool   // the block is the first in this item, so it carries the marker
	line   int    // the marker's source line
}

// Doc is a parsed Markdown document.
type Doc struct {
	Lines  []string // the source, split on newlines (no trailing \n)
	Blocks []Block
	Refs   map[string]string // reference label (lowercase) -> URL
}

type srcLine struct {
	text string
	num  int // 1-based
}

var (
	reATX     = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)
	reFence   = regexp.MustCompile("^( {0,3})(`{3,}|~{3,})[ \t]*([^`]*?)[ \t]*$")
	reHR      = regexp.MustCompile(`^ {0,3}((?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	reList    = regexp.MustCompile(`^( {0,3})([-*+]|\d{1,9}[.)])( +|$)(.*)$`)
	reTask    = regexp.MustCompile(`^\[([ xX])\] +(.*)$`)
	reQuote   = regexp.MustCompile(`^ {0,3}> ?(.*)$`)
	reSetext1 = regexp.MustCompile(`^ {0,3}=+[ \t]*$`)
	reSetext2 = regexp.MustCompile(`^ {0,3}-+[ \t]*$`)
	// HTML blocks, numbered as in the CommonMark spec.
	reHTML1    = regexp.MustCompile(`(?i)^ {0,3}<(script|pre|style|textarea)(?:[\s>]|$)`)
	reHTML6    = regexp.MustCompile(`(?i)^ {0,3}</?(?:address|article|aside|base|basefont|blockquote|body|caption|center|col|colgroup|dd|details|dialog|dir|div|dl|dt|fieldset|figcaption|figure|footer|form|frame|frameset|h[1-6]|head|header|hr|html|iframe|legend|li|link|main|menu|menuitem|nav|noframes|ol|optgroup|option|p|param|search|section|summary|table|tbody|td|tfoot|th|thead|title|tr|track|ul)(?:\s|/?>|$)`)
	reHTML7    = regexp.MustCompile(`^ {0,3}` + htmlTag + `[ \t]*$`)
	reRefDef   = regexp.MustCompile(`^ {0,3}\[([^\]]+)\]:[ \t]*<?([^\s>]+)>?(?:[ \t]+.*)?$`)
	reTableSep = regexp.MustCompile(`^[ \t]*\|?[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)
)

// Lines splits source the way Parse does.
func Lines(src string) []string {
	if strings.Contains(src, "\r") {
		src = strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	}
	lines := strings.Split(src, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// Parse parses Markdown source into blocks.
func Parse(src string) *Doc {
	lines := Lines(src)
	d := &Doc{Lines: lines, Refs: map[string]string{}}

	ls := make([]srcLine, len(lines))
	for i, l := range lines {
		if i == 0 {
			l = strings.TrimPrefix(l, "\ufeff")
		}
		ls[i] = srcLine{text: expandTabs(l), num: i + 1}
	}

	start := 0
	// YAML front matter at the very top. A lone "---" can also be a rule, so
	// the lines between the markers have to look like YAML.
	if len(ls) > 0 && strings.TrimRight(ls[0].text, " ") == "---" {
		yaml := false
		for j := 1; j < len(ls); j++ {
			t := strings.TrimRight(ls[j].text, " ")
			if t == "---" || t == "..." {
				if yaml || j == 1 {
					code := make([]string, 0, j-1)
					for _, l := range ls[1:j] {
						code = append(code, l.text)
					}
					d.Blocks = append(d.Blocks, Block{Kind: KFrontMatter, Start: 1, End: j + 1, Code: code, Lang: "yaml"})
					start = j + 1
				}
				break
			}
			yaml = yaml || reYAMLKey.MatchString(t)
		}
	}

	p := &parser{doc: d}
	p.parse(ls[start:])
	d.finish()
	return d
}

var reYAMLKey = regexp.MustCompile(`^[\w"'-][^:]*:(\s|$)`)

type parser struct {
	doc  *Doc
	path []Cont // open containers around the block being parsed
}

func (p *parser) add(b Block) {
	b.Path = slices.Clone(p.path)
	if n := len(p.path); n > 0 && p.path[n-1].First {
		c := p.path[n-1]
		b.Marker, b.Task = c.Marker, c.Task
		b.Ordered = c.Marker[0] >= '0' && c.Marker[0] <= '9'
		if b.Kind == KParagraph {
			b.Kind = KListItem
		}
	}
	for i := range p.path {
		if p.path[i].First { // the marker can sit alone on an earlier line
			b.Start = min(b.Start, p.path[i].line)
			p.path[i].First = false
		}
	}
	p.doc.Blocks = append(p.doc.Blocks, b)
}

// inside parses lines that sit in a container.
func (p *parser) inside(c Cont, ls []srcLine) {
	p.path = append(p.path, c)
	p.parse(ls)
	if n := len(p.path); p.path[n-1].First { // an empty list item
		p.add(Block{Kind: KParagraph, Start: ls[0].num, End: ls[0].num})
	}
	p.path = p.path[:len(p.path)-1]
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }

func expandTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		if r == '\t' {
			n := 4 - col%4
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

func indentOf(s string) int { return len(s) - len(strings.TrimLeft(s, " ")) }

// stripIndent removes up to n leading spaces.
func stripIndent(s string, n int) string { return s[min(n, indentOf(s)):] }

// startsBlock reports whether line i would interrupt a paragraph.
func startsBlock(ls []srcLine, i int) bool {
	t := ls[i].text
	// Most lines start with a letter, and only a table can start that way.
	if c := strings.TrimLeft(t, " "); c == "" || strings.IndexByte("#`~*-_+>|<=", c[0]) < 0 && (c[0] < '0' || c[0] > '9') {
		return isTable(ls, i)
	}
	if reATX.MatchString(t) || reFence.MatchString(t) || reHR.MatchString(t) || reQuote.MatchString(t) {
		return true
	}
	if m := reList.FindStringSubmatch(t); m != nil && !isBlank(m[4]) {
		// An ordered list only interrupts a paragraph when it starts at 1.
		return len(m[2]) == 1 || m[2] == "1." || m[2] == "1)"
	}
	return strings.HasPrefix(strings.TrimLeft(t, " "), "<!--") || reHTML1.MatchString(t) || reHTML6.MatchString(t) || isTable(ls, i)
}

// isTable reports whether a table starts at line i. As on GitHub, the header
// and the separator must have the same number of cells.
func isTable(ls []srcLine, i int) bool {
	return i+1 < len(ls) && strings.IndexByte(ls[i+1].text, '-') >= 0 && indentOf(ls[i].text) < 4 &&
		strings.Contains(ls[i].text+ls[i+1].text, "|") &&
		reTableSep.MatchString(ls[i+1].text) &&
		len(splitRow(ls[i].text)) == len(splitRow(ls[i+1].text))
}

// lazy reports whether line j, which lacks its container's prefix, still
// continues the paragraph at the end of sub.
func lazy(ls []srcLine, j int, sub []srcLine) bool {
	return len(sub) > 0 && !isBlank(sub[len(sub)-1].text) && !startsBlock(ls, j) && !reList.MatchString(ls[j].text) && !endsInBlock(sub)
}

// endsInBlock reports whether the last line of ls is in a fence, or is a
// one-line block that takes no continuation.
func endsInBlock(ls []srcLine) bool {
	open := ""
	for _, l := range ls {
		if open != "" {
			if closesFence(l.text, open, 0) {
				open = ""
			}
		} else if m := reFence.FindStringSubmatch(l.text); m != nil {
			open = m[2]
		}
	}
	last := ls[len(ls)-1].text
	return open != "" || reFence.MatchString(last) || reATX.MatchString(last) || reHR.MatchString(last)
}

func (p *parser) parse(ls []srcLine) {
	i := 0
	for i < len(ls) {
		t := ls[i].text
		if isBlank(t) {
			i++
			continue
		}

		// Indented code.
		if indentOf(t) >= 4 {
			var code []string
			last := i
			for j := i; j < len(ls) && (isBlank(ls[j].text) || indentOf(ls[j].text) >= 4); j++ {
				code = append(code, stripIndent(ls[j].text, 4))
				if !isBlank(ls[j].text) {
					last = j
				}
			}
			p.add(Block{Kind: KCode, Start: ls[i].num, End: ls[last].num, Code: code[:last-i+1]})
			i = last + 1
			continue
		}

		// A line that starts with a letter is a paragraph, or a table.
		if c := strings.TrimLeft(t, " ")[0]; c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			if isTable(ls, i) {
				i = p.table(ls, i)
			} else {
				i = p.paragraph(ls, i)
			}
			continue
		}

		// Fenced code.
		if m := reFence.FindStringSubmatch(t); m != nil {
			i = p.fence(ls, i, m)
			continue
		}

		// ATX heading.
		if m := reATX.FindStringSubmatch(t); m != nil {
			p.add(Block{Kind: KHeading, Start: ls[i].num, End: ls[i].num, Level: len(m[1]), Text: strings.TrimSpace(m[2])})
			i++
			continue
		}

		// Thematic break (checked before lists: "* * *" and "- - -").
		if reHR.MatchString(t) {
			p.add(Block{Kind: KRule, Start: ls[i].num, End: ls[i].num})
			i++
			continue
		}

		// Blockquote.
		if reQuote.MatchString(t) {
			var sub []srcLine
			j := i
			for ; j < len(ls); j++ {
				if m := reQuote.FindStringSubmatch(ls[j].text); m != nil {
					sub = append(sub, srcLine{text: m[1], num: ls[j].num})
				} else if !isBlank(ls[j].text) && lazy(ls, j, sub) {
					sub = append(sub, ls[j])
				} else {
					break
				}
			}
			p.inside(Cont{Quote: true}, sub)
			i = j
			continue
		}

		// List item.
		if m := reList.FindStringSubmatch(t); m != nil {
			i = p.item(ls, i, m)
			continue
		}

		// Table.
		if isTable(ls, i) {
			i = p.table(ls, i)
			continue
		}

		// HTML block.
		end := ""
		if m := reHTML1.FindStringSubmatch(t); m != nil {
			end = "</" + strings.ToLower(m[1]) + ">"
		} else if strings.HasPrefix(strings.TrimLeft(t, " "), "<!--") {
			end = "-->"
		}
		if end != "" || reHTML6.MatchString(t) || reHTML7.MatchString(t) {
			var code []string
			j := i
			for ; j < len(ls) && (end != "" || !isBlank(ls[j].text)); j++ {
				code = append(code, ls[j].text)
				if end != "" && strings.Contains(strings.ToLower(ls[j].text), end) {
					j++
					break
				}
			}
			p.add(Block{Kind: KHTML, Start: ls[i].num, End: ls[j-1].num, Code: code})
			i = j
			continue
		}

		// Reference definition. Footnote definitions render as paragraphs.
		if m := reRefDef.FindStringSubmatch(t); m != nil && m[1][0] != '^' {
			label := strings.ToLower(strings.TrimSpace(m[1]))
			if _, dup := p.doc.Refs[label]; !dup {
				p.doc.Refs[label] = m[2]
			}
			p.add(Block{Kind: KRefDef, Start: ls[i].num, End: ls[i].num, Label: m[1], URL: m[2]})
			i++
			continue
		}

		i = p.paragraph(ls, i)
	}
}

// paragraph parses a paragraph, or a heading with a line under it, and returns
// the index of the line after it.
func (p *parser) paragraph(ls []srcLine, i int) int {
	j := i
	setext := 0
	for ; j < len(ls) && !isBlank(ls[j].text); j++ {
		if j == i {
			continue
		}
		if reSetext1.MatchString(ls[j].text) {
			setext = 1
		} else if reSetext2.MatchString(ls[j].text) {
			setext = 2
		}
		if setext > 0 || startsBlock(ls, j) {
			break
		}
	}
	text := joinParagraph(ls[i:j])
	if setext > 0 {
		p.add(Block{Kind: KHeading, Start: ls[i].num, End: ls[j].num, Level: setext, Text: text})
		return j + 1
	}
	p.add(Block{Kind: KParagraph, Start: ls[i].num, End: ls[j-1].num, Text: text})
	return j
}

// joinParagraph joins paragraph lines with spaces. A hard break, written as
// two trailing spaces or a trailing backslash, becomes "  \n".
func joinParagraph(ls []srcLine) string {
	var b strings.Builder
	for k, l := range ls {
		t := strings.TrimSpace(l.text)
		if k == len(ls)-1 {
			b.WriteString(t)
			break
		}
		slashes := len(t) - len(strings.TrimRight(t, `\`))
		switch {
		case slashes%2 == 1:
			b.WriteString(t[:len(t)-1] + "  \n")
		case strings.HasSuffix(l.text, "  "):
			b.WriteString(t + "  \n")
		default:
			b.WriteString(t + " ")
		}
	}
	return b.String()
}

func closesFence(line, fence string, indent int) bool {
	t := strings.TrimSpace(line)
	return len(t) >= len(fence) && strings.Trim(t, fence[:1]) == "" && indentOf(line) < indent+4
}

func (p *parser) fence(ls []srcLine, i int, m []string) int {
	indent, fence := len(m[1]), m[2]
	lang, _, _ := strings.Cut(strings.TrimSpace(m[3]), " ")
	var code []string
	for j := i + 1; j < len(ls); j++ {
		if closesFence(ls[j].text, fence, indent) {
			p.add(Block{Kind: KCode, Start: ls[i].num, End: ls[j].num, Code: code, Lang: lang})
			return j + 1
		}
		code = append(code, stripIndent(ls[j].text, indent))
	}
	// Never closed: it runs to the end of its container.
	for len(code) > 0 && isBlank(code[len(code)-1]) {
		code = code[:len(code)-1]
	}
	p.add(Block{Kind: KCode, Start: ls[i].num, End: ls[i+len(code)].num, Code: code, Lang: lang, Unclosed: true})
	return len(ls)
}

// splitRow splits a table row into cells. As on GitHub, only a backslash
// protects a pipe. Backticks do not.
func splitRow(s string) []string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "|")
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, `\|`) {
		s = s[:len(s)-1]
	}
	cells := strings.Split(strings.ReplaceAll(s, `\|`, "\x00"), "|")
	for i, c := range cells {
		cells[i] = strings.TrimSpace(strings.ReplaceAll(c, "\x00", "|"))
	}
	return cells
}

func (p *parser) table(ls []srcLine, i int) int {
	var aligns []Align
	for _, s := range splitRow(ls[i+1].text) {
		a := AlignNone
		switch l, r := strings.HasPrefix(s, ":"), strings.HasSuffix(s, ":"); {
		case l && r:
			a = AlignCenter
		case r:
			a = AlignRight
		case l:
			a = AlignLeft
		}
		aligns = append(aligns, a)
	}
	b := Block{Kind: KTable, Start: ls[i].num, Header: splitRow(ls[i].text), Align: aligns}
	j := i + 2
	for ; j < len(ls) && !isBlank(ls[j].text) && !startsBlock(ls, j); j++ {
		b.Rows = append(b.Rows, splitRow(ls[j].text))
	}
	b.End = ls[j-1].num
	p.add(b)
	return j
}

// item parses one list item and returns the index of the line after it.
func (p *parser) item(ls []srcLine, i int, m []string) int {
	pad, text := len(m[3]), m[4]
	if pad > 4 { // the item starts with indented code
		text = strings.Repeat(" ", pad-1) + text
		pad = 1
	}
	if isBlank(text) {
		pad = 1
	}
	content := len(m[1]) + len(m[2]) + pad
	c := Cont{Marker: m[2], First: true, line: ls[i].num}
	if tm := reTask.FindStringSubmatch(text); tm != nil {
		c.Task, text = 1, tm[2]
		if tm[1] != " " {
			c.Task = 2
		}
	}
	sub := []srcLine{{text: text, num: ls[i].num}}
	j := i + 1
	for ; j < len(ls); j++ {
		t := ls[j].text
		switch {
		case isBlank(t):
			if len(sub) == 1 && isBlank(text) { // an empty item ends at a blank line
				p.inside(c, sub)
				return j
			}
			sub = append(sub, srcLine{num: ls[j].num})
			continue
		case indentOf(t) >= content:
			sub = append(sub, srcLine{text: t[content:], num: ls[j].num})
			continue
		case lazy(ls, j, sub):
			// Strip the indent, so the line can't turn into code or a heading.
			sub = append(sub, srcLine{text: strings.TrimLeft(t, " "), num: ls[j].num})
			continue
		}
		break
	}
	p.inside(c, sub)
	return j
}

// finish computes slugs and sections.
func (d *Doc) finish() {
	seen := map[string]int{}
	section := -1
	for i := range d.Blocks {
		b := &d.Blocks[i]
		if b.Kind == KHeading {
			s := Slug(PlainText(b.Text, d.Refs))
			if n, ok := seen[s]; ok {
				seen[s] = n + 1
				s = s + "-" + strconv.Itoa(n+1)
			} else {
				seen[s] = 0
			}
			b.Slug = s
			section = i
			b.Section = i
			continue
		}
		b.Section = section
	}
}

// Slug makes a GitHub-style heading anchor.
func Slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_' || r == '-':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// Headings returns the indices of heading blocks.
func (d *Doc) Headings() []int {
	var out []int
	for i, b := range d.Blocks {
		if b.Kind == KHeading {
			out = append(out, i)
		}
	}
	return out
}

// BlockAt returns the index of the block that contains source line n, or the
// nearest block after it, or -1.
func (d *Doc) BlockAt(line int) int {
	best := -1
	for i, b := range d.Blocks {
		if line >= b.Start && line <= b.End {
			return i
		}
		if b.Start > line && best == -1 {
			best = i
		}
	}
	if best == -1 && len(d.Blocks) > 0 {
		return len(d.Blocks) - 1
	}
	return best
}

// Source returns the raw source lines of a block.
func (d *Doc) Source(b Block) []string {
	if b.Start < 1 || b.End > len(d.Lines) || b.Start > b.End {
		return nil
	}
	return d.Lines[b.Start-1 : b.End]
}

// SourceText is the block's raw source joined with newlines.
func (d *Doc) SourceText(b Block) string { return strings.Join(d.Source(b), "\n") }

// SectionPath returns "H1 › H2 › H3" for the block at index i.
func (d *Doc) SectionPath(i int) string {
	if i < 0 || i >= len(d.Blocks) {
		return ""
	}
	var path []string
	level := 7
	for k := i; k >= 0; k-- {
		b := d.Blocks[k]
		if b.Kind == KHeading && b.Level < level {
			path = append([]string{PlainText(b.Text, d.Refs)}, path...)
			level = b.Level
			if level == 1 {
				break
			}
		}
	}
	return strings.Join(path, " › ")
}

// PlainOf returns the readable text of any block, for search and excerpts.
func (d *Doc) PlainOf(b Block) string {
	switch b.Kind {
	case KCode, KHTML, KFrontMatter:
		return strings.Join(b.Code, "\n")
	case KTable:
		var parts []string
		parts = append(parts, strings.Join(b.Header, " | "))
		for _, r := range b.Rows {
			parts = append(parts, strings.Join(r, " | "))
		}
		return PlainText(strings.Join(parts, "\n"), d.Refs)
	case KRule:
		return "---"
	case KRefDef:
		return "[" + b.Label + "]: " + b.URL
	}
	return PlainText(b.Text, d.Refs)
}
