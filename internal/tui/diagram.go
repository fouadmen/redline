package tui

import (
	"slices"
	"strings"

	"redline/internal/diagram"
	"redline/internal/mdparse"
)

var drawn = []string{"", "text", "txt", "ascii", "plain", "plaintext", "diagram", "art"}

func (r *renderer) drawing(b mdparse.Block, wide int) ([]line, string, bool, bool) {
	src := strings.Join(b.Code, "\n")
	lang := strings.ToLower(b.Lang)
	if r.query != "" && strings.Contains(strings.ToLower(src), r.query) {
		return nil, "", false, false
	}
	if lang == "mermaid" {
		c, err := diagram.Mermaid(src, wide)
		if err != nil {
			lines := r.code(b.Code, "mermaid", r.room, wide, r.wrapper())
			return append(lines, r.wrapper().wrap([]span{{"This diagram is shown as text: " + clean(err.Error()), style{fg: r.t.note, attr: italic}}}, fixed(wide))...), "", false, true
		}
		return r.canvas(c, wide), src, false, true
	}
	if slices.Contains(drawn, lang) {
		code := make([]string, len(b.Code))
		for i, l := range b.Code {
			code[i] = clean(l)
		}
		if c, ok := diagram.ASCII(code); ok {
			return r.canvas(c, wide), src, true, true
		}
	}
	return nil, "", false, false
}

func boxed(ls []line, indent int) bool {
	return indent == 0 && slices.ContainsFunc(ls, func(l line) bool {
		return slices.ContainsFunc(l.spans, func(s span) bool { return s.st.bg != 0 || strings.ContainsAny(s.text, "╮┐") })
	})
}

func (r *renderer) canvas(c *diagram.Canvas, wide int) []line {
	out := make([]line, 0, c.H+1)
	show := min(c.W, wide)
	for y := range c.H {
		out = append(out, r.canvasRow(c, y, 0, show))
	}
	if c.W > wide {
		out = append(out, text(cut("This drawing is wider than the pane. Press enter to move around in it.", wide), style{fg: r.t.note, attr: italic}))
	}
	return out
}

func (r *renderer) canvasRow(c *diagram.Canvas, y, from, to int) line {
	var l line
	row := c.Row(y)
	for x := from; x < to; x++ {
		p := row[x]
		st := r.cellStyle(p)
		if c.W > to && x >= to-6 && !r.t.plain {
			st.fg = st.fg.mix(r.t.ground, float64(x-to+7)/7)
		}
		switch {
		case p.Cont:
			if x == from {
				l.add(" ", st)
			}
		case p.Ch == "":
			l.add(" ", st)
		case x+1 == to && x+1 < c.W && row[x+1].Cont:
			l.add(" ", st)
		default:
			l.add(p.Ch, st)
		}
	}
	for n := len(l.spans); n > 0 && l.spans[n-1].st.bg == 0 && strings.TrimRight(l.spans[n-1].text, " ") == ""; n-- {
		l.w -= len(l.spans[n-1].text)
		l.spans = l.spans[:n-1]
	}
	return l
}

func (t *theme) diagramHue(hue int8) color {
	if hue <= 0 {
		return t.muted
	}
	return t.hues[(int(hue)-1)%len(t.hues)]
}

func (r *renderer) cellStyle(p diagram.Cell) style {
	t := r.t
	hue := t.diagramHue(p.Hue)
	own := color(0)
	if p.Bg != 0 {
		own = color(p.Bg)
		hue = own.mix(t.bright, 0.35)
	}
	var st style
	switch p.Role {
	case diagram.Text:
		st.fg = t.text
		if p.HasNodeTint() {
			st.fg = t.bright.mix(hue, 0.15)
		}
	case diagram.Strong:
		st.fg, st.attr = t.bright.mix(hue, 0.5), bold
		if t.plain {
			st.fg = hue
		}
	case diagram.Muted:
		st.fg = t.muted
	case diagram.Border:
		st.fg = hue.mix(t.ground, 0.15)
	case diagram.Line:
		st.fg = hue.mix(t.ground, 0.3)
	case diagram.Arrow:
		st.fg = hue
	case diagram.Label:
		st.fg, st.attr = t.text.mix(t.muted, 0.35), italic
	case diagram.Frame:
		st.fg = t.faint.mix(t.muted, 0.35)
	case diagram.FrameTitle:
		st.fg, st.attr = t.muted.mix(t.bright, 0.25), bold
	}
	if !t.plain {
		switch {
		case own != 0 && p.HasNodeTint():
			st.bg = t.ground.mix(own, 0.3)
		case p.HasNodeTint():
			st.bg = t.ground.mix(t.diagramHue(p.Tint), 0.13)
		case p.Tint == diagram.GroupTint:
			st.bg = t.ground.mix(t.muted, 0.06)
		}
	}
	return st
}
