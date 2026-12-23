package mdparse

import (
	"regexp"
	"strings"
	"sync"
)

type componentRole uint8

const (
	unknownRole componentRole = iota
	calloutRole
	foldRole
	titledRole
	groupRole
	drawingRole
	inlineRole
)

var (
	genericCallouts  = setOf("callout alert admonition aside banner")
	foldComponents   = setOf("accordion accordionitem expandable collapsible collapse details disclosure toggle spoiler dropdown")
	titledComponents = setOf("tab tabitem tabpanel tabscontent tabs.tab step steps.step card cards.card linkcard linkbutton update panel feature")
	groupComponents  = setOf(`tabs tabgroup codegroup codetabs codeblocktabs cardgroup cards cardgrid steps accordiongroup accordions columns column col
		row grid frame fragment filetree container layout wrapper section stack flex box tabslist center div suspense`)
	drawingComponents = setOf("mermaid blockmath math tex")
	inlineComponents  = setOf("image link kbd badge icon tooltip")
)

func (t *tag) role() (componentRole, string) {
	name := t.lowerName
	lastPart := name[strings.LastIndexByte(name, '.')+1:]
	switch {
	case genericCallouts[name]:
		if kind := strings.ToLower(t.attr("type", "variant", "kind", "intent", "severity", "status")); calloutNames[kind] {
			return calloutRole, kind
		}
		return calloutRole, "note"
	case calloutNames[name]:
		return calloutRole, name
	case foldComponents[lastPart]:
		return foldRole, "details"
	case titledComponents[name]:
		return titledRole, strings.TrimSuffix(lastPart, "item")
	case groupComponents[name]:
		return groupRole, name
	case drawingComponents[name]:
		return drawingRole, name
	case inlineComponents[name]:
		return inlineRole, name
	}
	return unknownRole, t.name
}

func (t *tag) componentTitle() string {
	title := t.attr("title", "label", "header", "heading", "summary", "question", "name", "value")
	if title == "true" || strings.HasPrefix(title, "{") {
		return ""
	}
	return escapeKeepingEntities(title)
}

func (r *htmlReader) readComponent(t *tag, source string) {
	role, name := t.role()
	insideASentence := role == unknownRole && r.text.Len() > 0
	if role == inlineRole || insideASentence {
		r.addText(source, r.line)
		return
	}
	extraLines := strings.Count(source, "\n")
	if role == drawingRole && r.placeDrawing(t, name, extraLines) {
		return
	}
	r.endText()
	if role == unknownRole && t.alone {
		r.place(Block{Kind: KExpr, Start: r.line, End: r.line + extraLines, Detail: &Detail{Label: t.name, Lang: "jsx", Code: strings.Split(source, "\n")}})
		return
	}
	box := &Box{Name: name, Title: t.componentTitle(), Attrs: t.attrs, URL: t.attr("href", "to", "link")}
	e := element{name: t.lowerName, needsTitle: true, container: &Cont{Kind: CBox, Box: box}}
	switch role {
	case calloutRole:
		e.container.Kind = CCallout
	case foldRole:
		e.container.Kind = CFold
		box.CanFold, box.Closed = true, !t.has("open") && !t.has("defaultOpen")
		if box.Title == "" {
			box.Title = "Details"
		}
	case titledRole:
		if box.Title == "" {
			box.Title = r.nextTabTitle()
		}
	case groupRole, drawingRole:
		e = element{name: t.lowerName, tabTitles: quotedTexts(t.attr("items"))}
	}
	r.openElement(e)
	if e.needsTitle {
		r.placeTitle(len(r.open)-1, extraLines)
	}
	if t.alone {
		r.closeElementsTo(len(r.open) - 1)
	}
}

func (r *htmlReader) nextTabTitle() string {
	for i := len(r.open) - 1; i >= 0; i-- {
		if tabs := &r.open[i]; len(tabs.tabTitles) > 0 {
			title := tabs.tabTitles[0]
			tabs.tabTitles = tabs.tabTitles[1:]
			return title
		}
	}
	return ""
}

var quotedText = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile("\"[^\"]*\"|'[^']*'|`[^`]*`") })

func quotedTexts(s string) []string {
	var texts []string
	for _, quoted := range quotedText().FindAllString(s, -1) {
		text, _ := unquote(quoted)
		texts = append(texts, escapeKeepingEntities(text))
	}
	return texts
}

func (r *htmlReader) placeDrawing(t *tag, name string, extraLines int) bool {
	source := t.attr("chart", "code", "math", "value")
	if source == "" {
		return false
	}
	source = strings.TrimSuffix(strings.TrimPrefix(source, "{"), "}")
	source = strings.Trim(strings.TrimPrefix(strings.TrimSpace(source), "String.raw"), "`\n")
	b := Block{Kind: KMath, Start: r.line, End: r.line + extraLines, Detail: &Detail{Lang: "math", Code: strings.Split(source, "\n")}}
	if name == "mermaid" {
		b.Kind, b.Lang = KCode, "mermaid"
	}
	r.endText()
	r.place(b)
	return true
}
