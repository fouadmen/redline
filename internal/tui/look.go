package tui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"redline/internal/diagram"
	"redline/internal/review"
)

type look struct {
	Zoom   int    `json:"zoom,omitempty"`
	Theme  string `json:"theme"`
	Focus  bool   `json:"focus"`
	Motion bool   `json:"motion"`
	Light  bool   `json:"light"`
}

func (l look) percent() int { return 100 + 25*l.Zoom }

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
		m.reflowSelection()
		if err := m.look.save(); err != nil {
			m.fail(err)
			return
		}
	}
	m.say("Reading width %d columns   + narrower   - wider   0 reset   Larger text: your terminal's zoom", m.room)
}

func lookFile() string { return filepath.Join(review.StateDir(), "look") }

func loadLook() look {
	defaults := look{Motion: true}
	l := defaults
	b, err := os.ReadFile(lookFile())
	if err != nil || json.Unmarshal(b, &l) != nil {
		return defaults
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
	m.pick.moved = func(i int) {
		m.look = looks[i]
		m.useTheme()
	}
	m.pick.cancel = func() {
		m.look = was
		m.useTheme()
	}
}

type program struct {
	cmd  *exec.Cmd
	then func(error) after
}

func (p *program) run(in *os.File) error {
	p.cmd.Stdin, p.cmd.Stdout, p.cmd.Stderr = in, os.Stdout, os.Stderr
	return p.cmd.Run()
}

type zoom struct {
	src    string
	artist artist
	c      *diagram.Canvas
	x, y   int
	turned bool
}

func (m *model) openZoom(u *unit) {
	z := &zoom{src: strings.Join(u.block.Code, "\n")}
	z.artist, _ = artistFor(u.block)
	if z.lay(max(m.w-2, 1)); z.c == nil {
		return
	}
	m.zoom = z
}
