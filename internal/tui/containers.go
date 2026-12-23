package tui

import (
	"strings"

	"redline/internal/mdparse"
)

type folds map[string]bool

func (f folds) isClosed(slug string, closedAtFirst bool) bool {
	if closed, chosen := f[slug]; chosen {
		return closed
	}
	return closedAtFirst
}

func (r *renderer) isClosed(slug string, closedAtFirst bool) bool {
	return !r.opens && r.folds.isClosed(slug, closedAtFirst)
}

func foldOf(b *mdparse.Block) (slug string, closedAtFirst, ok bool) {
	switch b.Kind {
	case mdparse.KModule:
		return b.Slug, true, true
	case mdparse.KOpen:
		if c := b.Path[len(b.Path)-1]; c.Kind == mdparse.CFold {
			return c.Box.Slug, c.Box.Closed, true
		}
	}
	return "", false, false
}

type calloutLook struct {
	icon, name string
	ink        color
}

func (t *theme) callout(name string) calloutLook {
	switch name {
	case "tip", "hint", "success", "check", "done":
		return calloutLook{"✦", capitalize(name), t.green}
	case "important", "todo", "abstract", "summary", "tldr", "example":
		return calloutLook{"◆", capitalize(name), t.violet}
	case "warning", "attention", "question", "help", "faq", "deprecated":
		return calloutLook{"▲", capitalize(name), t.amber}
	case "caution", "danger", "error", "bug", "failure", "fail", "missing":
		return calloutLook{"■", capitalize(name), t.red}
	case "quote", "cite", "secondary":
		return calloutLook{"❝", capitalize(name), t.muted}
	case "", "alert", "callout", "admonition":
		return calloutLook{"●", "Note", t.link}
	}
	return calloutLook{"●", capitalize(name), t.link}
}

func (r *renderer) containerInk(c *mdparse.Cont) color {
	t := r.t
	switch {
	case c.Kind == mdparse.CQuote:
		return t.violet.mix(t.ground, 0.25)
	case c.Kind == mdparse.CCallout:
		return t.callout(c.Box.Name).ink
	case c.Kind == mdparse.CFold && c.Box.Name != "details":
		return t.callout(c.Box.Name).ink
	}
	return t.faint.mix(t.muted, 0.35)
}

func (r *renderer) prefix(b *mdparse.Block, firstLine bool) line {
	var l line
	itemDepth := 0
	for i := range b.Path {
		c := &b.Path[i]
		ownTitle := firstLine && i == len(b.Path)-1 && b.Kind == mdparse.KOpen
		ink := r.containerInk(c)
		switch c.Kind {
		case mdparse.CQuote, mdparse.CCallout:
			l.add("▍ ", style{fg: ink})
		case mdparse.CFold, mdparse.CBox:
			mark := "│ "
			if ownTitle {
				mark = r.openerMark(c)
			}
			l.add(mark, style{fg: ink})
		case mdparse.CItem:
			mark, st := r.itemMark(c, itemDepth)
			itemDepth++
			l.addMarker(mark, st, firstLine && c.First)
		case mdparse.CFootnote:
			l.addMarker(r.noteNumber(c.Box.Name), style{fg: r.t.link, attr: bold}, firstLine && c.First)
		case mdparse.CDefinition:
			l.add("    ", style{})
		}
	}
	if b.Kind == mdparse.KModule {
		l.addMarker(foldMark(r.folds.isClosed(b.Slug, true)), style{fg: r.t.muted}, firstLine)
	}
	return l
}

func (l *line) addMarker(mark string, st style, visible bool) {
	if !visible {
		mark = strings.Repeat(" ", width(mark))
	}
	l.add(mark, st)
	l.add(" ", style{})
}

func foldMark(closed bool) string {
	if closed {
		return "▸"
	}
	return "▾"
}

func (r *renderer) openerMark(c *mdparse.Cont) string {
	if c.Kind == mdparse.CFold {
		return foldMark(r.isClosed(c.Box.Slug, c.Box.Closed)) + " "
	}
	return "▪ "
}

func (r *renderer) itemMark(c *mdparse.Cont, depth int) (string, style) {
	t := r.t
	switch {
	case c.Task == mdparse.TaskDone:
		return "✓", style{fg: t.green}
	case c.Task == mdparse.TaskOpen:
		return "○", style{fg: t.amber}
	case len(c.Marker) > 1:
		return c.Marker, style{fg: t.gold}
	}
	return []string{"•", "◦", "▪"}[depth%3], style{fg: t.gold}
}

func (r *renderer) titleSpans(b *mdparse.Block) []span {
	t := r.t
	c := &b.Path[len(b.Path)-1]
	st := style{fg: t.bright, attr: bold}
	switch c.Kind {
	case mdparse.CCallout, mdparse.CFold:
		if c.Kind == mdparse.CFold && c.Box.Name == "details" {
			break
		}
		look := t.callout(c.Box.Name)
		st.fg = look.ink
		if b.Text == "" {
			return []span{{look.icon + " " + look.name, st}}
		}
		return append([]span{{look.icon + " ", st}}, r.inline(b.Text, st)...)
	case mdparse.CBox:
		if b.Text == "" {
			return []span{{"‹" + clean(c.Box.Name) + "›", style{fg: t.violet, attr: bold}}}
		}
	}
	spans := r.inline(b.Text, st)
	if b.URL != "" {
		spans = append(spans, span{"  ↗", style{fg: t.link, link: r.links.id(b.URL)}})
	}
	return spans
}

func (r *renderer) barsBetween(above, below *mdparse.Block) line {
	shared := mdparse.Block{Path: make([]mdparse.Cont, 0, len(below.Path))}
	for i, c := range below.Path {
		if i >= len(above.Path) || above.Path[i].ID != c.ID {
			break
		}
		shared.Path = append(shared.Path, c)
	}
	return r.prefix(&shared, false)
}

func isTitleOf(title, b *mdparse.Block) bool {
	depth := len(title.Path) - 1
	return title.Kind == mdparse.KOpen && len(b.Path) > depth && b.Path[depth].ID == title.Path[depth].ID
}

func gapBetween(above, below *mdparse.Block) int {
	switch {
	case below.Kind == mdparse.KHeading && below.Level <= 2:
		return 2
	case above.Kind == mdparse.KTerm, isTitleOf(above, below):
		return 0
	case below.Kind == mdparse.KListItem && len(below.Path) > 0 && len(above.Path) > 0 && below.Start <= above.End+1:
		return 0
	}
	return 1
}
