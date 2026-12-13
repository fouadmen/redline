package tui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"

	"redline/internal/diagram"
	"redline/internal/review"
)

// look is how you like things shown. It is kept between runs.
type look struct {
	Zoom   int    `json:"zoom,omitempty"` // narrows the reading width, in 25 percent steps
	Theme  string `json:"theme"`          // "" picks one that suits the terminal
	Focus  bool   `json:"focus"`          // dim all but what you are reading
	Motion bool   `json:"motion"`
	Light  bool   `json:"light"` // the terminal's background when last asked
}

func (l look) percent() int { return 100 + 25*l.Zoom }

// changeWidth sets the reading width. The size of the text is the terminal's:
// when it changes, the pane resizes and the page reflows.
func (m *model) changeWidth(key string) {
	step := m.look.Zoom
	switch key {
	case "+", "=":
		step = min(step+1, 4)
	case "-":
		step = max(step-1, -1)
	case "0":
		step = 0
	}
	if step != m.look.Zoom {
		m.look.Zoom = step
		mark := m.mark
		m.layout()
		m.mark = mark
		if err := m.look.save(); err != nil {
			m.fail(err)
			return
		}
	}
	m.say("Reading width %d columns   + narrower   - wider   0 reset   Larger text: your terminal's zoom", m.room)
}

func lookFile() string { return filepath.Join(review.StateDir(), "look") }

func loadLook() look {
	l := look{Motion: true}
	if b, err := os.ReadFile(lookFile()); err == nil {
		json.Unmarshal(b, &l)
	}
	l.Zoom = min(max(l.Zoom, -1), 4)
	return l
}

func (l look) save() error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(review.StateDir(), 0o700); err != nil {
		return err
	}
	return os.WriteFile(lookFile(), b, 0o600)
}

// useTheme switches to the theme of the look.
func (m *model) useTheme() {
	name := m.look.Theme
	if name == "" {
		if name = "Lapis"; m.look.Light {
			name = "Celadon"
		}
	}
	for _, t := range themes {
		if t.name == name && t != m.t {
			m.t = t
			m.layout()
		}
	}
}

func (m *model) chooseLook() {
	was := m.look
	var cs []choice
	var looks []look
	cur := 0
	add := func(title, detail string, l look) {
		i := len(looks)
		looks = append(looks, l)
		cs = append(cs, choice{title: title, detail: detail, do: func() cmd {
			m.look = looks[i]
			m.useTheme()
			m.try(m.look.save())
			return nil
		}})
	}
	for _, t := range themes {
		if t == m.t {
			cur = len(cs)
		}
		l := m.look
		l.Theme = t.name
		add(t.name, t.about, l)
	}
	l := m.look
	l.Theme = ""
	add("Automatic", "Lapis in the dark, Celadon in the light", l)
	l = m.look
	l.Focus = !l.Focus
	add(map[bool]string{true: "Spotlight: turn off", false: "Spotlight: turn on"}[m.look.Focus], "dims all but what you are reading", l)
	l = m.look
	l.Motion = !l.Motion
	add(map[bool]string{true: "Smooth scrolling: turn off", false: "Smooth scrolling: turn on"}[m.look.Motion], "", l)
	m.pick = newPicker("Look", cs, cur)
	m.pick.moved = func(i int) { // see it before you choose it
		m.look = looks[i]
		m.useTheme()
	}
	m.pick.cancel = func() {
		m.look = was
		m.useTheme()
	}
}

// program is something to run in the foreground, such as an editor.
type program struct {
	cmd  *exec.Cmd
	then func(error) after
}

func (p *program) run() error {
	p.cmd.Stdin, p.cmd.Stdout, p.cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return p.cmd.Run()
}

// zoom shows one drawing on the whole screen, to move around in.
type zoom struct {
	src    string
	art    bool
	c      *diagram.Canvas
	x, y   int
	turned int // which way it is laid out
}

func (m *model) openZoom(u unit) {
	z := &zoom{src: u.diagram, art: u.art}
	if z.lay(max(m.w-2, 1)); z.c == nil {
		return
	}
	m.zoom = z
}
