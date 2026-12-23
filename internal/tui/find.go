package tui

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"redline/internal/review"
)

const (
	mostLinesFound       = 400
	mostLinesFoundInFile = 40
	largestSearchedFile  = 32 << 20
)

type foundLine struct {
	path, text string
	line       int
}

type folderSearch struct {
	root   string
	paths  []string
	latest atomic.Int64
}

func (m *model) findInFolder() {
	search := &folderSearch{root: m.browseRoot()}
	if m.tree != nil {
		search.root = m.tree.root
	}
	m.pick = newPicker("Find in all files", nil, 0)
	m.pick.empty = "Type to search every file in " + m.rel(search.root)
	m.pick.refill = func(query string) { m.searchFolder(search, query) }
}

func (m *model) searchFolder(search *folderSearch, query string) {
	run := search.latest.Add(1)
	p := m.pick
	if strings.TrimSpace(query) == "" {
		p.show(nil)
		return
	}
	m.jobs = append(m.jobs, func() after {
		paths := search.paths
		if paths == nil {
			paths = markdownPaths(search.root)
		}
		found := findLines(paths, query, func() bool { return search.latest.Load() != run })
		return func(m *model) cmd {
			search.paths = paths
			if m.pick == p && search.latest.Load() == run {
				p.show(m.foundChoices(search.root, query, found))
			}
			return nil
		}
	})
}

func markdownPaths(root string) []string {
	docs := review.Docs(root)
	paths := make([]string, len(docs))
	for i, d := range docs {
		paths[i] = d.Path
	}
	return paths
}

func findLines(paths []string, query string, isStale func() bool) []foundLine {
	words := bytes.Fields(bytes.ToLower([]byte(query)))
	found := make([][]foundLine, len(paths))
	var total atomic.Int64
	inParallel(len(paths), func(i int) {
		if isStale() || total.Load() >= mostLinesFound {
			return
		}
		found[i] = findLinesInFile(paths[i], words)
		total.Add(int64(len(found[i])))
	})
	all := slices.Concat(found...)
	return all[:min(len(all), mostLinesFound)]
}

func findLinesInFile(path string, words [][]byte) []foundLine {
	info, err := os.Stat(path)
	if err != nil || info.Size() > largestSearchedFile {
		return nil
	}
	source, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var found []foundLine
	number := 0
	for line := range bytes.Lines(source) {
		number++
		if holdsAllWords(line, words) {
			found = append(found, foundLine{path, string(bytes.TrimSpace(line)), number})
			if len(found) == mostLinesFoundInFile {
				break
			}
		}
	}
	return found
}

func holdsAllWords(line []byte, words [][]byte) bool {
	for _, word := range words {
		if !containsFold(line, word) {
			return false
		}
	}
	return true
}

func containsFold(line, lowerWord []byte) bool {
	if !isASCII(lowerWord) {
		return bytes.Contains(bytes.ToLower(line), lowerWord)
	}
	first := lowerWord[0]
	upper := first
	if first >= 'a' && first <= 'z' {
		upper = first - 'a' + 'A'
	}
	for at := 0; at+len(lowerWord) <= len(line); at++ {
		if line[at] != first && line[at] != upper {
			continue
		}
		if equalFoldASCII(line[at:at+len(lowerWord)], lowerWord) {
			return true
		}
	}
	return false
}

func isASCII(b []byte) bool {
	return !slices.ContainsFunc(b, func(c byte) bool { return c >= utf8.RuneSelf })
}

func equalFoldASCII(b, lower []byte) bool {
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}

func (m *model) foundChoices(root, query string, found []foundLine) []choice {
	choices := make([]choice, len(found))
	for i, f := range found {
		name, err := filepath.Rel(root, f.path)
		if err != nil {
			name = f.path
		}
		choices[i] = choice{title: f.text, detail: fmt.Sprintf("%s:%d", name, f.line), do: func() cmd {
			m.goToFound(f, query)
			return nil
		}}
	}
	return choices
}

func (m *model) goToFound(f foundLine, query string) {
	if review.Canon(f.path) == m.path {
		m.goInside(f.line)
	} else if err := m.visit(f.path, f.line); err != nil {
		m.fail(err)
		return
	}
	if len(strings.Fields(query)) == 1 {
		m.query = strings.TrimSpace(query)
	}
	m.reflowSelection()
	m.gotoLine(f.line)
}
