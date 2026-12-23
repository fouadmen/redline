package mdparse

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type specCase struct {
	N       int
	Section string
	MD      string
	HTML    string
}

func specCases(t testing.TB, file string) []specCase {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var cs []specCase
	if err := json.Unmarshal(b, &cs); err != nil {
		t.Fatal(err)
	}
	return cs
}

func beforeHTML(source string) *Doc {
	b := &Book{Lines: NewText(source), Refs: &Refs{Links: map[string]Ref{}, Notes: map[string]Note{}, Vars: map[string]string{}}}
	p := b.newParser(&pageStart{})
	for ; p.hasLine(p.lineIndex); p.lineIndex++ {
		p.readLine(p.source(p.lineIndex))
	}
	p.closeTo(0)
	return &Doc{b, p.blocks}
}

func asHTML(d *Doc) string {
	var b strings.Builder
	var open []Cont
	closeTo := func(n int) {
		for len(open) > n {
			b.WriteString(closeTag(open[len(open)-1]))
			open = open[:len(open)-1]
		}
	}
	for _, bl := range d.Blocks {
		if bl.Kind == KRefDef || bl.Kind == KHidden && len(bl.Path) == 0 {
			continue
		}
		same := 0
		for same < len(open) && same < len(bl.Path) && !bl.Path[same].First && sameCont(open[same], bl.Path[same]) {
			same++
		}
		closeTo(same)
		for _, c := range bl.Path[same:] {
			b.WriteString(openTag(c))
			open = append(open, c)
		}
		in := func(s string) string { return inlineHTML(merge(parseInline(s, d.Refs))) }
		switch bl.Kind {
		case KHeading:
			fmt.Fprintf(&b, "<h%d>%s</h%d>", bl.Level, in(bl.Text), bl.Level)
		case KCode:
			class := ""
			if bl.Lang != "" {
				class = ` class="language-` + html.EscapeString(bl.Lang) + `"`
			}
			fmt.Fprintf(&b, "<pre><code%s>%s</code></pre>", class, html.EscapeString(strings.Join(append(slices.Clone(bl.Code), ""), "\n")))
		case KTable:
			b.WriteString("<table><thead><tr>")
			cell := func(tag, s string, c int) {
				align := ""
				if c < len(bl.Align) && bl.Align[c] != AlignNone {
					align = ` align="` + []string{"", "left", "center", "right"}[bl.Align[c]] + `"`
				}
				fmt.Fprintf(&b, "<%s%s>%s</%s>", tag, align, in(s), tag)
			}
			for c, s := range bl.Header {
				cell("th", s, c)
			}
			b.WriteString("</tr></thead>")
			if len(bl.Rows) > 0 {
				b.WriteString("<tbody>")
				for _, r := range bl.Rows {
					b.WriteString("<tr>")
					for c := range bl.Header {
						s := ""
						if c < len(r) {
							s = r[c]
						}
						cell("td", s, c)
					}
					b.WriteString("</tr>")
				}
				b.WriteString("</tbody>")
			}
			b.WriteString("</table>")
		case KRule:
			b.WriteString("<hr />")
		case KHTML:
			b.WriteString(strings.Join(bl.Code, "\n") + "\n")
		default:
			if bl.Text != "" || len(bl.Path) == 0 {
				b.WriteString("<p>" + in(bl.Text) + "</p>\n")
			}
		}
	}
	closeTo(0)
	return b.String()
}

func sameCont(a, b Cont) bool {
	return a.ID == b.ID
}

func openTag(c Cont) string {
	if c.Kind != CItem {
		return "<blockquote>"
	}
	task := ""
	if c.Task > 0 {
		task = `<input type="checkbox" disabled="" />`
		if c.Task == 2 {
			task = `<input type="checkbox" checked="" disabled="" />`
		}
	}
	if isDigit(c.Marker[0]) {
		start := strings.TrimLeft(c.Marker[:len(c.Marker)-1], "0")
		if start == "1" {
			return "<ol><li>" + task
		}
		if start == "" {
			start = "0"
		}
		return `<ol start="` + start + `"><li>` + task
	}
	return "<ul><li>" + task
}

func closeTag(c Cont) string {
	switch {
	case c.Kind != CItem:
		return "</blockquote>"
	case isDigit(c.Marker[0]):
		return "</li></ol>"
	}
	return "</li></ul>"
}

func inlineHTML(spans []Span) string {
	var b strings.Builder
	for _, s := range spans {
		if s.Style&SBreak != 0 {
			b.WriteString("<br />\n")
			continue
		}
		if s.Style&SHTML != 0 {
			b.WriteString(s.Text)
			continue
		}
		var tags []string
		if s.Style&SLink != 0 {
			title := ""
			if s.Title != "" && s.Style&SImage == 0 {
				title = ` title="` + html.EscapeString(s.Title) + `"`
			}
			b.WriteString(`<a href="` + html.EscapeString(s.URL) + `"` + title + `>`)
		}
		for _, m := range []struct {
			s Style
			t string
		}{{SItalic, "em"}, {SBold, "strong"}, {SStrike, "del"}, {SCode, "code"}} {
			if s.Style&m.s != 0 {
				b.WriteString("<" + m.t + ">")
				tags = append(tags, m.t)
			}
		}
		if s.Style&SImage != 0 {
			title := ""
			if s.Title != "" {
				title = ` title="` + html.EscapeString(s.Title) + `"`
			}
			src := s.URL
			if s.Src != "" {
				src = s.Src
			}
			b.WriteString(`<img src="` + html.EscapeString(src) + `" alt="` + html.EscapeString(s.Text) + `"` + title + ` />`)
		} else {
			b.WriteString(html.EscapeString(s.Text))
		}
		slices.Reverse(tags)
		for _, t := range tags {
			b.WriteString("</" + t + ">")
		}
		if s.Style&SLink != 0 {
			b.WriteString("</a>")
		}
	}
	return b.String()
}

var (
	reSpecTag   = regexp.MustCompile(`(?s)<!--.*?-->|</?[a-zA-Z][^<>]*>|[^<]+|<`)
	reSpecInner = regexp.MustCompile(`(?:href|src)="([^"]*)"`)
	reJoinList  = regexp.MustCompile(`</(?:ul|ol)>\s*<(?:ul|ol)(?: start="\d+")?>|</blockquote>\s*<blockquote>`)
	reGap       = regexp.MustCompile(`\s+`)
	reNoPara    = regexp.MustCompile(`¶(\s*(?:</|<(?:ul|ol|li|blockquote|h\d|pre|hr|table|div)\b|$))`)
)

func canon(s string) string {
	s = strings.NewReplacer(`<input disabled="" type="checkbox">`, `<input type="checkbox" disabled="" />`,
		`<input checked="" disabled="" type="checkbox">`, `<input type="checkbox" checked="" disabled="" />`).Replace(s)
	s = regexp.MustCompile(`</?p>`).ReplaceAllStringFunc(s, func(t string) string {
		if t == "<p>" {
			return ""
		}
		return "¶"
	})
	s = reNoPara.ReplaceAllString(s, "$1")
	for {
		next := reJoinList.ReplaceAllString(s, "")
		if next == s {
			break
		}
		s = next
	}
	var b strings.Builder
	depth := map[string]int{}
	link := ""
	pre := false
	last := ""
	for _, tok := range reSpecTag.FindAllString(s, -1) {
		switch name := strings.Trim(tok, "</>"); {
		case name == "em" || name == "strong" || name == "del":
			if tok[1] == '/' {
				depth[name]--
			} else {
				depth[name]++
			}
		case strings.HasPrefix(tok, "<a href=") || tok == "</a>" && link != "":
			link = ""
			if tok != "</a>" {
				link = unescapeURL(tok)
			}
		case tok[0] == '<' && len(tok) > 1:
			if strings.HasPrefix(tok, "<pre") {
				pre = true
			} else if strings.HasPrefix(tok, "</pre") {
				pre = false
			}
			mark := ""
			if strings.HasPrefix(tok, "<img") {
				mark = runMark(depth, link)
			}
			b.WriteString(mark + unescapeURL(tok))
			last = "tag"
		default:
			text := html.UnescapeString(tok)
			if !pre {
				text = reGap.ReplaceAllString(text, " ")
			}
			if strings.TrimSpace(text) == "" && !pre {
				b.WriteString(" ")
				continue
			}
			if mark := runMark(depth, link); mark != last {
				b.WriteString(mark)
				last = mark
			}
			b.WriteString(text)
		}
	}
	out := b.String()
	if !strings.Contains(out, "<pre") {
		out = reGap.ReplaceAllString(out, " ")
	}
	out = regexp.MustCompile(`\s*(</?(?:ul|ol|li|blockquote|h\d|pre|hr|table|thead|tbody|tr|t[dh]|br)\b[^>]*>)\s*`).ReplaceAllString(out, "$1")
	out = regexp.MustCompile(`(\{[^{}]*\}|<[^{}<>]*>) +`).ReplaceAllString(out, "$1")
	return strings.TrimSpace(out)
}

func runMark(depth map[string]int, link string) string {
	m := ""
	for _, k := range []string{"em", "strong", "del"} {
		if depth[k] > 0 {
			m += k + "|"
		}
	}
	return "{" + m + link + "}"
}

func unescapeURL(tag string) string {
	return reSpecInner.ReplaceAllStringFunc(strings.ReplaceAll(tag, "&quot;", "&#34;"), func(s string) string {
		u, err := url.PathUnescape(html.UnescapeString(s))
		if err != nil {
			return html.UnescapeString(s)
		}
		return u
	})
}

var specDifferences = map[string]string{
	"commonmark 218": "an empty quote around a definition shows nothing",
	"commonmark 548": "[[Page]] is a link to a page",
	"commonmark 590": "[[Page]] is a link to a page",
	"commonmark 602": "a bare address is a link, as on GitHub",
	"commonmark 608": "a bare address is a link, as on GitHub",
	"commonmark 611": "a bare address is a link, as on GitHub",
	"commonmark 612": "a bare address is a link, as on GitHub",
	"gfm 24":         "tags GitHub removes stay readable",
	"gfm 44":         "the suite ignores the result",
	"gfm 46":         "tags GitHub removes stay readable",
	"gfm 47":         "footnotes stay where they are written",
	"gfm 48":         "footnotes stay where they are written",
	"gfm 49":         "footnotes stay where they are written",
}

func TestSpec(t *testing.T) {
	for _, file := range []string{"commonmark", "gfm"} {
		for _, c := range specCases(t, "testdata/"+file+".json") {
			name := fmt.Sprintf("%s %d", file, c.N)
			got, want := canon(asHTML(beforeHTML(c.MD))), canon(ExpandTabs(c.HTML))
			if strings.Contains(c.HTML, "<pre>") {
				squeeze := func(s string) string { return reGap.ReplaceAllString(s, " ") }
				if strings.Contains(c.MD, "\t") {
					got, want = squeeze(got), squeeze(want)
				}
			}
			why, differs := specDifferences[name]
			switch {
			case got == want && differs:
				t.Errorf("%s now matches the spec, but is listed as different: %s", name, why)
			case got != want && !differs:
				t.Errorf("%s, %s\n--- source\n%s\n--- got\n%s\n--- want\n%s", name, c.Section, c.MD, got, want)
			}
		}
	}
}
