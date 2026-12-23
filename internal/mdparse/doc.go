// Package mdparse parses Markdown and MDX into blocks and inline spans while preserving source line ranges.
package mdparse

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type Kind uint8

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
	KMath
	KOpen
	KHidden
	KTerm
	KModule
	KExpr
	KContents
)

var kindNames = [...]string{"heading", "paragraph", "list item", "code", "table", "rule", "html", "front matter",
	"reference", "math", "title", "hidden", "term", "module", "expression", "contents"}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "block"
}

type Align uint8

const (
	AlignNone Align = iota
	AlignLeft
	AlignCenter
	AlignRight
)

type Task int8

const (
	NoTask Task = iota
	TaskOpen
	TaskDone
)

type Block struct {
	Kind     Kind
	Level    int8
	Task     Task
	Ordered  bool
	Center   bool
	Unclosed bool
	Start    int
	End      int
	Text     string
	Marker   string
	Path     []Cont
	*Detail
}

type Detail struct {
	Code   []string
	Lang   string
	Info   string
	Header []string
	Rows   [][]string
	RowAt  []int
	Align  []Align
	Slug   string
	Label  string
	URL    string
}

var noDetail Detail

func (d *Doc) addBlock(b Block) {
	if b.Detail == nil {
		b.Detail = &noDetail
	}
	d.Blocks = append(d.Blocks, b)
}

type ContKind uint8

const (
	CItem ContKind = iota
	CQuote
	CCallout
	CFold
	CFootnote
	CDefinition
	CBox
	CPlain
)

type Cont struct {
	Kind   ContKind
	First  bool
	Task   Task
	ID     int32
	Line   int32
	Marker string
	Box    *Box
}

type Box struct {
	Name    string
	Title   string
	Slug    string
	URL     string
	Attrs   []Attr
	CanFold bool
	Closed  bool
	Center  bool
}

type Attr struct{ Name, Value string }

type Ref struct{ URL, Title string }

type Note struct {
	Num  int
	Line int
}

type Refs struct {
	Links map[string]Ref
	Notes map[string]Note
	Vars  map[string]string
	MDX   bool
}

type Doc struct {
	Lines  []string
	Blocks []Block
	Refs   *Refs
}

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

func Parse(src string) *Doc { return ParseFile("", src) }

func ParseFile(name, src string) *Doc {
	d := parseBlocks(src, len(name) > 4 && strings.EqualFold(name[len(name)-4:], ".mdx"))
	d.readHTML()
	d.numberNotes()
	d.assignSlugs()
	return d
}

func (d *Doc) numberNotes() {
	if len(d.Refs.Notes) == 0 {
		return
	}
	n := 0
	see := func(text string) {
		if !strings.Contains(text, "[^") {
			return
		}
		for _, sp := range ParseInline(text, d.Refs) {
			if sp.Style&SFootnote == 0 {
				continue
			}
			label := strings.TrimPrefix(sp.URL, NoteURL)
			if note := d.Refs.Notes[label]; note.Num == 0 && note.Line > 0 {
				n++
				note.Num = n
				d.Refs.Notes[label] = note
			}
		}
	}
	for _, b := range d.Blocks {
		see(b.Text)
		for _, c := range b.Header {
			see(c)
		}
		for _, r := range b.Rows {
			for _, c := range r {
				see(c)
			}
		}
	}
}

func (d *Doc) assignSlugs() {
	seen := map[string]int{}
	unique := func(s string) string {
		n, ok := seen[s]
		if !ok {
			seen[s] = 0
			return s
		}
		seen[s] = n + 1
		return s + "-" + strconv.Itoa(n+1)
	}
	for i := range d.Blocks {
		b := &d.Blocks[i]
		switch b.Kind {
		case KHeading:
			if text, id := headingID(b.Text); id != "" {
				b.Text, b.Detail = text, &Detail{Slug: id}
				seen[id] = 0
				break
			}
			b.Detail = &Detail{Slug: unique(Slug(PlainText(b.Text, d.Refs)))}
		case KOpen:
			if box := b.Path[len(b.Path)-1].Box; box != nil {
				box.Slug = unique("+" + box.Name + "/" + box.Title)
			}
		case KModule:
			b.Slug = unique("+module")
		}
	}
}

func headingID(s string) (text, id string) {
	if !strings.HasSuffix(s, "}") {
		return s, ""
	}
	i := strings.LastIndex(s, "{#")
	if i < 0 {
		return s, ""
	}
	id, _, _ = strings.Cut(s[i+2:len(s)-1], " ")
	if id == "" || strings.ContainsAny(id, "{}\"'`") {
		return s, ""
	}
	return strings.TrimSpace(s[:i]), id
}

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

func (d *Doc) Headings() []int {
	var out []int
	for i, b := range d.Blocks {
		if b.Kind == KHeading {
			out = append(out, i)
		}
	}
	return out
}

func (d *Doc) BlockAt(line int) int {
	next, _ := slices.BinarySearchFunc(d.Blocks, line+1, func(b Block, start int) int { return b.Start - start })
	if next > 0 && d.Blocks[next-1].End >= line {
		return next - 1
	}
	return min(next, len(d.Blocks)-1)
}

func (d *Doc) Source(b Block) []string {
	if b.Start < 1 || b.End > len(d.Lines) || b.Start > b.End {
		return nil
	}
	return d.Lines[b.Start-1 : b.End]
}

func (d *Doc) SourceText(b Block) string { return strings.Join(d.Source(b), "\n") }

func (d *Doc) SectionPath(i int) string {
	if i < 0 || i >= len(d.Blocks) {
		return ""
	}
	var path []string
	level := int8(7)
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

func (d *Doc) PlainOf(b Block) string {
	switch b.Kind {
	case KCode, KHTML, KFrontMatter, KMath, KModule, KExpr, KHidden:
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

func (d *Doc) SectionEnd(heading int) int {
	level := d.Blocks[heading].Level
	if d.Blocks[heading].Kind != KHeading {
		level = 6
	}
	for i := heading + 1; i < len(d.Blocks); i++ {
		if b := &d.Blocks[i]; b.Kind == KHeading && b.Level <= level {
			return i
		}
	}
	return len(d.Blocks)
}

func (d *Doc) NoteBlocks(label string) (from, to int) {
	isInNote := func(b Block) bool {
		return slices.ContainsFunc(b.Path, func(c Cont) bool { return c.Kind == CFootnote && c.Box.Name == label })
	}
	from = slices.IndexFunc(d.Blocks, isInNote)
	if from < 0 {
		return 0, 0
	}
	to = from
	for to < len(d.Blocks) && isInNote(d.Blocks[to]) {
		to++
	}
	return from, to
}
