package tui

import (
	"fmt"
	"strings"

	"redline/internal/review"
)

func (r *renderer) drawComment(c *review.Comment, w int) []line {
	wr := r.wrapper()
	t := r.t
	w = max(w, minRoom)
	if c.Resolved {
		words := strings.Join(strings.Fields(c.Body), " ")
		if n := len(c.Replies); n > 0 {
			words += " ↳ " + strings.Join(strings.Fields(c.Replies[n-1].Body), " ")
		}
		all := wr.wrap([]span{{"✓ " + c.ID + " resolved  " + words, style{fg: t.note}}}, fixed(1<<20))[0]
		return []line{text(cut(all.String(), w), style{fg: t.note})}
	}
	ink := t.severity(c.Severity)
	bg := color(0)
	if !t.plain {
		bg = t.ground.mix(ink, 0.09)
	}
	var out []line
	put := func(ps ...span) {
		for _, l := range wr.wrap(ps, fixed(w-3)) {
			full := text("▍", style{fg: ink, bg: bg})
			full.add(" ", style{bg: bg})
			for _, s := range l.spans {
				if s.st.bg == 0 {
					s.st.bg = bg
				}
				full.add(s.text, s.st)
			}
			full.add(strings.Repeat(" ", max(w-full.w, 0)), style{bg: bg})
			out = append(out, full)
		}
	}
	body := func(lead []span, s string) {
		for i, l := range strings.Split(s, "\n") {
			if i > 0 {
				lead = append(lead, span{"\n", style{}})
			}
			lead = append(lead, r.inline(l, style{fg: t.text})...)
		}
		put(lead...)
	}

	kind := c.Severity
	if c.Suggest != nil && c.Body == "" {
		kind = "suggestion"
	}
	meta := "  " + c.ID
	if c.Author != review.You {
		meta += " by " + c.Author
	}
	if c.End > c.Start {
		meta += fmt.Sprintf(", lines %d-%d", c.Start, c.End)
	} else {
		meta += fmt.Sprintf(", line %d", c.Start)
	}
	if age := review.Age(c.At); age != "now" {
		meta += ", " + age
	}
	if !c.Sent {
		meta += ", not sent yet"
	} else if c.Author == review.You {
		meta += ", sent"
	}
	put(span{capitalize(kind), style{fg: ink, attr: bold}}, span{meta, style{fg: t.note}})

	now := c.Quote
	if c.Anchor != "" {
		now = c.Anchor
	}
	applied := c.Suggest != nil && now == *c.Suggest && c.Anchor != ""
	switch {
	case c.Lost:
		quote, _, more := strings.Cut(now, "\n")
		if more {
			quote += " …"
		}
		put(span{"⚠ This text is gone from the file: ", style{fg: t.amber}}, span{quote, style{fg: t.muted}})
	case applied:
		put(span{"✓ The suggestion is in the file now.", style{fg: t.green}})
	case c.Anchor != "":
		put(span{"The text changed since this comment.", style{fg: t.note, attr: italic}})
	}
	if c.Body != "" {
		body(nil, c.Body)
	}
	if c.Suggest != nil && !applied {
		var ps []span
		for _, op := range review.WordDiff(now, *c.Suggest) {
			words, st := strings.Join(op.Text, ""), style{fg: t.muted}
			switch op.Kind {
			case review.Added:
				st = style{fg: t.green}
			case review.Removed:
				st = style{fg: t.red.mix(t.ground, 0.2), attr: strike}
				if words == now && *c.Suggest != "" {
					words += "\n"
				}
			}
			ps = append(ps, span{words, st})
		}
		put(ps...)
	}
	for _, p := range c.Replies {
		who := style{fg: t.link, attr: bold}
		if p.Author == review.You {
			who.fg = t.muted
		}
		body([]span{{"↳ " + p.Author + "  ", who}}, p.Body)
	}
	return out
}
