package diagram

import (
	"cmp"
	"strconv"
	"strings"
)

func applyColors(g *graph, classes, styles map[string][2]uint32) {
	put := func(n *node, col [2]uint32) {
		n.bg, n.fg = cmp.Or(col[0], n.bg), cmp.Or(col[1], n.fg)
	}
	for _, n := range g.nodes {
		put(n, classes["default"])
		for _, c := range n.classes {
			put(n, classes[c])
		}
		put(n, styles[n.id])
	}
}

func strokeColor(style string) uint32 {
	for part := range strings.SplitSeq(style, ",") {
		if key, value, ok := strings.Cut(part, ":"); ok && strings.TrimSpace(key) == "stroke" {
			return color(strings.TrimRight(strings.TrimSpace(value), ";"))
		}
	}
	return 0
}

func (f *flow) applyLinkStyles() {
	for _, l := range f.linkStyles {
		which, style, _ := strings.Cut(l, " ")
		col := strokeColor(strings.TrimRight(style, "; "))
		if col == 0 {
			continue
		}
		if which == "default" {
			for _, e := range f.g.edges {
				e.lineColor = cmp.Or(e.lineColor, col)
			}
			continue
		}
		for _, n := range strings.Split(which, ",") {
			if i, err := strconv.Atoi(n); err == nil && i >= 0 && i < len(f.g.edges) {
				f.g.edges[i].lineColor = col
			}
		}
	}
}
