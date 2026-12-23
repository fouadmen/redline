package tui

import (
	"slices"
	"strings"

	"redline/internal/diagram"
	"redline/internal/mdparse"
)

var languagesOfDrawings = []string{"", "text", "txt", "ascii", "plain", "plaintext", "diagram", "art"}

type artist struct {
	draw, drawTurned func(src string, maxW int) (*diagram.Canvas, error)
}

func artistFor(b *mdparse.Block) (a artist, ok bool) {
	switch strings.ToLower(b.Lang) {
	case "mermaid", "mmd":
		return artist{diagram.Mermaid, diagram.TurnedMermaid}, true
	case "dot", "graphviz", "gv":
		return artist{diagram.Dot, diagram.TurnedDot}, true
	}
	return artist{}, false
}

func isDiagram(b *mdparse.Block) bool {
	_, ok := artistFor(b)
	return ok
}

func isDrawing(b *mdparse.Block) bool {
	return b.Kind == mdparse.KCode && (isDiagram(b) || slices.Contains(languagesOfDrawings, strings.ToLower(b.Lang)) && hasLineArt(b.Code))
}

func hasLineArt(code []string) bool {
	return slices.ContainsFunc(code, func(l string) bool {
		return strings.Contains(l, "--") || strings.Contains(l, "==") || strings.Contains(l, "\xe2\x94") || strings.Contains(l, "\xe2\x95")
	})
}

func (r *renderer) drawDrawing(b *mdparse.Block, wide int) (lines []line, isDrawn bool) {
	asCode := func() []line {
		indent := r.wide - wide
		return r.drawCode(b, innerRoom{indent, max(r.room-indent, minRoom), wide})
	}
	if artist, ok := artistFor(b); ok {
		c, err := artist.draw(strings.Join(b.Code, "\n"), wide)
		if err == nil {
			return r.canvas(c, wide), true
		}
		why := span{"This diagram is shown as text: " + clean(err.Error()), style{fg: r.t.note, attr: italic}}
		return append(asCode(), r.wrap([]span{why}, wide)...), false
	}
	if c, ok := diagram.ASCII(cleanLines(b.Code)); ok {
		return r.canvas(c, wide), true
	}
	return asCode(), false
}

func cleanLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = clean(l)
	}
	return out
}

func hasBoxes(lines []line) bool {
	return slices.ContainsFunc(lines, func(l line) bool {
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
