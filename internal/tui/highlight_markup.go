package tui

import "strings"

const (
	vueTemplate = 1 << iota
	svelteTemplate
)

const (
	tagJSX = 1 << iota
	tagClosing
	tagAfterEquals
	tagNamesLanguage
	tagScript
	tagStyle
)

func (x *lexer) markup(f *frame) {
	for size := x.size; x.i < len(x.src) && x.size == size; {
		switch c := x.at(0); {
		case x.has("<!--"):
			x.openComment(4, "-->", false)
		case x.has("<![CDATA["):
			x.push(frame{kind: inComment, closer: "]]>", ink: inkString})
			x.paint(len("<![CDATA["), inkPunct)
		case x.has("<?php"), x.has("<?="):
			x.paint(2, inkKeyword)
			x.paintName(inkKeyword, "")
			x.push(frame{kind: inCode, lang: langPHP, closer: "?>"})
		case c == '<' && (letter(x.at(1)) || x.at(1) == '/' || x.at(1) == '!' || x.at(1) == '?'):
			x.openTag(frame{kind: inTag, lang: langJavaScript})
		case c == '&':
			x.entity()
		case c == '{' && x.at(1) == '{' && f.has(vueTemplate):
			x.paint(2, inkPunct)
			x.push(frame{kind: inCode, lang: langJavaScript, closer: "}}"})
		case c == '{' && f.has(svelteTemplate):
			x.svelteBlock()
		default:
			x.paintUpTo(inkText, "<&{")
		}
	}
}

func (x *lexer) svelteBlock() {
	x.paint(1, inkPunct)
	if strings.IndexByte("#:/@", x.at(0)) >= 0 && letter(x.at(1)) {
		x.paint(1, inkKeyword)
		x.paintName(inkKeyword, "")
	}
	x.push(frame{kind: inCode, lang: langJavaScript, closer: "}"})
}

func (x *lexer) entity() {
	end := x.i + 1
	if end < len(x.src) && x.src[end] == '#' {
		end++
	}
	end = nameEnd(x.src, end, "")
	if end >= len(x.src) || x.src[end] != ';' || end == x.i+1 {
		x.paint(1, inkText)
		return
	}
	x.paintTo(end+1, inkEscape)
}

func (x *lexer) openTag(f frame) {
	opener := 1
	switch x.at(1) {
	case '/':
		opener = 2
		f.set(tagClosing, true)
	case '!', '?':
		opener = 2
	}
	x.paint(opener, inkPunct)
	end := nameEnd(x.src, x.i, "-.:")
	name := x.src[x.i:end]
	k := inkKeyword
	if f.has(tagJSX) && looksLikeType(name) {
		k = inkType
	}
	x.paintTo(end, k)
	switch {
	case f.has(tagJSX):
	case strings.EqualFold(name, "script"):
		f.set(tagScript, true)
		f.lang = langJavaScript
	case strings.EqualFold(name, "style"):
		f.set(tagStyle, true)
		f.lang = langCSS
	}
	x.push(f)
}

func (x *lexer) tag(f *frame) {
	switch c := x.at(0); {
	case c == ' ' || c == '\t':
		x.i++
	case x.has("/>"):
		x.paint(2, inkPunct)
		x.pop()
	case c == '>':
		x.paint(1, inkPunct)
		x.closeTag(*f)
	case c == '"' || c == '\'':
		x.attributeString(f)
	case c == '{':
		x.paint(1, inkPunct)
		f.set(tagAfterEquals, false)
		lang := f.lang
		if !f.has(tagJSX) {
			lang = langJavaScript
		}
		x.push(frame{kind: inCode, lang: lang, closer: "}"})
	case f.has(tagJSX) && x.has("/*"):
		x.openComment(2, "*/", false)
	case f.has(tagJSX) && x.has("//"):
		x.paintRest(inkComment)
	case c == '=':
		f.set(tagAfterEquals, true)
		x.paint(1, inkPunct)
	case f.has(tagAfterEquals):
		f.set(tagAfterEquals, false)
		x.paintUpTo(inkString, " \t>")
	case isNameStart(c) || strings.IndexByte("@:#*[(", c) >= 0:
		x.attributeName(f)
	default:
		x.paint(1, inkPunct)
	}
}

func (x *lexer) attributeName(f *frame) {
	end := x.i + 1
	for end < len(x.src) && strings.IndexByte(" \t=>/\"'{", x.src[end]) < 0 {
		end++
	}
	name := x.src[x.i:end]
	f.set(tagNamesLanguage, strings.EqualFold(name, "lang") || strings.EqualFold(name, "type"))
	x.paintTo(end, inkProperty)
}

func (x *lexer) attributeString(f *frame) {
	closer := x.src[x.i : x.i+1]
	if f.has(tagNamesLanguage) {
		value, _, _ := strings.Cut(x.src[x.i+1:], closer)
		f.lang = embeddedLang(f, value)
	}
	f.set(tagAfterEquals|tagNamesLanguage, false)
	flags := uint16(multiline)
	if f.has(tagJSX) {
		flags |= backslashEscapes
	}
	x.openString(1, closer, flags, langNone)
}

func embeddedLang(f *frame, value string) lang {
	value = strings.ToLower(value)
	switch {
	case f.has(tagStyle) && (value == "scss" || value == "sass" || value == "less"):
		return langSCSS
	case !f.has(tagScript):
		return f.lang
	case strings.Contains(value, "json"):
		return langJSON
	case value == "tsx":
		return langTSX
	case value == "ts" || strings.Contains(value, "typescript"):
		return langTypeScript
	}
	return f.lang
}

func embeddedFrame(l lang) frame {
	switch l {
	case langCSS, langSCSS:
		return frame{kind: inCSS, lang: l}
	case langJSON:
		return frame{kind: inJSON}
	}
	return frame{kind: inCode, lang: l}
}

func (x *lexer) closeTag(tag frame) {
	x.pop()
	switch top := x.top(); {
	case tag.has(tagJSX) && tag.has(tagClosing):
		if top.kind != inJSXText {
			return
		}
		if top.depth == 0 {
			x.pop()
			return
		}
		top.depth--
	case tag.has(tagJSX) && top.kind == inJSXText:
		top.deeper()
	case tag.has(tagJSX):
		x.push(frame{kind: inJSXText, lang: tag.lang})
	case tag.has(tagClosing):
	case tag.has(tagScript):
		x.enterEmbedded(embeddedFrame(tag.lang), "</script")
	case tag.has(tagStyle):
		x.enterEmbedded(embeddedFrame(tag.lang), "</style")
	}
}

func (x *lexer) jsxText(f *frame) {
	switch c := x.at(0); {
	case c == '{':
		x.paint(1, inkPunct)
		x.push(frame{kind: inCode, lang: f.lang, closer: "}"})
	case c == '<' && (isNameStart(x.at(1)) || x.at(1) == '/' || x.at(1) == '>'):
		x.openTag(frame{kind: inTag, flags: tagJSX, lang: f.lang})
	case c == '&':
		x.entity()
	default:
		x.paintUpTo(inkText, "{<&")
	}
}
