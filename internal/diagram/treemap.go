package diagram

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
)

const (
	mostTreeNodes     = 500
	deepestTree       = 12
	widestTreemap     = 100
	shortestTreemap   = 12
	tallestTreemap    = 40
	cellHeightToWidth = 2.2
)

type treeNode struct {
	name     string
	value    float64
	leaf     bool
	depth    int
	children []int
}

type valueStyle struct {
	prefix   string
	grouped  bool
	decimals int
	percent  bool
}

type treemap struct {
	title  string
	nodes  []treeNode
	roots  []int
	style  valueStyle
	values bool
}

func readValueStyle(spec string) valueStyle {
	style := valueStyle{grouped: true, decimals: -1}
	if spec == "" || spec == "$0,0" {
		if spec != "" {
			style.prefix = "$"
		}
		return style
	}
	if rest, ok := strings.CutPrefix(spec, "$"); ok {
		style.prefix, spec = "$", rest
	}
	spec, style.grouped = strings.CutPrefix(spec, ",")
	if rest, ok := strings.CutPrefix(spec, "."); ok {
		n, kind, ok := leadingDigits(rest, 1, 1)
		if ok && (kind == "f" || kind == "%") {
			style.decimals, style.percent = n, kind == "%"
		}
	}
	return style
}

func (s valueStyle) format(v float64) string {
	if s.percent {
		v *= 100
	}
	text := shortNumber(v)
	if s.decimals >= 0 {
		text = strconv.FormatFloat(v, 'f', s.decimals, 64)
	}
	if s.grouped && !strings.ContainsAny(text, "e") {
		whole, fraction, _ := strings.Cut(text, ".")
		for i := len(whole) - 3; i > 0; i -= 3 {
			whole = whole[:i] + "," + whole[i:]
		}
		if text = whole; fraction != "" {
			text += "." + fraction
		}
	}
	if s.percent {
		text += "%"
	}
	return s.prefix + text
}

func plainValue(s string) (float64, bool) {
	whole, _, _ := strings.Cut(strings.TrimSuffix(s, ","), ".")
	groups := strings.Split(whole, ",")
	for i, g := range groups {
		if i > 0 && len(g) != 3 || i == 0 && len(groups) > 1 && len(g) > 3 {
			return 0, false
		}
	}
	if strings.ContainsFunc(s, func(r rune) bool { return r != ',' && r != '.' && (r < '0' || r > '9') }) {
		return 0, false
	}
	v, ok := finiteNumber(strings.ReplaceAll(s, ",", ""))
	return v, ok && v < 1e300
}

func readTreeRow(s string) (node treeNode, ok bool) {
	if s == "" || s[0] != '"' && s[0] != '\'' {
		return node, false
	}
	end := strings.IndexByte(s[1:], s[0])
	if end < 0 {
		return node, false
	}
	node.name = chartLabel(s[1 : end+1])
	rest := strings.TrimSpace(s[end+2:])
	rest, class, styled := strings.Cut(rest, ":::")
	if styled && (class == "" || strings.ContainsAny(class, " \t:")) {
		return node, false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return node, true
	}
	if rest[0] != ':' && rest[0] != ',' {
		return node, false
	}
	node.leaf = true
	node.value, ok = plainValue(strings.TrimSpace(rest[1:]))
	return node, ok
}

func parseTreemap(src string) (*treemap, error) {
	front, lines, err := frontMatterAndLines(src)
	if err != nil {
		return nil, err
	}
	t := &treemap{title: frontTitle(front), style: readValueStyle(frontValue(front, "valueFormat")), values: frontValue(front, "showValues") != "false"}
	if len(lines) == 0 {
		return nil, errors.New("this treemap is empty")
	}
	if header := strings.TrimRight(lines[0].text, ":;"); header != "treemap" && header != "treemap-beta" {
		return nil, cantRead(lines[0].text)
	}
	type open struct{ node, indent int }
	var sections []open
	for i := 1; i < len(lines); i++ {
		if last, found, err := skipAccessible(lines, i); err != nil {
			return nil, err
		} else if found {
			i = last
			continue
		}
		l := uncomment(lines[i].text)
		switch word, rest := firstWord(l); {
		case word == "title":
			t.title = chartLabel(rest)
			continue
		case word == "classDef" && rest != "":
			continue
		}
		node, ok := readTreeRow(l)
		if !ok {
			return nil, cantRead(l)
		}
		for len(sections) > 0 && sections[len(sections)-1].indent >= lines[i].indent {
			sections = sections[:len(sections)-1]
		}
		node.depth = len(sections)
		id := len(t.nodes)
		t.nodes = append(t.nodes, node)
		if len(sections) == 0 {
			t.roots = append(t.roots, id)
		} else {
			parent := &t.nodes[sections[len(sections)-1].node]
			parent.children = append(parent.children, id)
		}
		if !node.leaf {
			sections = append(sections, open{id, lines[i].indent})
		}
		if len(t.nodes) > mostTreeNodes || len(sections) > deepestTree {
			return nil, errTooBig
		}
	}
	if len(t.nodes) == 0 {
		return nil, errors.New("this treemap is empty")
	}
	for i := len(t.nodes) - 1; i >= 0; i-- {
		for _, child := range t.nodes[i].children {
			t.nodes[i].value += t.nodes[child].value
		}
	}
	return t, nil
}

func (t *treemap) valueText(node int) string {
	if !t.values {
		return ""
	}
	return t.style.format(t.nodes[node].value)
}

type treeTile struct {
	x, y, w, h int
	section    bool
	lines      []string
	value      string
	hue        int8
}

type tiler struct {
	t     *treemap
	tiles []treeTile
}

func (b *tiler) split(nodes []int, x, y, w, h int, hue int8) bool {
	if len(nodes) == 1 {
		return b.place(nodes[0], x, y, w, h, hue)
	}
	total := 0.0
	for _, n := range nodes {
		total += b.t.nodes[n].value
	}
	cut, before := 1, b.t.nodes[nodes[0]].value
	for cut < len(nodes)-1 && math.Abs(before+b.t.nodes[nodes[cut]].value-total/2) < math.Abs(before-total/2) {
		before += b.t.nodes[nodes[cut]].value
		cut++
	}
	share := before / total
	kept := len(b.tiles)
	wide := float64(w) >= cellHeightToWidth*float64(h)
	for _, sideBySide := range [2]bool{wide, !wide} {
		x1, y1, w1, h1 := x, y, w, h
		x2, y2, w2, h2 := x, y, w, h
		if sideBySide {
			w1 = int(math.Round(float64(w) * share))
			x2, w2 = x+w1, w-w1
		} else {
			h1 = int(math.Round(float64(h) * share))
			y2, h2 = y+h1, h-h1
		}
		if b.split(nodes[:cut], x1, y1, w1, h1, hue) && b.split(nodes[cut:], x2, y2, w2, h2, hue) {
			return true
		}
		b.tiles = b.tiles[:kept]
	}
	return false
}

func (t *treemap) largestFirst(nodes []int) []int {
	sorted := slices.Clone(nodes)
	slices.SortStableFunc(sorted, func(a, b int) int { return cmp.Compare(t.nodes[b].value, t.nodes[a].value) })
	return sorted
}

func (b *tiler) place(id, x, y, w, h int, hue int8) bool {
	node := &b.t.nodes[id]
	if w < 3 || h < 3 || node.value <= 0 {
		return false
	}
	tile := treeTile{x: x, y: y, w: w, h: h, hue: hue, value: b.t.valueText(id)}
	if !node.leaf {
		title := strings.TrimSpace(node.name + "  " + tile.value)
		if width(title) > w-4 || len(node.children) == 0 {
			return false
		}
		tile.section, tile.lines = true, []string{node.name}
		b.tiles = append(b.tiles, tile)
		return b.split(b.t.largestFirst(node.children), x+1, y+1, w-2, h-2, hue)
	}
	room, rows := w-2, h-2
	tile.lines = wrap(node.name, room)
	need := len(tile.lines)
	if tile.value != "" {
		need++
	}
	if longestWord(node.name) > room || width(tile.value) > room || need > rows {
		joined := strings.TrimSpace(node.name + "  " + tile.value)
		if strings.Contains(node.name, "\n") || width(joined) > room {
			return false
		}
		tile.lines, tile.value = []string{joined}, ""
	}
	b.tiles = append(b.tiles, tile)
	return true
}

func (t *treemap) tile(w int) ([]treeTile, int, bool) {
	total := 0.0
	for _, root := range t.roots {
		total += t.nodes[root].value
	}
	if total <= 0 {
		return nil, 0, false
	}
	b := &tiler{t: t}
	roots := t.largestFirst(t.roots)
	for h := max(shortestTreemap, w/7); h <= tallestTreemap; h++ {
		b.tiles = b.tiles[:0]
		if len(roots) == 1 {
			if b.place(roots[0], 0, 0, w, h, 1) {
				return b.tiles, h, true
			}
			continue
		}
		if b.splitRoots(roots, 0, 0, w, h) {
			return b.tiles, h, true
		}
	}
	return nil, 0, false
}

func (b *tiler) splitRoots(roots []int, x, y, w, h int) bool {
	if !b.split(roots, x, y, w, h, 0) {
		return false
	}
	next := 0
	for i := range b.tiles {
		if tile := &b.tiles[i]; tile.hue == 0 {
			if tile.section || next == 0 {
				next++
			}
			tile.hue = hueAt(next - 1)
		}
	}
	return true
}

func (c *Canvas) frame(x0, y0, x1, y1 int, role Role, hue int8) {
	for x := x0 + 1; x < x1; x++ {
		c.put(x, y0, "─", role, hue)
		c.put(x, y1, "─", role, hue)
	}
	for y := y0 + 1; y < y1; y++ {
		c.put(x0, y, "│", role, hue)
		c.put(x1, y, "│", role, hue)
	}
	c.put(x0, y0, "╭", role, hue)
	c.put(x1, y0, "╮", role, hue)
	c.put(x0, y1, "╰", role, hue)
	c.put(x1, y1, "╯", role, hue)
}

func (c *Canvas) drawTile(tile treeTile) {
	x1, y1 := tile.x+tile.w-1, tile.y+tile.h-1
	c.frame(tile.x, tile.y, x1, y1, Border, tile.hue)
	if tile.section {
		x := tile.x + 2
		x += c.text(x, tile.y, " "+tile.lines[0]+" ", Strong, tile.hue)
		if tile.value != "" {
			c.text(x, tile.y, " "+tile.value+" ", Muted, 0)
		}
		return
	}
	c.tint(tile.x+1, tile.y+1, x1-1, y1-1, tile.hue, 0)
	rows := len(tile.lines)
	if tile.value != "" {
		rows++
	}
	y := tile.y + 1 + (tile.h-2-rows)/2
	for _, l := range tile.lines {
		c.center(tile.x+1, y, tile.w-2, l, Text, tile.hue)
		y++
	}
	if tile.value != "" {
		c.center(tile.x+1, y, tile.w-2, tile.value, Strong, tile.hue)
	}
}

type treeRow struct {
	node, y      int
	stem, indent string
	name         []string
	hue          int8
}

func (t *treemap) listRows(nameW int) (rows []treeRow, height int) {
	var walk func(nodes []int, stem string, hue int8)
	walk = func(nodes []int, stem string, hue int8) {
		for i, id := range nodes {
			r := treeRow{node: id, y: height, hue: hue}
			below := stem
			if t.nodes[id].depth == 0 {
				r.hue = hueAt(i)
			} else if i < len(nodes)-1 {
				r.stem, r.indent, below = stem+"├─ ", stem+"│  ", stem+"│  "
			} else {
				r.stem, r.indent, below = stem+"╰─ ", stem+"   ", stem+"   "
			}
			r.name = wrap(t.nodes[id].name, max(nameW-width(r.stem), 6))
			rows = append(rows, r)
			height += len(r.name)
			walk(t.nodes[id].children, below, r.hue)
		}
	}
	walk(t.roots, "", 0)
	return rows, height
}

func (t *treemap) drawList(maxW int) (*Canvas, error) {
	total, valueW, nameW := 0.0, 0, 0
	for _, root := range t.roots {
		total += t.nodes[root].value
	}
	for i, n := range t.nodes {
		valueW = max(valueW, width(t.valueText(i)))
		nameW = max(nameW, n.depth*3+widestLine(n.name))
	}
	const shareW = len("100%")
	nameW = min(nameW, max(maxW-valueW-shareW-4, 12))
	barW := min(maxW-nameW-valueW-shareW-6, widestFlowBar)
	if barW < narrowestFlowBar {
		barW = 0
	}
	rows, h := t.listRows(nameW)
	w := 0
	for _, r := range rows {
		w = max(w, width(r.stem)+maxWidth(r.name), width(r.indent)+maxWidth(r.name))
	}
	valueAt := w + 2
	shareAt := valueAt + valueW + 2
	if valueW == 0 {
		shareAt = valueAt
	}
	barAt := shareAt + shareW + 2
	w = shareAt + shareW
	if barW > 0 {
		w = barAt + barW
	}
	whole, c, err := newPage(t.title, nil, w, h, maxW)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		node := &t.nodes[r.node]
		c.text(0, r.y, r.stem, Line, r.hue)
		for row, l := range r.name {
			if row > 0 {
				c.text(0, r.y+row, r.indent, Line, r.hue)
			}
			role := Text
			if !node.leaf {
				role = Strong
			}
			c.text(width(r.stem), r.y+row, l, role, r.hue)
		}
		value := t.valueText(r.node)
		c.text(valueAt+valueW-width(value), r.y, value, Text, 0)
		share := 0.0
		if total > 0 {
			share = node.value / total
		}
		percent := strconv.Itoa(int(math.Round(share*100))) + "%"
		c.text(shareAt+shareW-len(percent), r.y, percent, Muted, 0)
		if barW > 0 && share > 0 {
			c.fillEighths(barAt, r.y, 0, min(share, 1)*float64(barW), Arrow, r.hue)
		}
	}
	return whole, nil
}

func drawTreemap(src string, maxW int) (*Canvas, error) {
	t, err := parseTreemap(src)
	if err != nil {
		return nil, err
	}
	tiles, h, ok := t.tile(min(maxW, widestTreemap))
	if !ok {
		return t.drawList(maxW)
	}
	whole, c, err := newPage(t.title, nil, min(maxW, widestTreemap), h, maxW)
	if err != nil {
		return nil, err
	}
	for _, tile := range tiles {
		c.drawTile(tile)
	}
	return whole, nil
}
