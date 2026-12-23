package tui

import (
	"strings"

	"redline/internal/mdparse"
	"redline/internal/tex"
)

func isFormula(b *mdparse.Block) bool {
	return b.Kind == mdparse.KMath || b.Kind == mdparse.KCode && strings.EqualFold(b.Lang, "math")
}

func (r *renderer) formulaStyle(st style) style {
	if st.fg == r.t.text {
		st.fg = r.t.text.mix(r.t.leaf, 0.6)
	}
	return st
}

func (r *renderer) mathSpan(source string, st style) span {
	formula, err := tex.Inline(source)
	if err != nil {
		return r.chip("$"+source+"$", style{fg: r.t.code, link: st.link})
	}
	return span{formula, r.formulaStyle(st)}
}

func (r *renderer) drawFormula(b *mdparse.Block, room innerRoom) []line {
	box, err := tex.Display(strings.Join(b.Code, "\n"), room.wide)
	why := ""
	switch {
	case err != nil:
		why = err.Error()
	case box.W > room.wide:
		why = "it is wider than the pane"
	}
	if why != "" {
		note := span{"This formula is shown as text: " + clean(why), style{fg: r.t.note, attr: italic}}
		return append(r.drawCode(b, room), r.wrap([]span{note}, room.prose)...)
	}
	lines := make([]line, len(box.Rows))
	for i, row := range box.Rows {
		lines[i] = text(strings.TrimRight(row, " "), r.formulaStyle(r.base()))
		lines[i].w = width(strings.TrimRight(row, " "))
	}
	return behindMargin(lines, max((room.prose-box.W)/2, 0))
}

func behindMargin(lines []line, margin int) []line {
	space := text(strings.Repeat(" ", margin), style{})
	return behind(space, space, lines)
}
