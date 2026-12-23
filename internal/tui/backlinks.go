package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"redline/internal/mdparse"
	"redline/internal/review"
)

func (m *model) findBacklinks() cmd {
	root, target := m.browseRoot(), m.path
	m.say("Looking for links to this file…")
	return func() after {
		paths := markdownPaths(root)
		found := make([][]foundLine, len(paths))
		inParallel(len(paths), func(i int) {
			if paths[i] != target {
				found[i] = linksBetween(paths[i], target)
			}
		})
		links := slices.Concat(found...)
		return func(m *model) cmd {
			if m.path != target {
				return nil
			}
			m.msg = ""
			if len(links) == 0 {
				m.say("No other file links here.")
				return nil
			}
			m.pick = newPicker("What links here", m.foundChoices(root, "", links), 0)
			return nil
		}
	}
}

func linksBetween(from, to string) []foundLine {
	source, err := os.ReadFile(from)
	name := strings.TrimSuffix(filepath.Base(to), filepath.Ext(to))
	mayLink := err == nil && (strings.Contains(string(source), name) || strings.Contains(pageKey(string(source)), pageKey(name)))
	if !mayLink {
		return nil
	}
	doc := mdparse.ParseFile(from, string(source))
	var found []foundLine
	for _, b := range doc.Blocks {
		if slices.ContainsFunc(doc.BlockLinks(b), func(l mdparse.Link) bool { return pointsTo(l.URL, from, to) }) {
			found = append(found, foundLine{from, strings.Join(strings.Fields(doc.PlainOf(b)), " "), b.Start})
		}
	}
	return found
}

func pointsTo(link, from, to string) bool {
	if page, ok := strings.CutPrefix(link, mdparse.WikiURL); ok {
		page, _, _ = strings.Cut(page, "#")
		key := pageKey(to)
		return page != "" && strings.HasSuffix(key, "/"+pageKey(page))
	}
	target, local := review.Resolve(from, link)
	return local && target.Path == to
}
