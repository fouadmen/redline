package diagram

import (
	"errors"
	"math"
	"strings"
)

const (
	mostFlows        = 1000
	narrowestFlowBar = 8
	widestFlowBar    = 40
	flowArrow        = 4
	endsHeading      = "totals where flows end"
)

type flowLink struct {
	from, to int
	value    float64
	text     string
}

type flowNode struct {
	name    string
	in, out float64
	inputs  int
	links   []int
}

type sankeyChart struct {
	title  string
	values bool
	nodes  []flowNode
	links  []flowLink
}

func csvField(s string) (field, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	if !strings.HasPrefix(s, `"`) {
		end := strings.IndexAny(s, ",\n")
		if end < 0 {
			end = len(s)
		}
		return strings.TrimSpace(s[:end]), s[end:], !strings.Contains(s[:end], `"`)
	}
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] != '"':
		case i+1 < len(s) && s[i+1] == '"':
			i++
		default:
			return strings.ReplaceAll(s[1:i], `""`, `"`), strings.TrimLeft(s[i+1:], " \t"), true
		}
	}
	return "", "", false
}

func csvRow(s string) (row [3]string, rest string, ok bool) {
	for i := range row {
		if row[i], s, ok = csvField(s); !ok {
			return row, s, false
		}
		if i < 2 {
			if s, ok = strings.CutPrefix(s, ","); !ok {
				return row, s, false
			}
		}
	}
	if s != "" && s[0] != '\n' {
		return row, s, false
	}
	return row, strings.TrimPrefix(s, "\n"), true
}

func parseSankey(src string) (*sankeyChart, error) {
	front, lines, err := frontMatterAndLines(src)
	if err != nil {
		return nil, err
	}
	s := &sankeyChart{title: frontTitle(front), values: frontValue(front, "showValues") != "false"}
	if len(lines) == 0 {
		return nil, errors.New("this diagram is empty")
	}
	if header := strings.TrimRight(lines[0].text, ":;"); header != "sankey" && header != "sankey-beta" {
		return nil, cantRead(lines[0].text)
	}
	var body strings.Builder
	for _, l := range lines[1:] {
		body.WriteString(l.text)
		body.WriteByte('\n')
	}
	ids := map[string]int{}
	node := func(name string) int {
		id, known := ids[name]
		if !known {
			id = len(s.nodes)
			ids[name] = id
			s.nodes = append(s.nodes, flowNode{name: name})
		}
		return id
	}
	for rest := body.String(); rest != ""; {
		line, _, _ := strings.Cut(rest, "\n")
		row, after, ok := csvRow(rest)
		from, to := chartLabel(row[0]), chartLabel(row[1])
		value, isNumber := finiteNumber(row[2])
		switch {
		case !ok || from == "" || to == "" || !isNumber:
			return nil, cantRead(line)
		case value < 0 || value > 1e300:
			return nil, errors.New("a flow can't be negative")
		case len(s.links) == mostFlows:
			return nil, errTooBig
		}
		rest = after
		link := flowLink{node(from), node(to), value, strings.TrimSpace(row[2])}
		s.nodes[link.from].out += value
		s.nodes[link.from].links = append(s.nodes[link.from].links, len(s.links))
		s.nodes[link.to].in += value
		s.nodes[link.to].inputs++
		s.links = append(s.links, link)
	}
	if len(s.links) == 0 {
		return nil, errors.New("this chart has no flows")
	}
	return s, nil
}

func (s *sankeyChart) sourcesInFlowOrder() []int {
	waiting := make([]int, len(s.nodes))
	queue := make([]int, 0, len(s.nodes))
	queued := make([]bool, len(s.nodes))
	for i, n := range s.nodes {
		if waiting[i] = n.inputs; n.inputs == 0 {
			queue, queued[i] = append(queue, i), true
		}
	}
	order := make([]int, 0, len(s.nodes))
	for next := 0; len(order) < len(s.nodes); {
		if next == len(queue) {
			for i := range s.nodes {
				if !queued[i] {
					queue, queued[i] = append(queue, i), true
					break
				}
			}
		}
		at := queue[next]
		next++
		order = append(order, at)
		for _, l := range s.nodes[at].links {
			to := s.links[l].to
			if waiting[to]--; waiting[to] == 0 && !queued[to] {
				queue, queued[to] = append(queue, to), true
			}
		}
	}
	sources := order[:0]
	for _, i := range order {
		if len(s.nodes[i].links) > 0 {
			sources = append(sources, i)
		}
	}
	return sources
}

func (s *sankeyChart) sharedEnds() []int {
	var ends []int
	for i, n := range s.nodes {
		if len(n.links) == 0 && n.inputs > 1 {
			ends = append(ends, i)
		}
	}
	return ends
}

type flowColumns struct {
	source, target, bar, value int
	largest                    float64
	stacked                    bool
}

func (c flowColumns) branchAt() int { return c.source + 2 }
func (c flowColumns) targetAt() int { return c.branchAt() + flowArrow }
func (c flowColumns) barAt() int    { return c.targetAt() + c.target + 2 }

func (s *sankeyChart) totalOf(source int) string {
	if !s.values || len(s.nodes[source].links) < 2 {
		return ""
	}
	return shortNumber(s.nodes[source].out)
}

func (s *sankeyChart) columns(sources, ends []int, maxW int) flowColumns {
	var c flowColumns
	for _, i := range sources {
		c.source = max(c.source, width(s.nodes[i].name))
	}
	for _, l := range s.links {
		c.target = max(c.target, width(s.nodes[l.to].name))
		c.largest = max(c.largest, l.value)
		if s.values {
			c.value = max(c.value, width(l.text))
		}
	}
	for _, i := range ends {
		c.largest = max(c.largest, s.nodes[i].in)
		if s.values {
			c.value = max(c.value, len(shortNumber(s.nodes[i].in)))
		}
	}
	c.source = min(c.source, max(maxW*3/10, 8))
	for _, i := range sources {
		c.source = max(c.source, len(s.totalOf(i)))
	}
	c.target = min(c.target, max(maxW*7/20, 8))
	c.bar = min(maxW-c.barAt()-c.value-1, widestFlowBar)
	if c.bar < narrowestFlowBar {
		c.stacked = true
		c.bar = max(min(maxW-flowArrow-c.value-1, widestFlowBar), narrowestFlowBar)
	}
	return c
}

type flowRow struct {
	y, link, node int
	name, target  []string
	branch        string
	hue           int8
}

func (s *sankeyChart) tableRows(sources []int, c flowColumns) (rows []flowRow, height int) {
	for n, i := range sources {
		if n > 0 {
			height++
		}
		node := &s.nodes[i]
		for k, l := range node.links {
			r := flowRow{y: height, link: l, node: i, hue: hueAt(n), branch: branchFor(k, len(node.links))}
			r.target = wrap(s.nodes[s.links[l].to].name, c.target)
			if k == 0 {
				r.name = wrap(node.name, c.source)
			}
			rows = append(rows, r)
			height += max(len(r.target), len(r.name))
		}
	}
	return rows, height
}

func (s *sankeyChart) stackedRows(sources []int, maxW int) (rows []flowRow, height int) {
	for n, i := range sources {
		if n > 0 {
			height++
		}
		node := &s.nodes[i]
		for k, l := range node.links {
			r := flowRow{y: height, link: l, node: i, hue: hueAt(n), branch: branchFor(k, len(node.links))}
			if k == 0 {
				r.name = wrap(node.name, maxW-len(s.totalOf(i))-1)
				height += len(r.name)
			}
			r.target = wrap(s.nodes[s.links[l].to].name, maxW-flowArrow)
			rows = append(rows, r)
			height += len(r.target) + 1
		}
	}
	return rows, height
}

func branchFor(k, n int) string {
	switch {
	case n == 1:
		return "─"
	case k == 0:
		return "┬"
	case k == n-1:
		return "╰"
	}
	return "├"
}

func drawSankey(src string, maxW int) (*Canvas, error) {
	s, err := parseSankey(src)
	if err != nil {
		return nil, err
	}
	sources, ends := s.sourcesInFlowOrder(), s.sharedEnds()
	c := s.columns(sources, ends, maxW)
	var rows []flowRow
	var h int
	if c.stacked {
		rows, h = s.stackedRows(sources, maxW)
	} else {
		rows, h = s.tableRows(sources, c)
	}
	endsTop := h + 1
	var endNames [][]string
	nameW := c.targetAt() + c.target
	if c.stacked {
		nameW = maxW
	}
	for _, i := range ends {
		endNames = append(endNames, wrap(s.nodes[i].name, nameW))
	}
	if len(ends) > 0 {
		h = endsTop + 1
		for _, lines := range endNames {
			h += len(lines)
			if c.stacked {
				h++
			}
		}
	}
	whole, canvas, err := newPage(s.title, nil, s.widthOf(c, rows, endNames), h, maxW)
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		if c.stacked {
			s.drawStacked(canvas, c, r)
		} else {
			s.drawTableRow(canvas, c, r, i+1 < len(rows) && rows[i+1].node == r.node)
		}
	}
	s.drawEnds(canvas, c, ends, endNames, endsTop)
	return whole, nil
}

func (c flowColumns) barAndValue() int {
	if c.value == 0 {
		return c.bar
	}
	return c.bar + 1 + c.value
}

func (s *sankeyChart) widthOf(c flowColumns, rows []flowRow, endNames [][]string) int {
	w := c.barAt() + c.barAndValue()
	if !c.stacked {
		if len(endNames) > 0 {
			w = max(w, len(endsHeading))
		}
		return w
	}
	w = flowArrow + c.barAndValue()
	for _, r := range rows {
		w = max(w, maxWidth(r.target)+flowArrow)
		if r.name != nil {
			w = max(w, maxWidth(r.name)+1+len(s.totalOf(r.node)))
		}
	}
	for _, lines := range endNames {
		w = max(w, maxWidth(lines), len(endsHeading))
	}
	return w
}

func (c flowColumns) drawBar(canvas *Canvas, x, y int, value float64, text string, hue int8) {
	if value > 0 {
		canvas.fillEighths(x, y, 0, math.Min(value/c.largest, 1)*float64(c.bar), Arrow, hue)
	}
	if c.value > 0 {
		canvas.text(x+c.bar+1+c.value-width(text), y, text, Text, 0)
	}
}

func (s *sankeyChart) drawTableRow(canvas *Canvas, c flowColumns, r flowRow, more bool) {
	bx, link := c.branchAt(), s.links[r.link]
	tall := max(len(r.target), len(r.name))
	if r.name != nil {
		for i, l := range r.name {
			canvas.text(0, r.y+i, l, Strong, r.hue)
		}
		for x := width(r.name[0]) + 1; x < bx; x++ {
			canvas.put(x, r.y, "─", Line, r.hue)
		}
		if total := s.totalOf(r.node); total != "" {
			canvas.text(0, r.y+len(r.name), total, Muted, 0)
		}
	}
	canvas.put(bx, r.y, r.branch, Line, r.hue)
	canvas.put(bx+1, r.y, "─", Line, r.hue)
	canvas.put(bx+2, r.y, "▶", Arrow, r.hue)
	for row := 1; row < tall && more; row++ {
		canvas.put(bx, r.y+row, "│", Line, r.hue)
	}
	for i, l := range r.target {
		canvas.text(c.targetAt(), r.y+i, l, Text, 0)
	}
	c.drawBar(canvas, c.barAt(), r.y, link.value, link.text, r.hue)
}

func (s *sankeyChart) drawStacked(canvas *Canvas, c flowColumns, r flowRow) {
	link := s.links[r.link]
	y := r.y
	for i, l := range r.name {
		used := canvas.text(0, y+i, l, Strong, r.hue)
		if i == len(r.name)-1 {
			canvas.text(used+1, y+i, s.totalOf(r.node), Muted, 0)
		}
	}
	y += len(r.name)
	branch, more := r.branch, r.branch == "├" || r.branch == "┬"
	switch branch {
	case "┬":
		branch = "├"
	case "─":
		branch = "╰"
	}
	canvas.put(0, y, branch, Line, r.hue)
	canvas.put(1, y, "─", Line, r.hue)
	canvas.put(2, y, "▶", Arrow, r.hue)
	for i, l := range r.target {
		canvas.text(flowArrow, y+i, l, Text, 0)
	}
	for row := 1; row <= len(r.target) && more; row++ {
		canvas.put(0, y+row, "│", Line, r.hue)
	}
	c.drawBar(canvas, flowArrow, y+len(r.target), link.value, link.text, r.hue)
}

func (s *sankeyChart) drawEnds(canvas *Canvas, c flowColumns, ends []int, names [][]string, top int) {
	if len(ends) == 0 {
		return
	}
	canvas.text(0, top, endsHeading, Muted, 0)
	y := top + 1
	for k, i := range ends {
		for row, l := range names[k] {
			canvas.text(0, y+row, l, Strong, 0)
		}
		x, total := c.barAt(), s.nodes[i].in
		if c.stacked {
			x, y = flowArrow, y+len(names[k])
		}
		text := ""
		if s.values {
			text = shortNumber(total)
		}
		c.drawBar(canvas, x, y, total, text, 0)
		if c.stacked {
			y++
		} else {
			y += len(names[k])
		}
	}
}
