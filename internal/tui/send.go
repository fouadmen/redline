package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"redline/internal/review"
	"redline/internal/rex"
)

func (m *model) saveReview() {
	if len(m.rev.Open()) == 0 {
		m.say("There are no open comments to export.")
		return
	}
	if name, err := m.rev.Save(m.src); err != nil {
		m.fail(err)
	} else {
		m.say("Saved %s.", m.rel(name))
	}
}

func (m *model) copy(text string) { fmt.Fprint(m.out, ansi.SetSystemClipboard(text)) }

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

func (m *model) compose(to, note string, other func() cmd, deliver func(text string, done func(error) cmd) cmd) {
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
