package mdparse

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const LinesPerPage = 512

type Book struct {
	Lines    *Text
	Refs     *Refs
	Sections []Section

	linesPerPage int
	pages        []pageStart
	anchors      []anchor
}

type Section struct {
	Text    string
	Line    int32
	Words   int32
	Level   int8
	IsIntro bool
	repeat  int32
}

type pageStart struct {
	line       int32
	nextID     int32
	nextHTMLID int32
	containers []openContainer
	elements   []element
	above      Block
}

type anchor uint64

func anchorOf(slug string, section int) anchor {
	return anchor(uint64(uint32(HashOf(slug)))<<32 | uint64(uint32(section)))
}

func (a anchor) section() int                 { return int(uint32(a)) }
func (a anchor) sharesHashWith(o anchor) bool { return a>>32 == o>>32 }

func Open(name, source string) *Book { return openInPages(name, source, LinesPerPage) }

func openInPages(name, source string, linesPerPage int) *Book {
	isMDX := len(name) > 4 && strings.EqualFold(name[len(name)-4:], ".mdx")
	b := &Book{
		Lines:        NewText(source),
		Refs:         &Refs{Links: map[string]Ref{}, Notes: map[string]Note{}, Vars: map[string]string{}, MDX: isMDX},
		linesPerPage: linesPerPage,
	}
	b.survey()
	return b
}

func ParseFile(name, source string) *Doc {
	b := Open(name, source)
	return b.Pages(0, b.PageCount())
}

func Parse(source string) *Doc { return ParseFile("", source) }

func (b *Book) PageCount() int { return len(b.pages) }

func (b *Book) PageLines(page int) (first, last int) {
	last = b.Lines.Len()
	if page+1 < len(b.pages) {
		last = int(b.pages[page+1].line)
	}
	return int(b.pages[page].line) + 1, last
}

func (b *Book) PageAt(line int) int {
	next, _ := slices.BinarySearchFunc(b.pages, int32(line), func(p pageStart, line int32) int { return cmp.Compare(p.line, line) })
	return max(next-1, 0)
}

func (b *Book) BlockAbove(page int) *Block {
	if above := &b.pages[page].above; above.End > 0 {
		return above
	}
	return nil
}

func (b *Book) Pages(from, to int) *Doc {
	d := &Doc{Book: b}
	for page := from; page < to; page++ {
		blocks := b.parsePage(page)
		if d.Blocks == nil {
			d.Blocks = blocks
		} else {
			d.Blocks = append(d.Blocks, blocks...)
		}
	}
	return d
}

var spareBlocks = sync.Pool{New: func() any { return new([]Block) }}

func takeSpareBlocks() []Block { return (*spareBlocks.Get().(*[]Block))[:0] }

func Recycle(blocks []Block) {
	clear(blocks[:cap(blocks)])
	blocks = blocks[:0]
	spareBlocks.Put(&blocks)
}

func (b *Book) parsePage(page int) []Block {
	s := b.pages[page].clone()
	p := b.newParser(&s)
	p.refsKnown = true
	end := b.Lines.Len()
	isLast := page+1 == len(b.pages)
	if !isLast {
		end = int(b.pages[page+1].line)
	}
	for ; p.lineIndex < end; p.lineIndex++ {
		p.readLine(p.source(p.lineIndex))
	}
	if isLast {
		p.closeTo(0)
	}
	html := s.htmlReader(b.Refs)
	blocks := html.readAll(p.blocks, isLast)
	if html.out != nil {
		Recycle(p.blocks)
	}
	nameFolds(blocks, page)
	b.nameHeadings(blocks)
	return blocks
}

func (b *Book) newParser(s *pageStart) *parser {
	p := &parser{book: b, text: b.Lines.Reader(), mdx: b.Refs.MDX, lineIndex: int(s.line), containers: s.containers, nextID: s.nextID, blocks: takeSpareBlocks()}
	if s.line == 0 {
		p.lineIndex = p.readFrontMatter()
	}
	return p
}

func (s *pageStart) htmlReader(refs *Refs) *htmlReader {
	return &htmlReader{refs: refs, open: s.elements, nextID: s.nextHTMLID}
}

func (s pageStart) clone() pageStart {
	s.containers = slices.Clone(s.containers)
	s.elements = slices.Clone(s.elements)
	for i := range s.elements {
		if c := s.elements[i].container; c != nil {
			copied := *c
			s.elements[i].container = &copied
		}
		s.elements[i].tabTitles = slices.Clone(s.elements[i].tabTitles)
	}
	return s
}

func (b *Book) survey() {
	var mentioned []string
	start := pageStart{nextHTMLID: firstHTMLContainerID}
	b.pages = append(b.pages, start.clone())
	p := b.newParser(&start)
	html := start.htmlReader(b.Refs)
	endPage := func(isLast bool) {
		blocks := html.readAll(p.blocks, isLast)
		nameFolds(blocks, len(b.pages)-1)
		b.collect(blocks, &mentioned)
		if !isLast {
			b.startPage(p, html, blocks)
		}
		if html.out != nil {
			Recycle(html.out)
			html.out = nil
		}
		clear(p.blocks)
		p.blocks = p.blocks[:0]
	}
	for ; p.lineIndex < b.Lines.Len(); p.lineIndex++ {
		p.readLine(p.source(p.lineIndex))
		if p.canEndPage(int(b.pages[len(b.pages)-1].line), html) {
			endPage(false)
		}
	}
	p.closeTo(0)
	endPage(true)
	b.numberNotes(mentioned)
	b.countWords()
	b.nameSections()
}

func (p *parser) canEndPage(firstLine int, html *htmlReader) bool {
	next := p.lineIndex + 1
	if next-firstLine < p.book.linesPerPage || p.leaf != noLeaf || len(p.blocks) == 0 || !p.hasLine(next) {
		return false
	}
	last := p.blocks[len(p.blocks)-1].Kind
	continuesLast := last == KHTML || last == KHidden || strings.HasPrefix(strings.TrimLeft(p.text.At(next), " \t"), ":")
	isUnstarted := func(c *Cont) bool { return c != nil && c.First }
	return !continuesLast &&
		!slices.ContainsFunc(p.containers, func(c openContainer) bool { return isUnstarted(&c.Cont) }) &&
		!slices.ContainsFunc(html.open, func(e element) bool { return e.needsTitle || isUnstarted(e.container) })
}

func (b *Book) startPage(p *parser, html *htmlReader, blocks []Block) {
	next := pageStart{line: int32(p.lineIndex + 1), nextID: p.nextID, nextHTMLID: html.nextID, containers: p.containers, elements: html.open}
	next = next.clone()
	next.above = b.pages[len(b.pages)-1].above
	for _, block := range slices.Backward(blocks) {
		if block.Kind != KHidden {
			next.above = Block{Kind: block.Kind, Level: block.Level, Start: block.Start, End: block.End, Path: slices.Clone(block.Path)}
			break
		}
	}
	b.pages = append(b.pages, next)
}

func (b *Book) collect(blocks []Block, mentioned *[]string) {
	b.Refs.mentioned = mentioned
	defer func() { b.Refs.mentioned = nil }()
	for i := range blocks {
		block := &blocks[i]
		switch block.Kind {
		case KHeading:
			b.Sections = append(b.Sections, Section{Text: block.Text, Line: int32(block.Start), Level: block.Level})
		case KFrontMatter, KHidden, KModule:
		default:
			if len(b.Sections) == 0 {
				b.Sections = append(b.Sections, Section{Text: "Introduction", Line: int32(block.Start), Level: 1, IsIntro: true})
			}
		}
		for _, text := range block.texts() {
			if strings.Contains(text, "[^") {
				ParseInline(text, b.Refs)
			}
		}
	}
}

func (b *Block) texts() []string {
	if b.Kind != KTable {
		return []string{b.Text}
	}
	return slices.Concat(append(b.Rows, b.Header)...)
}

func (b *Book) numberNotes(mentioned []string) {
	next := 1
	for _, label := range mentioned {
		if note, defined := b.Refs.Notes[label]; defined && note.Num == 0 {
			note.Num = next
			b.Refs.Notes[label] = note
			next++
		}
	}
}

func (b *Book) countWords() {
	reader := b.Lines.Reader()
	for i := range b.Sections {
		for line := int(b.Sections[i].Line); line <= b.SectionEnd(i); line++ {
			b.Sections[i].Words += wordsIn(reader.At(line - 1))
		}
	}
}

func (b *Book) Words() int {
	total := 0
	for i := range b.Sections {
		total += int(b.Sections[i].Words)
	}
	return total
}

func (b *Book) NoteBlocks(label string) []Block {
	page := b.PageAt(max(b.Refs.Notes[label].Line, 1))
	d := b.Pages(page, min(page+2, len(b.pages)))
	from, to := d.noteRange(label)
	return d.Blocks[from:to]
}

func (b *Book) SectionBlocks(line, mostPages int) []Block {
	page := b.PageAt(line)
	d := b.Pages(page, min(page+mostPages, len(b.pages)))
	from := d.BlockAt(line)
	if from < 0 {
		return nil
	}
	return d.Blocks[from:d.endOfSection(from)]
}

func wordsIn(line string) int32 {
	words, inWord := int32(0), false
	for i := range len(line) {
		isSpace := line[i] == ' '
		if !isSpace && !inWord {
			words++
		}
		inWord = !isSpace
	}
	return words
}

func (b *Book) SectionEnd(i int) int {
	if i+1 < len(b.Sections) {
		return int(b.Sections[i+1].Line) - 1
	}
	return b.Lines.Len()
}

func (b *Book) SectionAt(line int) int {
	i, found := slices.BinarySearchFunc(b.Sections, int32(line), func(s Section, line int32) int { return cmp.Compare(s.Line, line) })
	if found {
		return i
	}
	return i - 1
}

func (b *Book) Title(i int) string {
	text, _ := headingID(b.Sections[i].Text)
	return PlainText(text, b.Refs)
}

func (b *Book) SectionPath(line int) string {
	var path []string
	level := int8(7)
	for i := b.SectionAt(line); i >= 0 && level > 1; i-- {
		if s := &b.Sections[i]; !s.IsIntro && s.Level < level {
			path = append(path, b.Title(i))
			level = s.Level
		}
	}
	slices.Reverse(path)
	return strings.Join(path, " › ")
}

func (b *Book) nameSections() {
	b.Sections = append(make([]Section, 0, len(b.Sections)), b.Sections...)
	b.pages = append(make([]pageStart, 0, len(b.pages)), b.pages...)
	b.anchors = make([]anchor, 0, len(b.Sections))
	for i := range b.Sections {
		if !b.Sections[i].IsIntro {
			b.anchors = append(b.anchors, anchorOf(b.plainSlug(i), i))
		}
	}
	slices.Sort(b.anchors)
	for i, a := range b.anchors {
		for before := i - 1; before >= 0 && b.anchors[before].sharesHashWith(a); before-- {
			if earlier := b.anchors[before].section(); b.plainSlug(earlier) == b.plainSlug(a.section()) {
				b.Sections[a.section()].repeat = b.Sections[earlier].repeat + 1
				break
			}
		}
	}
}

func HashOf(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

func (b *Book) plainSlug(i int) string {
	if _, id := headingID(b.Sections[i].Text); id != "" {
		return id
	}
	return Slug(b.Title(i))
}

func (b *Book) SlugOf(i int) string {
	slug := b.plainSlug(i)
	if repeat := b.Sections[i].repeat; repeat > 0 {
		return slug + "-" + strconv.Itoa(int(repeat))
	}
	return slug
}

func (b *Book) LineOfAnchor(slug string) (line int, ok bool) {
	section := b.sectionNamed(slug, slug)
	if dash := strings.LastIndexByte(slug, '-'); dash > 0 {
		if repeated := b.sectionNamed(slug[:dash], slug); section < 0 || repeated >= 0 && repeated < section {
			section = repeated
		}
	}
	if section < 0 {
		return 0, false
	}
	return int(b.Sections[section].Line), true
}

func (b *Book) sectionNamed(plainSlug, slug string) int {
	first := anchorOf(plainSlug, 0)
	i, _ := slices.BinarySearch(b.anchors, first)
	for ; i < len(b.anchors) && b.anchors[i].sharesHashWith(first); i++ {
		if section := b.anchors[i].section(); b.SlugOf(section) == slug {
			return section
		}
	}
	return -1
}

func (b *Book) nameHeadings(blocks []Block) {
	section := -1
	for i := range blocks {
		block := &blocks[i]
		if block.Kind != KHeading {
			continue
		}
		if section < 0 {
			section, _ = slices.BinarySearchFunc(b.Sections, int32(block.Start), func(s Section, line int32) int { return cmp.Compare(s.Line, line) })
		}
		block.Detail = &Detail{Slug: b.SlugOf(section)}
		block.Text, _ = headingID(block.Text)
		section++
	}
}

func nameFolds(blocks []Block, page int) {
	seen := map[string]int{}
	unique := func(name string) string {
		seen[name]++
		return fmt.Sprintf("%s-%d@%d", name, seen[name], page)
	}
	for i := range blocks {
		block := &blocks[i]
		switch block.Kind {
		case KOpen:
			box := block.Path[len(block.Path)-1].Box
			box.Slug = unique("+" + box.Name + "/" + box.Title)
		case KModule:
			block.Slug = unique("+module")
		}
	}
}
