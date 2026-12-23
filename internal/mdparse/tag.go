package mdparse

import (
	"slices"
	"strconv"
	"strings"
)

type tag struct {
	name      string
	lowerName string
	closes    bool
	alone     bool
	attrs     []Attr
}

func firstAttr(attrs []Attr, names []string) string {
	for _, name := range names {
		for _, a := range attrs {
			if strings.EqualFold(a.Name, name) {
				return a.Value
			}
		}
	}
	return ""
}

func (t *tag) attr(names ...string) string { return firstAttr(t.attrs, names) }
func (b *Box) attr(names ...string) string { return firstAttr(b.Attrs, names) }

func (t *tag) has(name string) bool {
	return slices.ContainsFunc(t.attrs, func(a Attr) bool { return strings.EqualFold(a.Name, name) })
}

func (t *tag) isComponent() bool {
	if t.name == "" {
		return false
	}
	startsUpper, allUpper := t.name[0] >= 'A' && t.name[0] <= 'Z', t.name == strings.ToUpper(t.name)
	return startsUpper && !allUpper || strings.IndexByte(t.name, '.') >= 0
}

func readTag(source string, refs *Refs) tag {
	t := tag{alone: strings.HasSuffix(source, "/>")}
	i := 1
	if source[i] == '/' {
		t.closes = true
		i++
	}
	end := nameEnd(source, i, true)
	t.name = source[i:end]
	t.lowerName = strings.ToLower(t.name)
	last := len(source) - 1
	for i = skipSpace(source, end); i < last && source[i] != '/' && source[i] != '>'; i = skipSpace(source, i) {
		var a Attr
		a, i = readAttribute(source, i, refs)
		t.attrs = append(t.attrs, a)
	}
	return t
}

func readAttribute(source string, i int, refs *Refs) (Attr, int) {
	last := len(source) - 1
	if source[i] == '{' {
		end := max(scanBraces(source, i), i+1)
		return Attr{Name: source[i:end]}, end
	}
	from := i
	for i < last && !isSpace(source[i]) && (i == from || strings.IndexByte("=/>", source[i]) < 0) {
		i++
	}
	a := Attr{Name: source[from:i], Value: "true"}
	equals := skipSpace(source, i)
	if equals >= last || source[equals] != '=' {
		return a, i
	}
	i = skipSpace(source, equals+1)
	a.Value, i = readAttributeValue(source, i, refs)
	return a, i
}

func readAttributeValue(source string, i int, refs *Refs) (string, int) {
	last := len(source) - 1
	if i >= last {
		return "", last
	}
	if quote := source[i]; quote == '"' || quote == '\'' {
		width := strings.IndexByte(source[i+1:], quote)
		if width < 0 {
			return "", last
		}
		end := i + 1 + width
		return unescape(source[i+1 : end]), end + 1
	}
	if source[i] == '{' {
		if end := scanBraces(source, i); end > 0 {
			if value, known := refs.valueOf(source[i+1 : end-1]); known {
				return value, end
			}
			return source[i:end], end
		}
	}
	from := i
	for i < last && !isSpace(source[i]) && source[i] != '>' {
		i++
	}
	return unescape(source[from:i]), i
}

var tagStyles = map[string]Style{
	"b": SBold, "strong": SBold, "i": SItalic, "em": SItalic, "cite": SItalic, "dfn": SItalic, "var": SItalic,
	"code": SCode, "tt": SCode, "samp": SCode, "s": SStrike, "strike": SStrike, "del": SStrike, "u": SUnder, "ins": SUnder,
	"mark": SMark, "sub": SSub, "sup": SSup, "kbd": SKey, "small": SSmall,
}

var tagsWithoutLook = setOf(`span font big abbr acronym time data bdo bdi label output ruby rb rtc picture source wbr track
	button select option optgroup textarea input fieldset legend nobr center p div tooltip hovercard fragment meter progress map area slot
	a q rt rp`)

func (t *tag) isKnownInline() bool {
	return tagStyles[t.lowerName] != 0 || tagsWithoutLook[t.lowerName] || t.lowerName == "link" && t.isComponent()
}

func applyInlineTags(spans []Span, refs *Refs) []Span {
	for i := range spans {
		if sp := &spans[i]; sp.Style&SHTML != 0 && sp.Text != "" {
			applyInlineTag(spans, i, refs)
		}
	}
	return spans
}

func applyInlineTag(spans []Span, i int, refs *Refs) {
	sp := &spans[i]
	isTag := len(sp.Text) > 2 && sp.Text[1] != '!' && sp.Text[1] != '?'
	if !isTag {
		sp.Text = ""
		return
	}
	t := readTag(sp.Text, refs)
	switch {
	case t.lowerName == "br":
		sp.Text, sp.Style = "", SBreak
	case t.lowerName == "img" || t.lowerName == "image" && t.isComponent():
		sp.becomeImage(&t)
	case t.lowerName == "input" && t.attr("type") == "checkbox":
		sp.become("☐", 0)
		if t.has("checked") {
			sp.Text = "☑"
		}
	case t.isKnownInline():
		sp.Text = ""
		if end := closingTag(spans, i, t.lowerName); !t.closes && end > 0 {
			styleBetweenTags(spans, i, end, &t)
		}
	case t.isComponent() && refs.MDX:
		sp.becomeComponent(&t)
	}
}

func (sp *Span) become(text string, style Style) {
	sp.Text, sp.Style = text, sp.Style&^SHTML|style
}

func (sp *Span) becomeImage(t *tag) {
	sp.become(t.attr("alt"), SImage)
	sp.Src, sp.Title = t.attr("src"), t.attr("title")
	sp.Width, _ = strconv.Atoi(strings.TrimSuffix(t.attr("width"), "px"))
	if sp.URL == "" {
		sp.URL = sp.Src
	}
}

func (sp *Span) becomeComponent(t *tag) {
	label := t.attr("text", "label", "title", "name")
	switch {
	case !t.alone:
		sp.Text = ""
	case label != "" && label != "true":
		sp.become(label, SKey)
	default:
		sp.become(sp.Text, SExpr)
	}
}

func styleBetweenTags(spans []Span, start, end int, t *tag) {
	address := ""
	switch t.lowerName {
	case "a", "link":
		address = t.attr("href", "to")
	case "q":
		spans[start].become("“", 0)
		spans[end].become("”", 0)
	case "rt":
		spans[start].become(" (", 0)
		spans[end].become(")", 0)
	case "rp":
		for i := start + 1; i < end; i++ {
			spans[i].Text = ""
		}
	}
	for i := start + 1; i < end; i++ {
		sp := &spans[i]
		sp.Style |= tagStyles[t.lowerName]
		if address != "" && sp.Style&(SHTML|SFootnote) == 0 {
			sp.Style |= SLink
			sp.URL = address
		}
	}
}

func closingTag(spans []Span, start int, name string) int {
	depth := 0
	for i := start + 1; i < len(spans); i++ {
		source := spans[i].Text
		if spans[i].Style&SHTML == 0 || len(source) < 3 || strings.HasSuffix(source, "/>") {
			continue
		}
		closes := source[1] == '/'
		nameStart := 1
		if closes {
			nameStart = 2
		}
		if !strings.EqualFold(source[nameStart:nameEnd(source, nameStart, true)], name) {
			continue
		}
		if !closes {
			depth++
		} else if depth--; depth < 0 {
			return i
		}
	}
	return -1
}
