package diagram

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var rePie = regexp.MustCompile(`^"([^"]*)"\s*:\s*([\d.]+)$`)

func drawPie(lines []string, maxW int) (*Canvas, error) {
	type slice struct {
		name string
		v    float64
	}
	var ss []slice
	title, sum, names := "", 0.0, 0
	for i, l := range lines {
		if i == 0 {
			l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(l, "pie")), "showData"))
		}
		if t, ok := strings.CutPrefix(l, "title"); ok {
			title = label(t)
			continue
		}
		if l == "" {
			continue
		}
		m := rePie.FindStringSubmatch(l)
		if m == nil {
			return nil, fmt.Errorf("can't read %q", l)
		}
		v, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return nil, fmt.Errorf("can't read %q", l)
		}
		ss = append(ss, slice{label(m[1]), v})
		sum += v
		names = max(names, width(label(m[1])))
	}
	if len(ss) == 0 || sum == 0 {
		return nil, errors.New("this chart has no values")
	}
	names = min(names, max(maxW/2, 8))
	bar := max(min(maxW-names-18, 48), 8)
	y := 0
	if title != "" {
		y = 2
	}
	c := newCanvas(names+bar+18, y+len(ss)*2-1)
	c.text(0, 0, cut(title, c.W), Strong, 0)
	for i, s := range ss {
		hue := int8(i%Hues) + 1
		c.text(names-width(cut(s.name, names)), y, cut(s.name, names), Text, hue)
		eighths := int(s.v/sum*float64(bar*8) + 0.5)
		for x := range bar {
			switch n := min(max(eighths-x*8, 0), 8); n {
			case 0:
				c.put(names+2+x, y, "·", Muted, 0)
			default:
				c.put(names+2+x, y, string([]rune("▏▎▍▌▋▊▉█")[n-1]), Arrow, hue)
			}
		}
		c.text(names+bar+4, y, fmt.Sprintf("%5.1f%%  %s", s.v/sum*100, strconv.FormatFloat(s.v, 'f', -1, 64)), Label, hue)
		y += 2
	}
	return c, nil
}

func mindmapText(t string) string {
	if i := strings.Index(t, ":::"); i > 0 {
		t = strings.TrimSpace(t[:i])
	}
	for _, b := range [...][2]string{{"))", "(("}, {")", "("}} {
		if j := strings.Index(t, b[0]); j >= 0 && strings.HasSuffix(t[j+len(b[0]):], b[1]) {
			return t[j+len(b[0]) : len(t)-len(b[1])]
		}
	}
	for _, b := range brackets {
		if j := strings.Index(t, b.open); j >= 0 && strings.HasSuffix(t[j+len(b.open):], b.close) {
			return t[j+len(b.open) : len(t)-len(b.close)]
		}
	}
	return t
}

func drawMindmap(src string) (*Canvas, error) {
	type item struct {
		depth int
		text  string
	}
	var items []item
	var indents []int
	for i, l := range indentedLines(src) {
		t := strings.TrimSpace(l)
		if t == "mindmap" && i == 0 || strings.HasPrefix(t, "::") {
			continue
		}
		in := len(l) - len(strings.TrimLeft(l, " \t"))
		for len(indents) > 0 && indents[len(indents)-1] >= in {
			indents = indents[:len(indents)-1]
		}
		indents = append(indents, in)
		items = append(items, item{len(indents) - 1, strings.ReplaceAll(label(mindmapText(t)), "\n", " ")})
	}
	if len(items) == 0 {
		return nil, errors.New("this diagram is empty")
	}
	w := 0
	for _, it := range items {
		w = max(w, it.depth*4+width(it.text)+2)
	}
	c := newCanvas(w, len(items))
	hue := int8(0)
	for y, it := range items {
		if it.depth == 1 {
			hue = hue%Hues + 1
		}
		for d := 1; d <= it.depth; d++ {
			more := false
			for _, next := range items[y+1:] {
				if next.depth < d {
					break
				}
				if next.depth == d {
					more = true
					break
				}
			}
			x := (d - 1) * 4
			switch {
			case d == it.depth && more:
				c.text(x, y, "├── ", Line, hue)
			case d == it.depth:
				c.text(x, y, "╰── ", Line, hue)
			case more:
				c.text(x, y, "│", Line, hue)
			}
		}
		role := Text
		if it.depth <= 1 {
			role = Strong
		}
		c.text(it.depth*4, y, it.text, role, hue)
	}
	return c, nil
}
