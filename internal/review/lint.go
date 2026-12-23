package review

import (
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"redline/internal/mdparse"
)

type Finding struct {
	Line int    `json:"line"`
	Msg  string `json:"msg"`
}

const longParagraph = 150

var (
	reTodo     = regexp.MustCompile(`\b(TODO|FIXME|TBD|XXX)\b`)
	reNoAlt    = regexp.MustCompile(`!\[\s*\]\(`)
	reScheme   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
	reAnchorID = regexp.MustCompile(`(?i)<[a-z][^>]*\s(?:id|name)\s*=\s*["']?([^"'\s>]+)`)
	reTagName  = regexp.MustCompile(`^</?([a-zA-Z][a-zA-Z0-9-]*)`)
)

var tagsShownByGitHub = strings.Fields(`a abbr b bdo blockquote br caption center cite code col colgroup dd del details
	dfn div dl dt em figcaption figure font h1 h2 h3 h4 h5 h6 hr i img ins kbd li mark ol p picture pre q rp rt ruby s
	samp section small source span strike strong sub summary sup svg table tbody td tfoot th thead time tr tt ul var video wbr`)

type Target struct {
	Path   string
	Anchor string
}

func Resolve(doc, link string) (Target, bool) {
	if reScheme.MatchString(link) || strings.HasPrefix(link, "//") {
		return Target{}, false
	}
	path, anchor, _ := strings.Cut(link, "#")
	path, _, _ = strings.Cut(path, "?")
	if p, err := url.PathUnescape(path); err == nil {
		path = p
	}
	if a, err := url.PathUnescape(anchor); err == nil {
		anchor = a
	}
	switch {
	case path == "":
	case doc == "":
	case strings.HasPrefix(path, "/"):
		if inRepository := filepath.Join(Root(filepath.Dir(doc)), path); exists(inRepository) {
			path = inRepository
		}
	default:
		path = filepath.Join(filepath.Dir(doc), path)
	}
	return Target{path, anchor}, true
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func Root(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if d == filepath.Dir(d) {
			return dir
		}
	}
}

func IsMarkdown(path string) bool {
	return slices.Contains([]string{".md", ".markdown", ".mdx"}, strings.ToLower(filepath.Ext(path)))
}

func FindAnchor(d *mdparse.Book, anchor string) int {
	if line, ok := d.LineOfAnchor(strings.ToLower(anchor)); ok {
		return line
	}
	if !d.Lines.Contains(anchor) {
		return 0
	}
	reader := d.Lines.Reader()
	for i := range d.Lines.Len() {
		line := reader.At(i)
		if !strings.Contains(line, anchor) {
			continue
		}
		for _, m := range reAnchorID.FindAllStringSubmatch(line, -1) {
			if m[1] == anchor {
				return i + 1
			}
		}
	}
	return 0
}

type linter struct {
	path      string
	book      *mdparse.Book
	findings  []Finding
	linked    map[string]*mdparse.Book
	files     map[string]fs.FileInfo
	trail     []string
	level     int
	firstTop  int
	seenPaths map[uint64]int32
}

const mostLinkedFilesHeld = 16

func Lint(path string, book *mdparse.Book) []Finding { return LintUpTo(path, book, math.MaxInt) }

func LintUpTo(path string, book *mdparse.Book, limit int) []Finding {
	l := &linter{path: path, book: book, linked: map[string]*mdparse.Book{}, files: map[string]fs.FileInfo{}, seenPaths: map[uint64]int32{}}
	for page := 0; page < book.PageCount() && len(l.findings) < limit; page++ {
		doc := book.Pages(page, page+1)
		for i := range doc.Blocks {
			l.checkBlock(doc, &doc.Blocks[i])
		}
		mdparse.Recycle(doc.Blocks)
	}
	slices.SortStableFunc(l.findings, func(a, b Finding) int { return a.Line - b.Line })
	found := slices.Compact(l.findings)
	return found[:min(len(found), limit)]
}

func (l *linter) add(line int, format string, args ...any) {
	l.findings = append(l.findings, Finding{line, fmt.Sprintf(format, args...)})
}

func (l *linter) checkBlock(d *mdparse.Doc, b *mdparse.Block) {
	switch b.Kind {
	case mdparse.KHeading:
		l.checkHeading(b)
	case mdparse.KCode, mdparse.KModule, mdparse.KExpr:
		if b.Unclosed {
			l.add(b.Start, "code fence is never closed")
		}
		return
	case mdparse.KTable:
		l.checkRows(b)
	case mdparse.KParagraph, mdparse.KListItem:
		if n := len(strings.Fields(b.Text)); n > longParagraph {
			l.add(b.Start, "long paragraph, %d words", n)
		}
	}
	if !slices.Contains([]mdparse.Kind{mdparse.KFrontMatter, mdparse.KHTML, mdparse.KHidden, mdparse.KMath}, b.Kind) {
		l.checkSource(d, b)
	}
	l.checkTags(b)
	for _, link := range d.BlockLinks(*b) {
		l.checkLink(d, b, link.URL)
	}
}

func (l *linter) checkHeading(b *mdparse.Block) {
	level := int(b.Level)
	if level == 1 {
		if l.firstTop > 0 {
			l.add(b.Start, "second top-level heading, the first is on line %d", l.firstTop)
		} else {
			l.firstTop = b.Start
		}
	}
	if l.level > 0 && level > l.level+1 {
		l.add(b.Start, "heading jumps from level %d to %d", l.level, level)
	}
	l.level = level
	l.trail = append(l.trail[:min(level-1, len(l.trail))], strings.Clone(b.Text))
	path := mdparse.HashOf(strings.Join(l.trail, "\n"))
	if first, seen := l.seenPaths[path]; seen {
		l.add(b.Start, "same heading as line %d", first)
	} else {
		l.seenPaths[path] = int32(b.Start)
	}
}

func (l *linter) checkRows(b *mdparse.Block) {
	if b.Header == nil || b.RowAt != nil {
		return
	}
	for i, row := range b.Rows {
		if len(row) != len(b.Header) {
			l.add(b.Start+2+i, "row has %d cells, the header has %d%s", len(row), len(b.Header), pipeHint(len(row) > len(b.Header)))
		}
	}
}

func (l *linter) checkSource(d *mdparse.Doc, b *mdparse.Block) {
	reader := d.Lines.Reader()
	for number := b.Start; number <= b.End; number++ {
		line := reader.At(number - 1)
		if mayHoldTodo(line) {
			if m := reTodo.FindString(mdparse.PlainText(stripCode(line), d.Refs)); m != "" {
				l.add(number, "%s left in the text", m)
			}
		}
		if strings.Contains(line, "![") && reNoAlt.MatchString(stripCode(line)) {
			l.add(number, "image without alt text")
		}
	}
}

func (l *linter) checkTags(b *mdparse.Block) {
	for _, text := range append([]string{b.Text}, cells(*b)...) {
		if strings.IndexByte(text, '<') < 0 {
			continue
		}
		for _, sp := range mdparse.ParseInline(text, l.book.Refs) {
			if sp.Style&mdparse.SHTML == 0 {
				continue
			}
			if m := reTagName.FindStringSubmatch(sp.Text); m != nil && !slices.Contains(tagsShownByGitHub, strings.ToLower(m[1])) {
				l.add(b.Start, "GitHub hides %s, it looks like an HTML tag", sp.Text)
			}
		}
	}
}

func (l *linter) checkLink(d *mdparse.Doc, b *mdparse.Block, link string) {
	target, ok := Resolve(l.path, link)
	isSiteRoute := d.Refs.MDX && strings.HasPrefix(link, "/")
	if !ok || isSiteRoute || (l.path == "" && target.Path != "") {
		return
	}
	book := l.book
	if target.Path != "" {
		info := l.lookUp(target.Path)
		if info == nil {
			l.add(linkLine(d, *b, link), "link to a missing file: %s", link)
			return
		}
		if target.Anchor == "" || info.IsDir() || !IsMarkdown(target.Path) {
			return
		}
		book = l.openLinked(target.Path)
	}
	if target.Anchor != "" && FindAnchor(book, target.Anchor) == 0 {
		l.add(linkLine(d, *b, link), "link to a missing heading: %s", link)
	}
}

func (l *linter) lookUp(path string) fs.FileInfo {
	info, known := l.files[path]
	if !known {
		info, _ = os.Stat(path)
		l.files[path] = info
	}
	return info
}

func (l *linter) openLinked(path string) *mdparse.Book {
	if book := l.linked[path]; book != nil {
		return book
	}
	if len(l.linked) >= mostLinkedFilesHeld {
		clear(l.linked)
	}
	source, _ := os.ReadFile(path)
	l.linked[path] = mdparse.Open(path, string(source))
	return l.linked[path]
}

func mayHoldTodo(l string) bool {
	return strings.Contains(l, "TODO") || strings.Contains(l, "FIXME") || strings.Contains(l, "TBD") || strings.Contains(l, "XXX")
}

func pipeHint(extra bool) string {
	if extra {
		return `. Write a literal pipe as \|`
	}
	return ""
}

func cells(b mdparse.Block) []string {
	out := slices.Clone(b.Header)
	for _, r := range b.Rows {
		out = append(out, r...)
	}
	return out
}

var reCodeSpan = regexp.MustCompile("`[^`]*`")

func stripCode(l string) string { return reCodeSpan.ReplaceAllString(l, "") }

func linkLine(d *mdparse.Doc, b mdparse.Block, url string) int {
	for k, l := range d.Source(b) {
		if strings.Contains(l, url) {
			return b.Start + k
		}
	}
	return b.Start
}
