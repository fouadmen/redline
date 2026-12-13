package review

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"redline/internal/mdparse"
)

// Finding is a mechanical problem in a document.
type Finding struct {
	Line int    `json:"line"`
	Msg  string `json:"msg"`
}

const longParagraph = 150 // words

var (
	reTodo     = regexp.MustCompile(`\b(TODO|FIXME|TBD|XXX)\b`)
	reNoAlt    = regexp.MustCompile(`!\[\s*\]\(`)
	reScheme   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
	reAnchorID = regexp.MustCompile(`(?i)<[a-z][^>]*\s(?:id|name)\s*=\s*["']?([^"'\s>]+)`)
	reTagName  = regexp.MustCompile(`^</?([a-zA-Z][a-zA-Z0-9-]*)`)
)

// Tags GitHub shows. It drops any other, so a placeholder such as <date>
// vanishes from the page.
var shownTags = strings.Fields(`a abbr b bdo blockquote br caption center cite code col colgroup dd del details
	dfn div dl dt em figcaption figure font h1 h2 h3 h4 h5 h6 hr i img ins kbd li mark ol p picture pre q rp rt ruby s
	samp section small source span strike strong sub summary sup svg table tbody td tfoot th thead time tr tt ul var video wbr`)

// Target is where a relative link leads.
type Target struct {
	Path   string // "" for the same file
	Anchor string
}

// Resolve splits a link into a file and an anchor. It reports false for links
// with a scheme, such as https.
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
	case strings.HasPrefix(path, "/"): // from the repository's root, as on GitHub
		root := Root(filepath.Dir(doc))
		if _, err := os.Stat(filepath.Join(root, path)); err == nil {
			path = filepath.Join(root, path)
		}
	default:
		path = filepath.Join(filepath.Dir(doc), path)
	}
	return Target{path, anchor}, true
}

// Root returns the Git repository around dir, or dir itself.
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

// IsMarkdown reports whether a path names a Markdown file.
func IsMarkdown(path string) bool {
	return slices.Contains([]string{".md", ".markdown", ".mdx"}, strings.ToLower(filepath.Ext(path)))
}

// FindAnchor returns the line an anchor points at, or 0.
func FindAnchor(d *mdparse.Doc, anchor string) int {
	for _, b := range d.Blocks {
		if b.Kind == mdparse.KHeading && b.Slug == strings.ToLower(anchor) {
			return b.Start
		}
	}
	for i, l := range d.Lines {
		for _, m := range reAnchorID.FindAllStringSubmatch(l, -1) {
			if m[1] == anchor {
				return i + 1
			}
		}
	}
	return 0
}

// Lint looks for problems a machine can find, so the reader needn't.
func Lint(path string, d *mdparse.Doc) []Finding {
	var out []Finding
	add := func(line int, format string, args ...any) {
		out = append(out, Finding{line, fmt.Sprintf(format, args...)})
	}
	docs := map[string]*mdparse.Doc{} // other files, for their anchors
	files := map[string]fs.FileInfo{} // what links lead to, nil when missing
	lookup := func(p string) fs.FileInfo {
		st, known := files[p]
		if !known {
			st, _ = os.Stat(p)
			files[p] = st
		}
		return st
	}
	var trail []string // the headings above, by level
	level, h1 := 0, 0
	seen := map[string]int{}

	for _, b := range d.Blocks {
		switch b.Kind {
		case mdparse.KHeading:
			if b.Level == 1 {
				if h1 > 0 {
					add(b.Start, "second top-level heading, the first is on line %d", h1)
				} else {
					h1 = b.Start
				}
			}
			if level > 0 && b.Level > level+1 {
				add(b.Start, "heading jumps from level %d to %d", level, b.Level)
			}
			level = b.Level
			trail = append(trail[:min(b.Level-1, len(trail))], b.Text)
			key := strings.Join(trail, "\n")
			if first, dup := seen[key]; dup {
				add(b.Start, "same heading as line %d", first)
			} else {
				seen[key] = b.Start
			}
		case mdparse.KCode:
			if b.Unclosed {
				add(b.Start, "code fence is never closed")
			}
			continue
		case mdparse.KTable:
			for k, r := range b.Rows {
				if len(r) != len(b.Header) {
					add(b.Start+2+k, "row has %d cells, the header has %d%s", len(r), len(b.Header), pipeHint(len(r) > len(b.Header)))
				}
			}
		case mdparse.KParagraph, mdparse.KListItem:
			if n := len(strings.Fields(b.Text)); n > longParagraph {
				add(b.Start, "long paragraph, %d words", n)
			}
		}

		if b.Kind != mdparse.KFrontMatter && b.Kind != mdparse.KHTML {
			for k, l := range d.Source(b) {
				if m := reTodo.FindString(mdparse.PlainText(stripCode(l), d.Refs)); m != "" {
					add(b.Start+k, "%s left in the text", m)
				}
				if reNoAlt.MatchString(stripCode(l)) {
					add(b.Start+k, "image without alt text")
				}
			}
		}
		for _, text := range append([]string{b.Text}, cells(b)...) {
			for _, sp := range mdparse.ParseInline(text, d.Refs) {
				if sp.Style&mdparse.SHTML == 0 {
					continue
				}
				if m := reTagName.FindStringSubmatch(sp.Text); m != nil && !slices.Contains(shownTags, strings.ToLower(m[1])) {
					add(b.Start, "GitHub hides %s, it looks like an HTML tag", sp.Text)
				}
			}
		}

		for _, l := range d.BlockLinks(b) {
			t, ok := Resolve(path, l.URL)
			if !ok {
				continue
			}
			td := d
			if t.Path != "" {
				st := lookup(t.Path)
				if st == nil {
					add(linkLine(d, b, l.URL), "link to a missing file: %s", l.URL)
					continue
				}
				if t.Anchor == "" || st.IsDir() || !IsMarkdown(t.Path) {
					continue
				}
				if td = docs[t.Path]; td == nil {
					src, _ := os.ReadFile(t.Path)
					td = mdparse.Parse(string(src))
					docs[t.Path] = td
				}
			}
			if t.Anchor != "" && FindAnchor(td, t.Anchor) == 0 {
				add(linkLine(d, b, l.URL), "link to a missing heading: %s", l.URL)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Finding) int { return a.Line - b.Line })
	return slices.Compact(out)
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

// linkLine finds the line of a block that holds a link.
func linkLine(d *mdparse.Doc, b mdparse.Block, url string) int {
	for k, l := range d.Source(b) {
		if strings.Contains(l, url) {
			return b.Start + k
		}
	}
	return b.Start
}
