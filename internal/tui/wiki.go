package tui

import (
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"redline/internal/mdparse"
	"redline/internal/review"
)

func (m *model) followWiki(target string) cmd {
	page, heading, _ := strings.Cut(target, "#")
	anchor := mdparse.Slug(heading)
	if page == "" {
		return m.follow("#" + url.PathEscape(anchor))
	}
	if m.path == "" {
		m.say("Page links need a document path.")
		return nil
	}
	root, from := m.browseRoot(), filepath.Dir(m.path)
	return func() after {
		path := findPage(root, from, page)
		return func(m *model) cmd {
			if path == "" {
				m.say("There is no page called %s here.", page)
				return nil
			}
			link := (&url.URL{Path: path}).EscapedPath()
			if anchor != "" {
				link += "#" + url.PathEscape(anchor)
			}
			return m.follow(link)
		}
	}
}

func findPage(root, from, page string) string {
	wanted := pageKey(page)
	docs := review.Docs(root)
	matches := func(path string) bool {
		key := pageKey(path)
		return key == wanted || strings.HasSuffix(key, "/"+wanted)
	}
	for _, near := range []string{from + "/", ""} {
		i := slices.IndexFunc(docs, func(d review.DocInfo) bool { return strings.HasPrefix(d.Path, near) && matches(d.Path) })
		if i >= 0 {
			return docs[i].Path
		}
	}
	return ""
}

func pageKey(path string) string {
	key := strings.ToLower(path)
	if review.IsMarkdown(key) {
		key = strings.TrimSuffix(key, filepath.Ext(key))
	}
	return strings.ReplaceAll(key, " ", "-")
}
