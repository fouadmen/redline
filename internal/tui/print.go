package tui

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"redline/internal/mdparse"
)

type PrintOptions struct {
	Name  string
	Width int
	Theme string
	Plain bool
}

func Print(out io.Writer, src string, o PrintOptions) error {
	theme, err := findTheme(o.Theme)
	if err != nil {
		return err
	}
	if o.Plain {
		theme = themes[len(themes)-1]
	}
	var links linkTable
	r := &renderer{doc: mdparse.ParseFile(o.Name, src), t: theme, room: min(proseWidth(o.Width), o.Width), wide: o.Width, links: &links, opens: true}
	p := &printer{out: bufio.NewWriter(out), screen: screen{links: &links}, plain: o.Plain}
	above := noBlock
	var units []unit
	for i := range r.doc.Blocks {
		units = r.measure(units[:0], i, false)
		for k := range units {
			if r.doc.Blocks[i].Kind == mdparse.KModule && units[k].row == moduleBody {
				continue
			}
			if above != noBlock && above != i {
				for range gapBetween(&r.doc.Blocks[above], &r.doc.Blocks[i]) {
					p.line(r.barsBetween(&r.doc.Blocks[above], &r.doc.Blocks[i]))
				}
			}
			above = i
			for _, l := range r.draw(&units[k]) {
				p.line(l)
			}
		}
	}
	return p.out.Flush()
}

func findTheme(name string) (*theme, error) {
	if name == "" {
		return themes[0], nil
	}
	var names []string
	for _, t := range themes {
		if strings.EqualFold(t.name, name) {
			return t, nil
		}
		names = append(names, t.name)
	}
	return nil, fmt.Errorf("there is no theme %q. Choose from %s", name, strings.Join(names, ", "))
}

type printer struct {
	out    *bufio.Writer
	screen screen
	plain  bool
	buffer []byte
}

func (p *printer) line(l line) {
	if p.plain {
		_, _ = p.out.WriteString(strings.TrimRight(strings.ReplaceAll(l.String(), string(inlineCodePadding), ""), " "))
		_ = p.out.WriteByte('\n')
		return
	}
	var current style
	b := p.buffer[:0]
	for _, s := range l.spans {
		b = p.screen.sgr(b, &current, s.st)
		b = append(b, strings.ReplaceAll(s.text, string(inlineCodePadding), " ")...)
	}
	b = p.screen.sgr(b, &current, style{})
	p.buffer = append(b, '\n')
	_, _ = p.out.Write(p.buffer)
}
