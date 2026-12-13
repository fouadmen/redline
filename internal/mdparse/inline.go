package mdparse

import (
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Style flags for inline spans.
type Style uint16

const (
	SBold Style = 1 << iota
	SItalic
	SCode
	SStrike
	SLink
	SImage
	SHTML
	SBreak // a hard line break; Text is empty
	SFootnote
)

// Span is a run of inline text with one style.
type Span struct {
	Text  string
	Style Style
	URL   string
}

// Link is a link found in inline text.
type Link struct {
	Text  string
	URL   string
	Image bool
}

const htmlTag = `(?:</?[a-zA-Z][a-zA-Z0-9-]*(?:\s+[a-zA-Z_:][\w.:-]*(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"'=<>` + "`" + `]+))?)*\s*/?>)`

var (
	reTag     = regexp.MustCompile(`^(?:` + htmlTag + `|(?s:<!--.*?-->)|<![a-zA-Z][^>]*>)`)
	reBareURL = regexp.MustCompile(`^https?://[^\s<]+`)
	reEntity  = regexp.MustCompile(`^&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[a-zA-Z][a-zA-Z0-9]{1,31});`)
)

// bareURL returns the URL at the start of s, without the punctuation that
// ends the sentence around it.
func bareURL(s string) string {
	u := reBareURL.FindString(s)
	for u != "" {
		last := u[len(u)-1]
		if strings.IndexByte("?!.,:;*_~'\"|]", last) < 0 && !(last == ')' && strings.Count(u, ")") > strings.Count(u, "(")) {
			break
		}
		u = u[:len(u)-1]
	}
	if len(u) <= len("https://") {
		return ""
	}
	return u
}

// ParseInline parses inline Markdown into styled spans.
func ParseInline(s string, refs map[string]string) []Span {
	var out []Span
	parseInline(s, 0, "", refs, &out)
	return merge(out)
}

func merge(in []Span) []Span {
	var out []Span
	for _, s := range in {
		if s.Text == "" && s.Style&SBreak == 0 {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Style == s.Style && out[n-1].URL == s.URL && s.Style&SBreak == 0 {
			out[n-1].Text += s.Text
			continue
		}
		out = append(out, s)
	}
	return out
}

func isPunct(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

// delim is a run of *, _ or ~ that may open or close emphasis.
type delim struct {
	span        int // index of the run's span
	ch          byte
	n, orig     int // characters left, and at the start
	open, close bool
}

// newDelim applies CommonMark's flanking rules to the run s[i:i+n].
func newDelim(s string, i, n, span int) delim {
	prev, next := ' ', ' '
	if i > 0 {
		prev, _ = utf8.DecodeLastRuneInString(s[:i])
	}
	if i+n < len(s) {
		next, _ = utf8.DecodeRuneInString(s[i+n:])
	}
	left := !unicode.IsSpace(next) && (!isPunct(next) || unicode.IsSpace(prev) || isPunct(prev))
	right := !unicode.IsSpace(prev) && (!isPunct(prev) || unicode.IsSpace(next) || isPunct(next))
	d := delim{span: span, ch: s[i], n: n, orig: n, open: left, close: right}
	if d.ch == '_' {
		d.open = left && (!right || isPunct(prev))
		d.close = right && (!left || isPunct(next))
	}
	return d
}

// emphasize pairs up delimiter runs and styles the spans between them. This is
// CommonMark's "process emphasis".
func emphasize(out []Span, ds []delim) {
	for c := range ds {
		for ds[c].close && ds[c].n > 0 {
			o := c - 1
			for ; o >= 0; o-- {
				a, b := ds[o], ds[c]
				if a.ch != b.ch || !a.open || a.n == 0 {
					continue
				}
				if a.ch == '~' && a.n != b.n {
					continue
				}
				if a.ch != '~' && (a.close || b.open) && (a.orig+b.orig)%3 == 0 && (a.orig%3 != 0 || b.orig%3 != 0) {
					continue
				}
				break
			}
			if o < 0 {
				break
			}
			use, style := 1, SItalic
			if ds[c].ch == '~' {
				use, style = ds[c].n, SStrike
			} else if ds[o].n >= 2 && ds[c].n >= 2 {
				use, style = 2, SBold
			}
			for k := ds[o].span + 1; k < ds[c].span; k++ {
				out[k].Style |= style
			}
			for k := o + 1; k < c; k++ { // runs in between can no longer pair up
				ds[k].open, ds[k].close = false, false
			}
			for _, k := range []int{o, c} {
				ds[k].n -= use
				out[ds[k].span].Text = out[ds[k].span].Text[use:]
			}
		}
	}
}

func parseInline(s string, style Style, url string, refs map[string]string, res *[]Span) {
	var out []Span
	var delims []delim
	var buf strings.Builder
	emit := func(spans ...Span) {
		if buf.Len() > 0 {
			out = append(out, Span{Text: buf.String(), Style: style, URL: url})
			buf.Reset()
		}
		out = append(out, spans...)
	}
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && s[i+1] < utf8.RuneSelf && isPunct(rune(s[i+1])):
			buf.WriteByte(s[i+1])
			i += 2
			continue

		case c == '`':
			n := countRun(s, i, '`')
			if end := findRun(s, i+n, '`', n); end >= 0 {
				code := strings.ReplaceAll(strings.ReplaceAll(s[i+n:end], "  \n", " "), "\n", " ")
				if len(code) >= 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.TrimSpace(code) != "" {
					code = code[1 : len(code)-1]
				}
				emit(Span{Text: code, Style: style | SCode, URL: url})
				i = end + n
				continue
			}
			buf.WriteString(s[i : i+n])
			i += n
			continue

		case c == '!' && i+1 < len(s) && s[i+1] == '[':
			if text, target, n, ok := parseLink(s[i+1:], refs); ok {
				alt := PlainText(text, refs)
				if alt == "" {
					alt = "image"
				}
				emit(Span{Text: alt, Style: style | SImage, URL: target})
				i += 1 + n
				continue
			}

		case c == '[':
			// Footnote reference [^1].
			if i+1 < len(s) && s[i+1] == '^' {
				if end := strings.IndexByte(s[i:], ']'); end > 2 {
					emit(Span{Text: s[i : i+end+1], Style: style | SFootnote})
					i += end + 1
					continue
				}
			}
			if text, target, n, ok := parseLink(s[i:], refs); ok && style&SLink == 0 {
				emit()
				parseInline(text, style|SLink, target, refs, &out)
				i += n
				continue
			}

		case c == '&':
			if m := reEntity.FindString(s[i:]); m != "" {
				buf.WriteString(html.UnescapeString(m))
				i += len(m)
				continue
			}

		case c == '<':
			if end := strings.IndexByte(s[i:], '>'); end > 1 {
				inner := s[i+1 : i+end]
				sp := Span{Text: inner, Style: style | SLink, URL: inner}
				switch {
				case strings.HasPrefix(inner, "http://"), strings.HasPrefix(inner, "https://"), strings.HasPrefix(inner, "mailto:"):
				case strings.Contains(inner, "@") && !strings.ContainsAny(inner, " /"):
					sp.URL = "mailto:" + inner
				case inner == "br", inner == "br/", inner == "br /":
					sp = Span{Style: SBreak}
				default:
					// Text such as "<file, line>" is not a tag, so it stays visible.
					sp = Span{Text: reTag.FindString(s[i:]), Style: style | SHTML}
					end = len(sp.Text) - 1
				}
				if end >= 0 {
					emit(sp)
					i += end + 1
					continue
				}
			}

		case c == 'h' && style&SLink == 0 && (i == 0 || !isAlnum(s[i-1])):
			if u := bareURL(s[i:]); u != "" {
				emit(Span{Text: u, Style: style | SLink, URL: u})
				i += len(u)
				continue
			}

		case c == '*' || c == '_' || c == '~':
			n := countRun(s, i, c)
			if c != '~' || n <= 2 {
				emit()
				delims = append(delims, newDelim(s, i, n, len(out)))
			}
			emit(Span{Text: s[i : i+n], Style: style, URL: url})
			i += n
			continue

		case strings.HasPrefix(s[i:], "  \n"):
			emit(Span{Style: SBreak})
			i += 3
			continue

		case c == '\n':
			buf.WriteByte(' ')
			i++
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		buf.WriteString(s[i : i+size])
		i += size
	}
	emit()
	emphasize(out, delims)
	*res = append(*res, out...)
}

func isAlpha(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
func isAlnum(c byte) bool { return isAlpha(c) || (c >= '0' && c <= '9') }

func countRun(s string, i int, c byte) int {
	n := 0
	for i+n < len(s) && s[i+n] == c {
		n++
	}
	return n
}

// findRun finds a run of exactly n copies of c at or after i.
func findRun(s string, i int, c byte, n int) int {
	for i < len(s) {
		if s[i] == c {
			m := countRun(s, i, c)
			if m == n {
				return i
			}
			i += m
			continue
		}
		i++
	}
	return -1
}

// parseLink parses "[text](url)", "[text][ref]", "[text][]" or "[ref]" at the
// start of s. It returns the link text, target, and bytes consumed.
func parseLink(s string, refs map[string]string) (text, target string, n int, ok bool) {
	if len(s) == 0 || s[0] != '[' {
		return
	}
	depth := 0
	end := -1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '`':
			if e := strings.IndexByte(s[i+1:], '`'); e >= 0 {
				i += e + 1
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return
	}
	text = s[1:end]
	rest := s[end+1:]
	if strings.HasPrefix(rest, "(") {
		// Find the matching paren.
		pd := 0
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case '\\':
				i++
			case '(':
				pd++
			case ')':
				pd--
				if pd == 0 {
					inner := strings.TrimSpace(rest[1:i])
					target = inner
					if strings.HasPrefix(inner, "<") {
						if e := strings.IndexByte(inner, '>'); e > 0 {
							target = inner[1:e]
						}
					} else if f := strings.Fields(inner); len(f) > 0 {
						target = f[0]
					} else {
						target = ""
					}
					return text, target, end + 1 + i + 1, true
				}
			}
		}
		return "", "", 0, false
	}
	if strings.HasPrefix(rest, "[") {
		if e := strings.IndexByte(rest, ']'); e >= 0 {
			label := strings.ToLower(strings.TrimSpace(rest[1:e]))
			if label == "" {
				label = strings.ToLower(strings.TrimSpace(text))
			}
			if u, found := refs[label]; found {
				return text, u, end + 1 + e + 1, true
			}
			return "", "", 0, false
		}
	}
	if u, found := refs[strings.ToLower(strings.TrimSpace(text))]; found {
		return text, u, end + 1, true
	}
	return "", "", 0, false
}

// PlainText strips inline Markdown, leaving readable text.
func PlainText(s string, refs map[string]string) string {
	var b strings.Builder
	for _, sp := range ParseInline(s, refs) {
		if sp.Style&SBreak != 0 {
			b.WriteByte(' ')
			continue
		}
		if sp.Style&SHTML != 0 {
			continue
		}
		b.WriteString(sp.Text)
	}
	return strings.TrimSpace(b.String())
}

// Links returns every link and image in inline Markdown.
func Links(s string, refs map[string]string) []Link {
	var out []Link
	spans := ParseInline(s, refs)
	for k := 0; k < len(spans); k++ {
		sp := spans[k]
		if sp.URL == "" {
			continue
		}
		text := sp.Text
		// Join consecutive spans of the same link (e.g. partly bold text).
		for k+1 < len(spans) && spans[k+1].URL == sp.URL && spans[k+1].Style&SImage == sp.Style&SImage {
			k++
			text += spans[k].Text
		}
		out = append(out, Link{Text: text, URL: sp.URL, Image: sp.Style&SImage != 0})
	}
	return out
}

// BlockLinks returns the links in a block, including links in table cells.
func (d *Doc) BlockLinks(b Block) []Link {
	switch b.Kind {
	case KHeading, KParagraph, KListItem:
		return Links(b.Text, d.Refs)
	case KTable:
		var out []Link
		for _, c := range b.Header {
			out = append(out, Links(c, d.Refs)...)
		}
		for _, r := range b.Rows {
			for _, c := range r {
				out = append(out, Links(c, d.Refs)...)
			}
		}
		return out
	case KRefDef:
		return []Link{{Text: b.Label, URL: b.URL}}
	}
	return nil
}
