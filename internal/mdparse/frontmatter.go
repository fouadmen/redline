package mdparse

import (
	"regexp"
	"strings"
	"sync"
)

var (
	yamlKey = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[\w"'-][^:]*:(\s|$)`) })
	tomlKey = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[\w"'.-]+\s*=|^\[`) })
)

func (p *parser) readFrontMatter() (nextLine int) {
	if len(p.doc.Lines) == 0 {
		return 0
	}
	fence := strings.TrimRight(p.source(0), " ")
	var lang string
	var key func() *regexp.Regexp
	switch fence {
	case "---":
		lang, key = "yaml", yamlKey
	case "+++":
		lang, key = "toml", tomlKey
	default:
		return 0
	}
	var code []string
	hasKey := false
	for i := 1; i < len(p.doc.Lines); i++ {
		line := strings.TrimRight(p.source(i), " ")
		if line == fence || line == "..." && fence == "---" {
			if !hasKey {
				return 0
			}
			p.doc.addBlock(Block{Kind: KFrontMatter, Start: 1, End: i + 1, Detail: &Detail{Code: code, Lang: lang}})
			p.keepFrontMatterValues(code)
			return i + 1
		}
		hasKey = hasKey || key().MatchString(line)
		code = append(code, line)
	}
	return 0
}

func (p *parser) keepFrontMatterValues(code []string) {
	if !p.mdx {
		return
	}
	for _, line := range code {
		key, value, ok := strings.Cut(line, ":")
		if !ok || key == "" || key[0] == ' ' || key[0] == '#' {
			continue
		}
		value = strings.TrimSpace(value)
		if unquoted, quoted := unquote(value); quoted {
			value = unquoted
		} else if value == "" || strings.IndexByte("[{|>&*!", value[0]) >= 0 {
			continue
		}
		for _, object := range []string{"frontmatter.", "frontMatter.", "props.frontmatter."} {
			p.doc.Refs.Vars[object+strings.TrimSpace(key)] = value
		}
	}
}

func unquote(s string) (string, bool) {
	if n := len(s); n > 1 && strings.IndexByte("\"'`", s[0]) >= 0 && s[n-1] == s[0] {
		return s[1 : n-1], true
	}
	return s, false
}
