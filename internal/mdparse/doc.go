// Package mdparse parses Markdown and MDX into blocks and inline spans while preserving source line ranges.
package mdparse

import (
	"slices"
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

	mentioned *[]string
}

type Doc struct {
	*Book
	Blocks []Block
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

func (b *Book) Source(block Block) []string {
	if block.Start < 1 || block.End > b.Lines.Len() || block.Start > block.End {
		return nil
	}
	return b.Lines.Slice(block.Start-1, block.End)
}

func (b *Book) SourceText(block Block) string { return b.Lines.Join(block.Start-1, block.End) }

func (b *Book) PlainOf(block Block) string {
	switch block.Kind {
	case KCode, KHTML, KFrontMatter, KMath, KModule, KExpr, KHidden:
		return strings.Join(block.Code, "\n")
	case KTable:
		var parts []string
		parts = append(parts, strings.Join(block.Header, " | "))
		for _, r := range block.Rows {
			parts = append(parts, strings.Join(r, " | "))
		}
		return PlainText(strings.Join(parts, "\n"), b.Refs)
	case KRule:
		return "---"
	case KRefDef:
		return "[" + block.Label + "]: " + block.URL
	}
	return PlainText(block.Text, b.Refs)
}

func (d *Doc) endOfSection(heading int) int {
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

func (d *Doc) noteRange(label string) (from, to int) {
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
