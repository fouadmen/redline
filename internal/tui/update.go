package tui

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"redline/internal/mdparse"
	"redline/internal/review"
	"redline/internal/rex"
)

// event handles what the terminal reports.
func (m *model) event(e event) cmd {
	switch {
	case e.dark != "":
		if light := e.dark == "no"; light != m.look.Light && m.look.Theme == "" {
			m.look.Light = light
			m.useTheme()
			m.try(m.look.save()) // so that it starts right next time
		}
	case e.focus == "in":
		m.blurred, m.unseen = false, false
		m.report()
	case e.focus == "out":
		m.blurred = true
	case e.mouse != "":
		c := m.mouse(e)
		m.report()
		return c
	case e.paste != "":
		m.paste(e.paste)
	case e.key != "":
		c := m.key(e.key)
		m.report() // the cursor may have moved
		return c
	}
	return nil
}

func (m *model) paste(s string) {
	switch {
	case m.edit != nil:
		m.edit.f.insert(s)
	case m.pick != nil:
		m.pick.f.insert(s)
		m.pick.filter()
	case m.search != nil:
		m.search.insert(s)
		m.searching()
	case m.tree != nil && m.tree.focus:
		if m.tree.filter == nil {
			m.tree.filter = newField(m.tree.query, true)
		}
		m.tree.filter.insert(strings.ReplaceAll(s, "\n", " "))
		m.filtered()
	default:
		m.say("Press c to comment, then paste.") // a paste must not run as commands
	}
}

func (m *model) mouse(e event) cmd {
	dir := map[string]int{"up": -1, "down": 1}[e.mouse]
	if m.confirm == nil && m.zoom == nil && !m.help && m.pick == nil && m.edit == nil {
		if e.x < m.treeEdge() && e.y >= headRows && e.y < headRows+m.bodyHeight() {
			m.treeMouse(e, dir)
			return nil
		}
		if dir == 0 && m.tree != nil && m.tree.focus { // a click on the text goes back to it
			m.leave(false)
		}
	}
	switch {
	case m.confirm != nil:
	case m.zoom != nil:
		m.zoom.y += 3 * dir
	case m.help:
		m.helpTop += 3 * dir
	case m.pick != nil:
		if dir != 0 {
			m.pick.key(map[int]string{-1: "up", 1: "down"}[dir])
		}
	case dir != 0:
		m.scroll(3 * dir)
	case m.edit == nil:
		row := e.y - headRows + m.shownTop()
		if e.y < headRows || e.y >= headRows+m.bodyHeight() {
			return nil
		}
		if e.x >= m.w-2 { // the map on the right
			m.scroll((e.y-headRows)*m.total/m.bodyHeight() - m.top - m.bodyHeight()/2)
			return nil
		}
		if m.rail >= 0 && e.x >= m.rail && e.x < m.rail+m.railW {
			if i := e.y - headRows - 1 + m.railTop(); i >= 0 && i < len(m.sections) {
				m.gotoLine(m.sections[i].start)
			}
			return nil
		}
		for i, it := range m.items {
			inMargin := m.margin > 0 && e.x >= m.col+m.room+2
			insideWideBlock := !it.side && it.w > m.room && e.x < m.col+it.x+it.w
			if row >= it.off && row < it.off+len(it.lines) && (it.side == inMargin || insideWideBlock) {
				again := m.cur == i && m.mark < 0
				m.cur, m.mark = i, -1
				if link := m.scr.linkAt(e.x, e.y); link != "" { // only on the link itself
					return m.follow(link)
				}
				if again && it.diagram != "" { // a second click opens a drawing
					return m.key("enter")
				}
				break
			}
		}
	}
	return nil
}

func (m *model) key(k string) cmd {
	switch {
	case m.confirm != nil:
		c := m.confirm
		m.confirm = nil
		if k == "y" || k == "enter" {
			return c.yes()
		}
		return nil
	case m.edit != nil:
		return m.editKey(k)
	case m.search != nil:
		return m.searchKey(k)
	case m.pick != nil:
		p := m.pick
		done, c := p.key(k)
		if done && m.pick == p { // a choice may have opened another picker
			m.pick = nil
		}
		return c
	case (k == "+" || k == "=" || k == "-" || k == "0") && !m.help && !(m.tree != nil && m.tree.focus && m.tree.filter != nil):
		m.changeWidth(k)
		return nil
	case m.zoom != nil:
		m.zoomKey(k)
		return nil
	case m.help:
		dir, ok := map[string]int{"j": 1, "down": 1, "space": 10, "pgdown": 10, "k": -1, "up": -1, "pgup": -10}[k]
		m.helpTop += dir
		m.help = ok
		return nil
	case m.tree != nil && m.tree.focus:
		m.msg = ""
		return m.treeKey(k)
	}
	m.msg = ""
	if m.partial && !slices.Contains([]string{"j", "k", "down", "up", "q", "ctrl+c", "?", "ctrl+d", "ctrl+u", "pgdown", "pgup", "g"}, k) {
		m.whole() // the rest is a blink away, so finish it now
	}
	return m.browseKey(k)
}

func (m *model) browseKey(k string) cmd {
	it := m.current()
	c := it.comment
	isComment := func(it *item) bool { return it.comment != nil }
	switch k {
	case "q", "ctrl+c":
		m.quit = true
	case "?":
		m.help, m.helpTop = true, 0

	// Moving.
	case "j", "down":
		m.mark = -1
		m.step(1)
	case "k", "up":
		m.mark = -1
		m.step(-1)
	case "J", "shift+down", "K", "shift+up":
		if m.mark < 0 {
			m.mark = m.cur
		}
		mark := m.mark
		m.selectItem(m.cur+map[bool]int{true: 1, false: -1}[k == "J" || k == "shift+down"], false)
		m.mark = mark
	case "esc":
		switch {
		case m.mark >= 0:
			m.mark = -1
		case m.query != "":
			m.query = ""
			m.layout()
		case m.view != viewRead:
			m.setView(m.view)
		default:
			m.goBack(false)
		}
	case "z":
		m.look.Focus = !m.look.Focus
		m.try(m.look.save())
		m.say("%s", map[bool]string{true: "Spotlight on. z turns it off.", false: "Spotlight off."}[m.look.Focus])
	case "T":
		m.chooseLook()
	case "ctrl+d", "pgdown":
		m.scroll(m.bodyHeight() / 2)
	case "ctrl+u", "pgup":
		m.scroll(-m.bodyHeight() / 2)
	case "g", "home":
		m.selectItem(0, true)
	case "G", "end":
		m.selectItem(len(m.items)-1, false)
	case "]", "[":
		m.jump(dirOf(k == "]"), "heading", func(it *item) bool {
			return it.comment == nil && slices.ContainsFunc(m.sections, func(s section) bool { return it.start <= s.start && s.start <= it.end })
		})
	case "}", "{":
		m.jump(dirOf(k == "}"), "comment", isComment)
	case ")", "(":
		m.jumpChange(dirOf(k == ")"))
	case "n", "N":
		if m.query == "" {
			m.say("Press / to search first.")
			break
		}
		m.jump(dirOf(k == "n"), "match", m.matches)
	case "/":
		m.search, m.searchFrom = newField(m.query, true), m.cur
	case "space":
		m.space()
	case "u":
		if i := m.sectionAt(it.start); i >= 0 {
			m.markRead(i, false)
		}
	case "o":
		m.outline()
	case "t":
		m.jumpList()

	// Views.
	case "v":
		m.setView(viewSource)
	case "D":
		if len(m.hunks) == 0 {
			m.say("Nothing changed since your last review.")
			break
		}
		m.setView(viewDiff)
	case "h":
		m.hideResolved = !m.hideResolved
		m.layout()
		m.say("%s", map[bool]string{true: "Resolved comments hidden.", false: "Resolved comments shown."}[m.hideResolved])
	case "w":
		m.hideLint = !m.hideLint
		m.layout()
		m.say("%s", map[bool]string{true: "Problems hidden.", false: "Problems shown."}[m.hideLint])
	case "L":
		m.problems()

	// Comments.
	case "c":
		if c != nil && m.mark < 0 {
			m.reply(c)
			break
		}
		m.comment()
	case "s":
		m.suggest()
	case "enter":
		if c != nil {
			m.reply(c)
			break
		}
		if it.diagram != "" {
			m.openZoom(it.unit)
			break
		}
		return m.openLinks(it.links)
	case "x":
		if c == nil {
			m.say("Select a comment first. } goes to the next one.")
			break
		}
		m.change(func(r *review.Review) error {
			c, err := r.Get(c.ID)
			if err != nil {
				return err
			}
			c.Resolved = !c.Resolved
			return nil
		})
	case "e":
		if c == nil { // on the text itself, edit the file
			return m.editFile(m.path, it.start)
		}
		id := c.ID
		m.edit = m.newEditor("Edit "+id, strings.TrimSpace(review.Mark(c.Severity)+" "+c.Body), false, func(text string) cmd {
			m.change(func(r *review.Review) error {
				c, err := r.Get(id)
				if err != nil {
					return err
				}
				if text == "" && c.Suggest == nil {
					return fmt.Errorf("a comment can't be empty. Press d to delete it")
				}
				c.Severity, c.Body = review.ParseSeverity(text)
				c.Sent = false
				return nil
			})
			return nil
		})
	case "d":
		if c == nil {
			m.say("Select a comment first. } goes to the next one.")
			break
		}
		id := c.ID
		m.confirm = &confirm{"Delete " + id + "?", func() cmd {
			m.change(func(r *review.Review) error {
				r.Comments = slices.DeleteFunc(r.Comments, func(c *review.Comment) bool { return c.ID == id })
				return nil
			})
			return nil
		}}
	case "C":
		m.listComments()

	// Finishing.
	case "S":
		return m.send()
	case "a":
		m.decide(true)
	case "R":
		m.decide(false)
	case "m":
		if len(m.hunks) == 0 {
			m.say("There are no changes to mark.")
			break
		}
		src := m.src
		if m.change(func(r *review.Review) error { r.Baseline = &src; return nil }) {
			m.say("Changes marked as seen.")
		}
	case "Y":
		m.copy(m.rev.Export(m.src, "", m.rev.Open()))
		m.say("Review copied, %s.", count(len(m.rev.Open()), "comment"))
	case "E":
		if len(m.rev.Open()) == 0 {
			m.say("There are no open comments to export.")
			break
		}
		if name, err := m.rev.Save(m.src); err != nil {
			m.fail(err)
		} else {
			m.say("Saved %s.", m.rel(name))
		}
	case "y":
		if c != nil {
			m.copy(c.Body)
		} else {
			m.copy(m.text(m.selected()))
		}
		m.say("Copied.")

	// Files.
	case "f":
		m.browse()
	case "tab", "shift+tab":
		if len(m.files) < 2 {
			m.browse()
			break
		}
		n := len(m.files)
		m.try(m.open(m.files[(max(m.fileIndex(), 0)+dirOf(k == "tab")+n)%n], 0))
	case "backspace", "left", "b", "alt+left", "ctrl+o":
		if !m.goBack(false) {
			m.say("This is where you started.")
		}
	case "right", "alt+right":
		if !m.goBack(true) {
			m.say("Nothing to go forward to. Enter opens a link.")
		}
	}
	return nil
}

func (m *model) here() place { return place{m.path, m.current().start, m.top} }

// goBack returns to where a link was followed, or forward again.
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
	m.top = p.top // exactly as you left it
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

func (m *model) try(err error) {
	if err != nil {
		m.fail(err)
	}
}

func (m *model) matches(it *item) bool { return strings.Contains(it.plain, strings.ToLower(m.query)) }

// fileIndex is the place of this file among those to step through, or -1.
func (m *model) fileIndex() int {
	if m.indexOf != m.path { // resolving paths is slow, so only for a file of the same name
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
		m.cur = -1 // so that the first item counts too
		m.jumpChange(1)
		m.cur = max(m.cur, 0) // a change of blank lines has nothing to go to
		m.msg = ""
	}
}

func (m *model) jumpChange(dir int) {
	m.jump(dir, "change", func(it *item) bool {
		if m.view != viewDiff {
			return it.changed
		}
		return it.comment == nil && it.plain != "" && slices.ContainsFunc(m.hunks, func(h review.Hunk) bool { return h.Touches(it.start, it.end) })
	})
}

func (m *model) editKey(k string) cmd {
	e := m.edit
	if k != "esc" {
		e.armed, m.msg = false, ""
	}
	finish := func() cmd {
		m.edit = nil
		c := e.save(e.value())
		m.clamp()
		return c
	}
	switch {
	case k == "ctrl+s" || k == "super+s" || k == "ctrl+enter" || k == "super+enter":
		return finish()
	case k == "esc" || k == "ctrl+c":
		if e.changed() && !e.armed {
			e.armed = true
			m.say("Press esc again to throw this text away.")
			return nil
		}
		m.edit, m.msg = nil, ""
		m.clamp()
		return nil
	case k == "tab" && e.tab != nil:
		return e.tab()
	case k == "shift+enter" || k == "alt+enter":
		e.f.insert("\n")
	case k == "enter" && !e.multi:
		// A backslash right before the cursor asks for a new line too, for
		// terminals that can't tell shift+enter from enter.
		if i := e.f.cur; i > 0 && e.f.text[i-1] == '\\' {
			e.f.remove(i-1, i)
			e.f.insert("\n")
			break
		}
		return finish()
	case k == "enter":
		e.f.insert("\n")
	default:
		e.f.key(k, e.w)
	}
	m.show(m.cur)
	return nil
}

func (m *model) searchKey(k string) cmd {
	switch k {
	case "esc", "ctrl+c":
		m.search, m.query = nil, ""
		m.layout()
		return nil
	case "enter":
		m.search = nil
		if m.query != "" && !m.matches(m.current()) {
			m.jump(1, "match", m.matches)
		}
		return nil
	}
	m.search.key(k, 1000)
	m.searching()
	return nil
}

func (m *model) searching() {
	q := strings.TrimSpace(m.search.String())
	if q == m.query {
		return
	}
	m.query = q
	m.layout()
	m.selectItem(m.searchFrom, false) // each letter narrows the same search
	if q != "" && !m.matches(m.current()) {
		m.jump(1, "match", m.matches)
		m.msg = ""
	}
}

func (m *model) zoomKey(k string) {
	z := m.zoom
	step := max(m.w/4, 4)
	switch k {
	case "h", "left":
		z.x -= step
	case "l", "right":
		z.x += step
	case "j", "down":
		z.y += 3
	case "k", "up":
		z.y -= 3
	case "space", "pgdown", "ctrl+d":
		z.y += m.h / 2
	case "pgup", "ctrl+u":
		z.y -= m.h / 2
	case "g", "home":
		z.x, z.y = 0, 0
	case "y":
		m.copy(z.src)
		m.say("Copied the source.")
	case "r":
		if !z.art {
			z.turned++
			z.x, z.y = 0, 0
			z.lay(max(m.w-2, 1))
		}
	default:
		m.zoom = nil
	}
}

// space is the one key that gets you through a document: it scrolls to the end
// of a section, marks it read, and goes on to the next unread one.
func (m *model) space() {
	i := m.sectionAt(m.current().start)
	if i < 0 || m.view != viewRead {
		m.scroll(m.bodyHeight() - 2)
		return
	}
	s := m.sections[i]
	bottom := 0
	for _, it := range m.items {
		if it.start <= s.end {
			bottom = it.off + len(it.lines)
		}
	}
	if bottom > m.top+m.bodyHeight() {
		m.scroll(min(m.bodyHeight()-2, bottom-m.top-m.bodyHeight()))
		// Keep the cursor in this section, so the next press finishes it.
		for m.cur > 0 && m.items[m.cur].start > s.end {
			m.cur--
		}
		return
	}
	if !m.isRead(i) && !m.markRead(i, true) {
		return
	}
	n := len(m.sections)
	for k := 1; k <= n; k++ {
		if next := (i + k) % n; !m.isRead(next) {
			m.gotoLine(m.sections[next].start)
			return
		}
	}
	m.say("You have read all of it. S sends your comments, a approves.")
}

func (m *model) markRead(i int, read bool) bool {
	known := map[string]bool{}
	for k := range m.sections {
		known[m.fingerprint(k)] = true
	}
	this := m.fingerprint(i)
	return m.change(func(r *review.Review) error {
		// Forget sections that no longer exist.
		r.Read = slices.DeleteFunc(r.Read, func(h string) bool { return h == this || !known[h] })
		if read {
			r.Read = append(r.Read, this)
		}
		return nil
	})
}

func (m *model) comment() {
	start, end := m.selected()
	if end > len(m.doc.Lines) || m.text(start, end) == "" {
		m.say("There is nothing to comment on here.")
		return
	}
	title := fmt.Sprintf("Comment on line %d", start)
	if end > start {
		title = fmt.Sprintf("Comment on lines %d-%d", start, end)
	}
	e := m.newEditor(title+" · !! blocker  ! issue  ? question  ~ nit  + praise", "", false, nil)
	e.save = func(text string) cmd { m.addComment(start, end, text, nil); return nil }
	m.edit = e
	m.show(m.cur)
}

func (m *model) addComment(start, end int, text string, suggest *string) {
	if strings.TrimSpace(text) == "" && suggest == nil {
		return
	}
	// The file may have changed while you were typing. Follow the text.
	var c *review.Comment
	if m.change(func(r *review.Review) error {
		if end > len(m.doc.Lines) {
			return fmt.Errorf("those lines are gone from the file")
		}
		c = r.Add(m.doc, start, end, review.You, text, suggest)
		return nil
	}) {
		for i, it := range m.items {
			if it.comment != nil && it.comment.ID == c.ID {
				m.selectItem(i, false)
			}
		}
	}
}

func (m *model) suggest() {
	if c := m.current().comment; c != nil && m.mark < 0 {
		value := m.text(c.Start, c.End)
		if c.Suggest != nil {
			value = *c.Suggest
		}
		id := c.ID
		m.edit = m.newEditor("Suggestion for "+id+" · empty means delete", value, true, func(text string) cmd {
			m.change(func(r *review.Review) error {
				c, err := r.Get(id)
				if err != nil {
					return err
				}
				c.Suggest, c.Sent = &text, false
				return nil
			})
			return nil
		})
		return
	}
	start, end := m.selected()
	old := m.text(start, end)
	if old == "" {
		m.say("There is nothing to replace here.")
		return
	}
	m.edit = m.newEditor("Suggest a replacement · empty means delete", old, true, func(text string) cmd {
		if text == strings.TrimRight(old, " \n") {
			m.say("No changes, so no suggestion.")
			return nil
		}
		m.addComment(start, end, "", &text)
		return nil
	})
	m.show(m.cur)
}

func (m *model) reply(c *review.Comment) {
	id := c.ID
	m.edit = m.newEditor("Reply to "+id, "", false, func(text string) cmd {
		if text != "" {
			m.change(func(r *review.Review) error {
				c, err := r.Get(id)
				if err != nil {
					return err
				}
				c.Reply(review.You, text)
				c.Resolved = false
				return nil
			})
		}
		return nil
	})
	m.show(m.cur)
}

// decide approves this version or asks for changes. Doing the same again takes
// it back.
func (m *model) decide(approve bool) {
	hash, src := review.Hash(m.src), m.src
	was := m.rev.Rejected == hash
	if approve {
		was = m.rev.Approved == hash
	}
	if !m.change(func(r *review.Review) error {
		r.Approved, r.Rejected = "", ""
		if was {
			return nil
		}
		if approve {
			r.Approved, r.Baseline = hash, &src
		} else {
			r.Rejected = hash
		}
		return nil
	}) {
		return
	}
	switch {
	case was:
		m.say("Taken back.")
	case approve:
		m.say("Approved. Press S to tell the agent. Any edit to the file voids the approval.")
	default:
		m.say("Changes requested. Press S to tell the agent.")
	}
}

func (m *model) outline() {
	var cs []choice
	cur := m.sectionAt(m.current().start)
	for i, s := range m.sections {
		open := 0
		for _, c := range m.rev.Open() {
			if c.Start >= s.start && c.Start <= s.end {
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
		line := s.start
		cs = append(cs, choice{title: mark + strings.Repeat("  ", s.level-1) + s.title, detail: detail, st: st,
			do: func() cmd { m.gotoLine(line); return nil }})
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
				m.layout()
			}
			for i, it := range m.items {
				if it.comment != nil && it.comment.ID == c.ID {
					m.selectItem(i, true)
				}
			}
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

// jumpList offers every place worth going to, in the order of the file.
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
	for _, s := range m.sections {
		add(s.start, style{attr: bold}, "heading", strings.Repeat("  ", s.level-1)+s.title)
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
		add(min(max(h.Start, 1), max(len(m.doc.Lines), 1)), style{fg: m.t.amber}, "change", "▎ "+strings.TrimSpace(text))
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

// visit opens another file and remembers the way back.
func (m *model) visit(path string, line int) error {
	from := m.here()
	if err := m.open(path, line); err != nil {
		return err
	}
	m.back, m.ahead = append(m.back, from), nil
	return nil
}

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
		cs = append(cs, choice{title: l.Text, detail: l.URL, do: func() cmd { return m.follow(l.URL) }})
	}
	m.pick = newPicker("Links", cs, 0)
	return nil
}

func (m *model) follow(link string) cmd {
	t, local := review.Resolve(m.path, link)
	if !local {
		u, err := url.Parse(link)
		if err != nil || !slices.Contains([]string{"http", "https", "mailto"}, u.Scheme) {
			m.say("Not opening %s. Only web and mail links open from here.", link)
			return nil
		}
		p := exec.Command("open", link)
		if rex.Inside() { // opens on the machine you sit at, not the remote one
			p = rex.Command("open", link)
		} else if p.Err != nil {
			p = exec.Command("xdg-open", link)
		}
		m.say("Opening %s", link)
		return func() after {
			if out, err := p.CombinedOutput(); err != nil {
				return func(m *model) cmd {
					m.fail(fmt.Errorf("couldn't open the link: %s", strings.TrimSpace(string(out)+" "+err.Error())))
					return nil
				}
			}
			return nil
		}
	}
	if t.Path == "" || t.Path == m.path {
		if line := review.FindAnchor(m.doc, t.Anchor); line > 0 {
			m.back, m.ahead = append(m.back, m.here()), nil
			m.gotoLine(line)
		} else {
			m.say("There is no heading #%s in this file.", t.Anchor)
		}
		return nil
	}
	st, err := os.Stat(t.Path)
	switch {
	case err != nil:
		m.fail(fmt.Errorf("no such file: %s", m.rel(t.Path)))
	case st.IsDir():
		m.say("%s is a folder.", m.rel(t.Path))
	case !review.IsMarkdown(t.Path):
		return m.editFile(t.Path, 1)
	default:
		if m.try(m.visit(t.Path, 1)); m.path == review.Canon(t.Path) && t.Anchor != "" {
			if line := review.FindAnchor(m.doc, t.Anchor); line > 0 {
				m.gotoLine(line)
			} else {
				m.say("There is no heading #%s in this file.", t.Anchor)
			}
		}
	}
	return nil
}

func (m *model) editFile(path string, line int) cmd {
	ed := os.Getenv("VISUAL")
	if ed == "" {
		ed = os.Getenv("EDITOR")
	}
	for _, e := range []string{"nvim", "vim", "vi"} {
		if _, err := exec.LookPath(e); ed == "" && err == nil {
			ed = e
		}
	}
	argv := strings.Fields(ed) // may hold flags, such as "code --wait"
	if len(argv) == 0 {
		m.say("Set EDITOR to edit files from here.")
		return nil
	}
	if slices.Contains([]string{"nvim", "vim", "vi", "nano", "hx", "emacs", "micro"}, filepath.Base(argv[0])) {
		argv = append(argv, fmt.Sprintf("+%d", max(line, 1)))
	}
	m.program = &program{exec.Command(argv[0], append(argv[1:], path)...), func(err error) after {
		return func(m *model) cmd {
			if m.refresh(); err != nil {
				m.fail(err)
			}
			return nil
		}
	}}
	return nil
}

func (m *model) copy(text string) { fmt.Fprint(m.out, ansi.SetSystemClipboard(text)) }

// send hands the review to an agent: one that waits in "redline ask", or one
// in another pane.
func (m *model) send() cmd {
	if len(m.rev.Unsent()) == 0 && !m.rev.Decided(m.src) {
		m.say("Nothing new to send. Press c to comment, or a to approve.")
		return nil
	}
	if m.asked = review.Asked(m.path); m.asked {
		m.compose("the agent that asked for it", "", nil, func(text string, done func(error) cmd) cmd {
			return done(review.Submit(m.path, text))
		})
		return nil
	}
	if !rex.Inside() {
		m.copyInstead("Not running in Rex")
		return nil
	}
	m.say("Looking for agents…")
	return func() after {
		agents, err := rex.Agents()
		return func(m *model) cmd {
			m.msg = ""
			if err != nil {
				m.copyInstead("Couldn't reach Rex: " + err.Error())
				return nil
			}
			if len(agents) == 0 {
				m.copyInstead("No agent is running in Rex")
				return nil
			}
			var here []rex.Agent
			for _, a := range agents {
				if a.Block == m.agent {
					m.composeFor(a, agents)
					return nil
				}
				if a.Here {
					here = append(here, a)
				}
			}
			if len(here) == 1 {
				m.composeFor(here[0], agents)
			} else {
				m.chooseAgent(agents)
			}
			return nil
		}
	}
}

func (m *model) copyInstead(why string) {
	m.copy(m.rev.Export(m.src, "", m.rev.Unsent()))
	m.say("%s. The review is on your clipboard instead.", why)
}

func agentName(a rex.Agent) string {
	name := a.App
	if a.Title != "" && !strings.EqualFold(strings.ReplaceAll(a.Title, " ", "-"), a.App) {
		name += " “" + ansi.Truncate(a.Title, 30, "…") + "”"
	}
	if !a.Here {
		name += " in " + a.Label
	}
	return name
}

func (m *model) chooseAgent(agents []rex.Agent) {
	var cs []choice
	for _, a := range agents {
		detail := a.State + "  " + filepath.Base(a.Dir)
		cs = append(cs, choice{title: agentName(a), detail: strings.TrimSpace(detail), do: func() cmd {
			m.agent = a.Block
			m.composeFor(a, agents)
			return nil
		}})
	}
	m.pick = newPicker("Send the review to", cs, 0)
}

func (m *model) composeFor(a rex.Agent, agents []rex.Agent) {
	var other func() cmd
	if len(agents) > 1 {
		other = func() cmd {
			m.edit = nil
			m.chooseAgent(agents)
			return nil
		}
	}
	m.compose(agentName(a), "", other, func(text string, done func(error) cmd) cmd {
		m.say("Sending…")
		return func() after {
			err := rex.Send(a, text)
			return func(m *model) cmd { return done(err) }
		}
	})
}

// compose asks for an optional note, then delivers the review. If that fails,
// it opens again with the note, so nothing typed is lost.
func (m *model) compose(to, note string, other func() cmd, deliver func(text string, done func(error) cmd) cmd) {
	// Settle what is being sent now. Anything that changes later stays unsent.
	cs, src, path := m.rev.Unsent(), m.src, m.path
	what := count(len(cs), "comment")
	if m.rev.Decided(src) {
		what = m.rev.Verdict(src)
		if len(cs) > 0 {
			what = strings.TrimSuffix(what, ", with comments") + " and " + count(len(cs), "comment")
		}
	}
	e := m.newEditor("Send "+what+" to "+to+" · add a note if you like", note, false, nil)
	e.hints, e.tab = []hint{{"enter", "send"}, {"esc", "cancel"}}, other
	if other != nil {
		e.hints = append(e.hints, hint{"tab", "another agent"})
	}
	e.save = func(note string) cmd {
		return deliver(m.rev.Export(src, note, cs), func(err error) cmd {
			if err != nil {
				if m.edit == nil && m.pick == nil && m.path == path {
					m.compose(to, note, other, deliver)
				}
				m.fail(fmt.Errorf("not sent: %w", err))
				return nil
			}
			rev, err := review.Delivered(path, src, cs)
			if err != nil {
				m.fail(err)
				return nil
			}
			if path == m.path {
				rev.Sync(m.doc)
				m.adopt(rev)
				m.report()
			}
			m.say("Sent %s to %s.", what, to)
			return nil
		})
	}
	m.edit = e
}
