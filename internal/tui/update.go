package tui

import (
	"slices"
	"strings"

	"redline/internal/review"
)

func (m *model) event(e event) cmd {
	switch {
	case e.background != backgroundUnknown:
		if light := e.background == backgroundLight; light != m.look.Light && m.look.Theme == "" {
			m.look.Light = light
			m.useTheme()
			m.try(m.look.save())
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
		m.report()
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
	case m.path == "":
		m.say("Press / to search, then paste.")
	default:
		m.say("Press c to comment, then paste.")
	}
}

func (m *model) mouse(e event) cmd {
	dir := map[string]int{"up": -1, "down": 1}[e.mouse]
	if m.confirm == nil && m.zoom == nil && m.grid == nil && m.slides == nil && m.glance == nil && !m.help && m.pick == nil && m.edit == nil {
		if e.x < m.treeEdge() && e.y >= headRows && e.y < headRows+m.bodyHeight() {
			m.treeMouse(e, dir)
			return nil
		}
		if dir == 0 && m.tree != nil && m.tree.focus {
			m.leave(false)
		}
	}
	switch {
	case m.confirm != nil:
	case m.glance != nil:
		m.glance.top += 3 * dir
	case m.zoom != nil:
		m.zoom.y += 3 * dir
	case m.slides != nil:
		m.slides.move(dir)
	case m.grid != nil:
		m.grid.row = min(max(m.grid.row+3*dir, 0), max(len(m.grid.rows)-1, 0))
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
		if e.x >= m.w-2 {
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
			if row >= it.off && row < it.bottom() && (it.side == inMargin || insideWideBlock) {
				again := m.cur == i && m.selectionAnchor == noSelection
				m.cur, m.selectionAnchor = i, noSelection
				if link := m.scr.linkAt(e.x, e.y); link != "" {
					return m.follow(link)
				}
				if again && it.drawing {
					return m.key("enter")
				}
				if again {
					m.toggleFold(&m.items[i])
				}
				break
			}
		}
	}
	return nil
}

func (m *model) key(k string) cmd {
	filtering := m.tree != nil && m.tree.focus && m.tree.filter != nil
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
		if done && m.pick == p {
			m.pick = nil
		}
		return c
	case (k == "+" || k == "=" || k == "-" || k == "0") && m.grid == nil && m.slides == nil && !m.help && !filtering:
		m.changeWidth(k)
		return nil
	case m.glance != nil:
		return m.glanceKey(k)
	case m.zoom != nil:
		m.zoomKey(k)
		return nil
	case m.grid != nil:
		return m.gridKey(k)
	case m.slides != nil:
		return m.slideKey(k)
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
		m.whole()
	}
	return m.browseKey(k)
}

func (m *model) browseKey(k string) cmd {
	if m.path == "" {
		switch k {
		case "f", "F", "B", "tab", "shift+tab", "e", "c", "s", "S", "a", "R", "Y", "E", "D", "m":
			m.say("Open a Markdown file to use this command.")
			return nil
		}
	}
	it := m.current()
	isComment := func(it *item) bool { return it.comment != nil }
	switch k {
	case "q", "ctrl+c":
		m.quit = true
	case "?":
		m.help, m.helpTop = true, 0

	case "j", "down":
		m.selectionAnchor = noSelection
		m.step(1)
	case "k", "up":
		m.selectionAnchor = noSelection
		m.step(-1)
	case "J", "shift+down", "K", "shift+up":
		if m.selectionAnchor == noSelection {
			m.selectionAnchor = m.cur
		}
		m.selectItem(m.cur+dirOf(k == "J" || k == "shift+down"), false)
	case "esc":
		m.escapeReader()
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
		m.jumpToMatch(dirOf(k == "n"))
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

	case "backspace", "left", "b", "alt+left", "ctrl+o":
		if !m.goBack(false) {
			m.say("This is where you started.")
		}
	case "right", "alt+right":
		if !m.goBack(true) {
			m.say("Nothing to go forward to. Enter opens a link.")
		}
	default:
		return m.readerAction(k, it)
	}
	return nil
}

func (m *model) readerAction(k string, it *item) cmd {
	switch k {
	case "z":
		m.look.Focus = !m.look.Focus
		m.try(m.look.save())
		m.say("%s", map[bool]string{true: "Spotlight on. z turns it off.", false: "Spotlight off."}[m.look.Focus])
	case "Z":
		m.toggleAllHeadings()
	case "p":
		m.glanceAt(m.linksOf(it))
	case "T":
		m.chooseLook()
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

	case "enter":
		if c := it.comment; c != nil {
			m.reply(c)
			break
		}
		if it.drawing {
			m.openZoom(it.unit)
			break
		}
		links := m.linksOf(it)
		if len(links) == 0 && it.table != nil {
			m.openGrid(it.table, it.row)
			break
		}
		if len(links) == 0 && m.toggleFold(it) {
			break
		}
		return m.openLinks(links)
	case "y":
		if c := it.comment; c != nil {
			m.copy(c.Body)
		} else {
			m.copy(m.selectedForClipboard())
		}
		m.say("Copied.")

	case ":":
		m.chooseAction()
	case "P":
		m.present()
	case "B":
		return m.findBacklinks()
	case "F":
		m.findInFolder()
	case "f":
		m.browse()
	case "tab", "shift+tab":
		m.switchFile(dirOf(k == "tab"))
	default:
		return m.reviewKey(k, it)
	}
	return nil
}

func (m *model) escapeReader() {
	switch {
	case m.selectionAnchor != noSelection:
		m.selectionAnchor = noSelection
	case m.query != "":
		m.query = ""
		m.layout()
	case m.view != viewRead:
		m.setView(m.view)
	default:
		m.goBack(false)
	}
}

func (m *model) reviewKey(k string, it *item) cmd {
	c := it.comment
	switch k {
	case "c":
		if c != nil && m.selectionAnchor == noSelection {
			m.reply(c)
			break
		}
		m.comment()
	case "s":
		m.suggest()
	case "x", "d":
		if c == nil {
			m.say("Select a comment first. } goes to the next one.")
			break
		}
		if k == "d" {
			m.confirmDelete(c.ID)
			break
		}
		m.changeComment(c.ID, func(c *review.Comment) error {
			c.Resolved = !c.Resolved
			return nil
		})
	case "e":
		if c == nil {
			return m.editFile(m.path, it.start)
		}
		m.editComment(c)
	case "C":
		m.listComments()

	case "S":
		return m.send()
	case "a":
		m.decide(true)
	case "R":
		m.decide(false)
	case "m":
		m.markChangesSeen()
	case "Y":
		comments := m.rev.Open()
		m.copy(m.rev.Export(m.src, "", comments))
		m.say("Review copied, %s.", count(len(comments), "comment"))
	case "E":
		m.saveReview()
	}
	return nil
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
		if m.query != "" && !m.isOnMatch() {
			m.jumpToMatch(1)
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
	m.selectItem(m.searchFrom, false)
	if q != "" && !m.isOnMatch() {
		m.jumpToMatch(1)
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
