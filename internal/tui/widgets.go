package tui

import (
	"strings"
)

// editor is the box for writing a comment.
type editor struct {
	title string
	hints []hint
	f     *field
	multi bool   // Enter adds a line. Otherwise it saves.
	start string // to notice unsaved text
	armed bool   // Esc was pressed once
	save  func(text string) cmd
	tab   func() cmd // optional
	w     int        // columns for text, as last drawn
}

func (m *model) newEditor(title, value string, multi bool, save func(string) cmd) *editor {
	e := &editor{title: title, f: newField(value, false), multi: multi, start: value, save: save, w: 60}
	if multi {
		e.hints = []hint{{"ctrl+s", "save"}, {"enter", "new line"}, {"esc", "cancel"}}
	} else {
		e.hints = []hint{{"enter", "save"}, {"shift+enter", "new line"}, {"esc", "cancel"}}
	}
	return e
}

func (e *editor) changed() bool { return strings.TrimSpace(e.value()) != strings.TrimSpace(e.start) }
func (e *editor) value() string { return strings.TrimRight(e.f.String(), " \n") }

// height is how many rows of text to show.
func (e *editor) height(h int) int {
	want := 3
	if e.multi {
		want = 6
	}
	return max(min(max(len(e.f.rows(e.w))+1, want), h/2, h-8), 1)
}

// choice is one row of a picker.
type choice struct {
	title, detail string
	st            style
	do            func() cmd
}

// picker is a list that narrows as you type.
type picker struct {
	title  string
	f      *field
	all    []choice
	shown  []int
	cur    int
	top    int
	moved  func(i int) // called with each choice passed over, to show it
	cancel func()
}

func newPicker(title string, all []choice, cur int) *picker {
	p := &picker{title: title, f: newField("", true), all: all}
	p.filter()
	p.cur = min(max(cur, 0), max(len(all)-1, 0))
	return p
}

func (p *picker) filter() {
	p.shown, p.cur, p.top = nil, 0, 0
	words := strings.Fields(strings.ToLower(p.f.String()))
next:
	for i, c := range p.all {
		text := strings.ToLower(c.title + " " + c.detail)
		for _, w := range words {
			if !strings.Contains(text, w) {
				continue next
			}
		}
		p.shown = append(p.shown, i)
	}
}

// key handles a key. It reports whether the picker is finished.
func (p *picker) key(k string) (done bool, c cmd) {
	was := p.cur
	last := max(len(p.shown)-1, 0)
	switch k {
	case "esc", "ctrl+c":
		if p.cancel != nil {
			p.cancel()
		}
		return true, nil
	case "enter":
		if len(p.shown) == 0 {
			return false, nil
		}
		return true, p.all[p.shown[p.cur]].do()
	case "up", "ctrl+p", "ctrl+k", "shift+tab":
		p.cur = max(p.cur-1, 0)
	case "down", "ctrl+n", "tab":
		p.cur = min(p.cur+1, last)
	case "pgup":
		p.cur = max(p.cur-10, 0)
	case "pgdown":
		p.cur = min(p.cur+10, last)
	default:
		before := p.f.String()
		p.f.key(k, 1000)
		if p.f.String() != before {
			p.filter()
			was = -1
		}
	}
	if p.moved != nil && p.cur != was && p.cur < len(p.shown) {
		p.moved(p.shown[p.cur])
	}
	return false, nil
}

// confirm asks before something that can't be undone.
type confirm struct {
	text string
	yes  func() cmd
}
