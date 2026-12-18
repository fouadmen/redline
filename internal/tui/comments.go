package tui

import (
	"fmt"
	"slices"
	"strings"

	"redline/internal/review"
)

func (m *model) markChangesSeen() {
	if len(m.hunks) == 0 {
		m.say("There are no changes to mark.")
		return
	}
	src := m.src
	if m.change(func(r *review.Review) error { r.Baseline = &src; return nil }) {
		m.say("Changes marked as seen.")
	}
}

func (m *model) changeComment(id string, update func(*review.Comment) error) {
	m.change(func(r *review.Review) error {
		c, err := r.Get(id)
		if err != nil {
			return err
		}
		return update(c)
	})
}

func (m *model) editComment(c *review.Comment) {
	id := c.ID
	m.edit = m.newEditor("Edit "+id, strings.TrimSpace(review.Mark(c.Severity)+" "+c.Body), false, func(text string) cmd {
		m.changeComment(id, func(c *review.Comment) error {
			if text == "" && c.Suggest == nil {
				return fmt.Errorf("a comment can't be empty. Press d to delete it")
			}
			c.Severity, c.Body = review.ParseSeverity(text)
			c.Sent = false
			return nil
		})
		return nil
	})
}

func (m *model) confirmDelete(id string) {
	m.confirm = &confirm{"Delete " + id + "?", func() cmd {
		m.change(func(r *review.Review) error {
			r.Comments = slices.DeleteFunc(r.Comments, func(c *review.Comment) bool { return c.ID == id })
			return nil
		})
		return nil
	}}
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
	if c := m.current().comment; c != nil && m.selectionAnchor == noSelection {
		value := m.text(c.Start, c.End)
		if c.Suggest != nil {
			value = *c.Suggest
		}
		id := c.ID
		m.edit = m.newEditor("Suggestion for "+id+" · empty means delete", value, true, func(text string) cmd {
			m.changeComment(id, func(c *review.Comment) error {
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
			m.changeComment(id, func(c *review.Comment) error {
				c.Reply(review.You, text)
				c.Resolved = false
				return nil
			})
		}
		return nil
	})
	m.show(m.cur)
}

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
