package tui

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"redline/internal/mdparse"
	"redline/internal/review"
	"redline/internal/rex"
)

func (m *model) switchFile(direction int) {
	n := len(m.files)
	if n < 2 {
		m.browse()
		return
	}
	index := (max(m.fileIndex(), 0) + direction + n) % n
	m.try(m.open(m.files[index], 0))
}

func (m *model) here() place { return place{m.path, m.current().start, m.top} }

func (m *model) goBack(forward bool) bool {
	from, to := &m.back, &m.ahead
	if forward {
		from, to = to, from
	}
	n := len(*from)
	if n == 0 {
		return false
	}
	p, now := (*from)[n-1], m.here()
	if p.path != m.path {
		if err := m.open(p.path, p.line); err != nil {
			m.fail(err)
			return true
		}
	} else {
		m.gotoLine(p.line)
	}
	*from, *to = (*from)[:n-1], append(*to, now)
	m.top = p.top
	m.clamp()
	if m.path != now.path {
		m.from = float64(m.top)
	}
	return true
}

func dirOf(forward bool) int {
	if forward {
		return 1
	}
	return -1
}

func (m *model) fileIndex() int {
	if m.indexOf != m.path {
		m.indexOf = m.path
		name := base(m.path)
		m.index = slices.IndexFunc(m.files, func(f string) bool {
			return f == m.path || base(f) == name && review.Canon(f) == m.path
		})
	}
	return m.index
}

func (m *model) setView(v viewMode) {
	if m.view == v {
		v = viewRead
	}
	line := m.current().start
	m.view = v
	m.layout()
	m.gotoLine(line)
	if v == viewDiff {
		m.cur = -1
		m.jumpToChange(1)
		m.cur = max(m.cur, 0)
		m.msg = ""
	}
}

func (m *model) jumpToChange(dir int) {
	if m.view != viewDiff {
		m.jumpAmongLines(dir, "change", len(m.hunks), func(i int) int { return max(m.hunks[i].Start, 1) })
		return
	}
	m.jumpAmongItems(dir, "change", func(it *item) bool {
		isText := it.comment == nil && it.prepared != nil && it.prepared.words != ""
		return isText && slices.ContainsFunc(m.hunks, func(h review.Hunk) bool { return h.Touches(it.start, it.end) })
	})
}

func (m *model) goToComment(c *review.Comment) {
	m.openLine(c.End)
	i := slices.IndexFunc(m.items, func(it item) bool { return it.comment != nil && it.comment.ID == c.ID })
	if i >= 0 {
		m.selectItem(i, true)
	}
}

func (m *model) jumpToComment(dir int) {
	comments := m.newPlacer().comments
	if len(comments) == 0 {
		m.say("No comment here.")
		return
	}
	it := m.current()
	next := 0
	if it.comment != nil {
		next = slices.IndexFunc(comments, func(c *review.Comment) bool { return c.ID == it.comment.ID }) + dir
	} else {
		for next < len(comments) && comments[next].End < it.start {
			next++
		}
		if dir < 0 {
			next--
		}
	}
	wrapped := next < 0 || next >= len(comments)
	m.goToComment(comments[(next+len(comments))%len(comments)])
	m.sayWhenWrapped(wrapped, dir, "comment")
}

func (m *model) jumpToHeading(dir int) {
	m.jumpAmongLines(dir, "heading", len(m.book.Sections), m.sectionStart)
}

func (m *model) outline() {
	var cs []choice
	cur := m.sectionAt(m.current().start)
	for i := range m.book.Sections {
		s := &m.book.Sections[i]
		start, end := m.sectionStart(i), m.book.SectionEnd(i)
		open := 0
		for _, c := range m.rev.Open() {
			if c.Start >= start && c.Start <= end {
				open++
			}
		}
		mark, st := "  ", style{}
		if m.isRead(i) {
			mark, st = "✓ ", style{fg: m.t.muted}
		}
		detail := ""
		if open > 0 {
			detail = fmt.Sprintf("● %d", open)
		}
		cs = append(cs, choice{title: mark + strings.Repeat("  ", int(s.Level)-1) + m.book.Title(i), detail: detail, st: st,
			do: func() cmd { m.gotoLine(start); return nil }})
	}
	if len(cs) == 0 {
		m.say("This file has no headings.")
		return
	}
	m.pick = newPicker("Outline", cs, cur)
}

func (m *model) listComments() {
	var cs []choice
	list := m.rev.Open()
	for _, c := range m.rev.Comments {
		if c.Resolved {
			list = append(list, c)
		}
	}
	for _, c := range list {
		st, title := style{fg: m.t.severity(c.Severity)}, c.Severity+"  "+c.Body
		if c.Body == "" && c.Suggest != nil {
			title = "suggestion  " + *c.Suggest
		}
		if c.Resolved {
			st, title = style{fg: m.t.muted}, "✓ "+title
		}
		cs = append(cs, choice{title: title, detail: fmt.Sprintf("%s · line %d", c.ID, c.Start), st: st, do: func() cmd {
			if c.Resolved && m.hideResolved {
				m.hideResolved = false
				m.outdateComments()
				m.layout()
			}
			m.goToComment(c)
			return nil
		}})
	}
	if len(cs) == 0 {
		m.say("No comments yet. Press c to write one.")
		return
	}
	m.pick = newPicker("Comments", cs, 0)
}

func (m *model) problems() {
	var cs []choice
	for _, f := range m.lint {
		cs = append(cs, choice{title: f.Msg, detail: fmt.Sprintf("line %d", f.Line), st: style{fg: m.t.amber},
			do: func() cmd { m.gotoLine(f.Line); return nil }})
	}
	if len(cs) == 0 {
		m.say("No problems found.")
		return
	}
	m.pick = newPicker("Problems", cs, 0)
}

func (m *model) jumpList() {
	type spot struct {
		line int
		choice
	}
	var spots []spot
	add := func(line int, st style, kind, text string) {
		spots = append(spots, spot{line, choice{title: text, detail: fmt.Sprintf("%s · line %d", kind, line), st: st,
			do: func() cmd { m.gotoLine(line); return nil }}})
	}
	for i := range m.book.Sections {
		add(m.sectionStart(i), style{attr: bold}, "heading", strings.Repeat("  ", int(m.book.Sections[i].Level)-1)+m.book.Title(i))
	}
	for _, c := range m.rev.Open() {
		text := c.Body
		if text == "" && c.Suggest != nil {
			text = *c.Suggest
		}
		add(c.Start, style{fg: m.t.severity(c.Severity)}, c.Severity, "● "+text)
	}
	for _, h := range m.hunks {
		text := strings.Join(h.New, " ")
		if strings.TrimSpace(text) == "" {
			text = "removed: " + strings.Join(h.Old, " ")
		}
		add(min(max(h.Start, 1), max(m.book.Lines.Len(), 1)), style{fg: m.t.amber}, "change", "▎ "+strings.TrimSpace(text))
	}
	for _, f := range m.lint {
		add(f.Line, style{fg: m.t.amber}, "problem", "⚠ "+f.Msg)
	}
	if len(spots) == 0 {
		m.say("There is nothing to jump to in this file.")
		return
	}
	slices.SortStableFunc(spots, func(a, b spot) int { return a.line - b.line })
	var cs []choice
	cur, here := 0, m.current().start
	for i, s := range spots {
		if s.line <= here {
			cur = i
		}
		cs = append(cs, s.choice)
	}
	m.pick = newPicker("Jump to", cs, cur)
}

func (m *model) visit(path string, line int) error {
	from := m.here()
	if err := m.open(path, line); err != nil {
		return err
	}
	m.back, m.ahead = append(m.back, from), nil
	return nil
}

func (m *model) linksOf(it *item) []mdparse.Link {
	switch {
	case it.table != nil:
		var links []mdparse.Link
		for _, cell := range it.table.rows[it.row] {
			links = append(links, mdparse.Links(cell, m.book.Refs)...)
		}
		return links
	case it.block != nil && m.view == viewRead:
		return m.book.BlockLinks(*it.block)
	}
	return nil
}

func isOnlyPicture(links []mdparse.Link) bool { return len(links) == 1 && links[0].Image }

func (m *model) openLinks(links []mdparse.Link) cmd {
	switch len(links) {
	case 0:
		m.say("No link here.")
		return nil
	case 1:
		return m.follow(links[0].URL)
	}
	var cs []choice
	for _, l := range links {
		cs = append(cs, choice{title: m.linkTitle(l), detail: linkDetail(l), do: func() cmd { return m.follow(l.URL) }})
	}
	m.pick = newPicker("Links", cs, 0)
	return nil
}

func (m *model) linkTitle(l mdparse.Link) string {
	label, isNote := strings.CutPrefix(l.URL, mdparse.NoteURL)
	if !isNote {
		return l.Text
	}
	blocks := m.book.NoteBlocks(label)
	if len(blocks) == 0 {
		return "Note " + label
	}
	return "Note " + label + ": " + m.book.PlainOf(blocks[0])
}

func linkDetail(l mdparse.Link) string {
	if strings.HasPrefix(l.URL, mdparse.NoteURL) {
		return ""
	}
	return strings.TrimPrefix(l.URL, mdparse.WikiURL)
}

func (m *model) goInside(line int) {
	m.back, m.ahead = append(m.back, m.here()), nil
	m.gotoLine(line)
}

func isPictureFile(path string) bool {
	return slices.Contains([]string{".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".pdf"}, strings.ToLower(filepath.Ext(path)))
}

func systemOpener(target string) *exec.Cmd {
	if opener := exec.Command("open", target); opener.Err == nil {
		return opener
	}
	return exec.Command("xdg-open", target)
}

func (m *model) openOutside(name string, opener *exec.Cmd) cmd {
	m.say("Opening %s", name)
	return func() after {
		out, err := opener.CombinedOutput()
		if err == nil {
			return nil
		}
		return func(m *model) cmd {
			m.fail(fmt.Errorf("couldn't open it: %s", strings.TrimSpace(string(out)+" "+err.Error())))
			return nil
		}
	}
}

func (m *model) follow(link string) cmd {
	if label, ok := strings.CutPrefix(link, mdparse.NoteURL); ok {
		m.goInside(m.book.Refs.Notes[label].Line)
		return nil
	}
	if page, ok := strings.CutPrefix(link, mdparse.WikiURL); ok {
		return m.followWiki(page)
	}
	t, local := review.Resolve(m.path, link)
	if !local {
		u, err := url.Parse(link)
		if err != nil || !slices.Contains([]string{"http", "https", "mailto"}, u.Scheme) {
			m.say("Not opening %s. Only web and mail links open from here.", link)
			return nil
		}
		opener := systemOpener(link)
		if rex.Inside() {
			opener = rex.Command("open", link)
		}
		return m.openOutside(link, opener)
	}
	if t.Path == "" || t.Path == m.path {
		if line := review.FindAnchor(m.book, t.Anchor); line > 0 {
			m.goInside(line)
		} else {
			m.say("There is no heading #%s in this file.", t.Anchor)
		}
		return nil
	}
	if m.path == "" {
		m.say("File links need a document path.")
		return nil
	}
	st, err := os.Stat(t.Path)
	switch {
	case err != nil:
		m.fail(fmt.Errorf("no such file: %s", m.rel(t.Path)))
	case st.IsDir():
		m.say("%s is a folder.", m.rel(t.Path))
	case isPictureFile(t.Path):
		return m.openOutside(m.rel(t.Path), systemOpener(t.Path))
	case !review.IsMarkdown(t.Path):
		return m.editFile(t.Path, 1)
	default:
		if m.try(m.visit(t.Path, 1)); m.path == review.Canon(t.Path) && t.Anchor != "" {
			if line := review.FindAnchor(m.book, t.Anchor); line > 0 {
				m.gotoLine(line)
			} else {
				m.say("There is no heading #%s in this file.", t.Anchor)
			}
		}
	}
	return nil
}
