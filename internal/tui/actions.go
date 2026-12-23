package tui

import "strings"

func (m *model) chooseAction() {
	var choices []choice
	for _, group := range m.helpGroups() {
		for _, k := range group.keys {
			if k.key == "" || strings.Contains(k.key, " ") || k.key == ":" {
				continue
			}
			key := k.key
			choices = append(choices, choice{title: capitalize(k.what), detail: group.title + "  " + key, do: func() cmd {
				m.pick = nil
				return m.key(key)
			}})
		}
	}
	m.pick = newPicker("Actions", choices, 0)
}

type helpGroup struct {
	title string
	keys  []hint
}

func (m *model) helpGroups() []helpGroup {
	if m.path != "" {
		return helpKeys
	}
	var groups []helpGroup
	for _, g := range helpKeys {
		switch g.title {
		case "Comment", "Finish":
			continue
		case "Files":
			g = helpGroup{"Standard input", []hint{{"J K", "select several blocks"}, {"y", "copy text"}, {"q", "quit without saving"}}}
		case "See more":
			g.keys = withoutKeys(g.keys, "D", ") (")
		}
		groups = append(groups, g)
	}
	return groups
}

func withoutKeys(keys []hint, unwanted ...string) []hint {
	var kept []hint
next:
	for _, k := range keys {
		for _, u := range unwanted {
			if k.key == u {
				continue next
			}
		}
		kept = append(kept, k)
	}
	return kept
}
