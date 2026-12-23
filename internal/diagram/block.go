package diagram

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	maxBlocks      = 200
	maxGridColumns = 50
	maxNesting     = 16
)

type block struct {
	id, label    string
	shape        shape
	points       []string
	span         int
	group, space bool
	columns      int
	kids         []*block
	fg, bg       uint32
	classes      []string

	lines            []string
	w, h             int
	col, row         int
	colW, rowH       []int
	gapX, gapY       []int
	contentW, frameH int
	box              rect
}

type blockEdge struct {
	from, to *block
	edge     edge
}

type blockDiagram struct {
	root            *block
	byID            map[string]*block
	edges           []blockEdge
	open            []*block
	classes, styles map[string][2]uint32
	count           int
}

func wordStarts(s, word string) (rest string, ok bool) {
	rest, ok = strings.CutPrefix(s, word)
	return rest, ok && (rest == "" || !isWord(rune(rest[0])) && rest[0] != '-' && rest[0] != ':')
}

func (d *blockDiagram) current() *block { return d.open[len(d.open)-1] }

func (d *blockDiagram) add(parent, b *block) error {
	if d.count++; d.count > maxBlocks {
		return errors.New("this diagram is too big to draw")
	}
	parent.kids = append(parent.kids, b)
	return nil
}

var blockOpeners = [...]string{"(((", "((", "([", "[[", "[(", `[\`, "[/", "[|", "{{", "{", "-)", "(-", "))", ")", ">", "(", "["}

var blockClosers = [...]string{"(((", ")))", "))", "}}", "}", "(-", "-)", "((", "]]", "])", `\]`, "/]", ")]", "]>", ")", "(", "]"}

func readBlockLabel(s string) (text, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t\n")
	if quoted, is := strings.CutPrefix(s, `"`); is {
		text, rest, ok = strings.Cut(quoted, `"`)
		return text, strings.TrimLeft(rest, " \t\n"), ok
	}
	for i := range len(s) {
		if slices.ContainsFunc(blockClosers[:], func(c string) bool { return strings.HasPrefix(s[i:], c) }) {
			return s[:i], s[i:], true
		}
	}
	return "", s, false
}

func blockShape(opener string) shape {
	switch opener {
	case "))":
		return round
	case ")":
		return round
	}
	for _, b := range brackets {
		if b.open == opener {
			return b.shape
		}
	}
	return square
}

func (d *blockDiagram) shape(b *block, s string) (rest string, err error) {
	if arrow, ok := strings.CutPrefix(s, "<["); ok {
		text, after, ok := readBlockLabel(arrow)
		inside, is := strings.CutPrefix(after, "]>")
		inside, opens := strings.CutPrefix(strings.TrimSpace(inside), "(")
		list, rest, closed := strings.Cut(inside, ")")
		if !ok || !is || !opens || !closed {
			return s, fmt.Errorf("can't read the arrow %q", b.id)
		}
		b.points = nil
		for _, way := range strings.Split(list, ",") {
			switch way = strings.TrimSpace(way); way {
			case "left", "right", "up", "down":
				b.points = append(b.points, way)
			case "x":
				b.points = append(b.points, "left", "right")
			case "y":
				b.points = append(b.points, "up", "down")
			default:
				return s, fmt.Errorf("an arrow can't point %q", way)
			}
		}
		b.label = label(text)
		return rest, nil
	}
	for _, opener := range blockOpeners {
		inside, ok := strings.CutPrefix(s, opener)
		if !ok {
			continue
		}
		text, after, ok := readBlockLabel(inside)
		if ok {
			for _, closer := range blockClosers {
				if rest, ok := strings.CutPrefix(after, closer); ok {
					b.label, b.shape = label(text), blockShape(opener)
					return rest, nil
				}
			}
		}
		return s, fmt.Errorf("the block %q is not closed", b.id)
	}
	return s, nil
}

func (d *blockDiagram) node(s string) (b *block, fresh bool, rest string, err error) {
	s = strings.TrimLeft(s, " \t\n")
	end := strings.IndexAny(s, "([\n-){} \t<>:=")
	if end < 0 {
		end = len(s)
	}
	if end == 0 {
		return nil, false, s, fmt.Errorf("can't read %q", firstLine(s))
	}
	id := s[:end]
	b = d.byID[id]
	if fresh = b == nil; fresh {
		b = &block{id: id, label: id, span: 1}
		d.byID[id] = b
	}
	rest, err = d.shape(b, s[end:])
	return b, fresh, rest, err
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

func spanOf(s string) (span int, rest string, err error) {
	digits, ok := strings.CutPrefix(s, ":")
	if !ok {
		return 1, s, nil
	}
	end := 0
	for end < len(digits) && digits[end] >= '0' && digits[end] <= '9' {
		end++
	}
	span, err = strconv.Atoi(digits[:end])
	if err != nil || span < 1 || span > maxGridColumns {
		return 0, s, fmt.Errorf("can't read the width %q", firstLine(s))
	}
	return span, digits[end:], nil
}

func (d *blockDiagram) chain(from *block, parent *block, s string) (string, error) {
	for {
		e, after, ok := parseLink(strings.TrimLeft(s, " \t\n"))
		if !ok {
			return s, nil
		}
		to, fresh, rest, err := d.node(after)
		if err != nil {
			return s, err
		}
		if fresh {
			if err := d.add(parent, to); err != nil {
				return s, err
			}
		}
		if len(d.edges) >= maxBlocks {
			return s, errors.New("this diagram is too big to draw")
		}
		d.edges = append(d.edges, blockEdge{from, to, e})
		from, s = to, rest
	}
}

func (d *blockDiagram) composite(s string) (string, error) {
	parent := d.current()
	b := &block{group: true, span: 1}
	named := strings.HasPrefix(s, ":")
	if named {
		var fresh bool
		var err error
		var n *block
		if n, fresh, s, err = d.node(s[1:]); err != nil {
			return s, err
		}
		if !fresh {
			return s, fmt.Errorf("the block %q already exists", n.id)
		}
		if n.label == n.id {
			n.label = ""
		}
		b = n
		b.group = true
		if b.span, s, err = spanOf(s); err != nil {
			return s, err
		}
	}
	if err := d.add(parent, b); err != nil {
		return s, err
	}
	if named {
		var err error
		if s, err = d.chain(b, parent, s); err != nil {
			return s, err
		}
	}
	if len(d.open) >= maxNesting {
		return s, errors.New("these blocks are nested too deeply to draw")
	}
	d.open = append(d.open, b)
	return s, nil
}

func (d *blockDiagram) statement(s string) (string, error) {
	if rest, ok := strings.CutPrefix(s, "block:"); ok {
		return d.composite(":" + rest)
	}
	if rest, ok := wordStarts(s, "block"); ok {
		return d.composite(rest)
	}
	if rest, ok := wordStarts(s, "end"); ok {
		if len(d.open) == 1 {
			return s, errors.New("there is an `end` without a block")
		}
		d.open = d.open[:len(d.open)-1]
		return rest, nil
	}
	if rest, ok := wordStarts(s, "columns"); ok {
		word, after := nextWord(rest)
		n, err := strconv.Atoi(word)
		if word == "auto" {
			n, err = 0, nil
		}
		if err != nil || n < 0 || n > maxGridColumns {
			return s, fmt.Errorf("can't read columns %q", word)
		}
		d.current().columns = n
		return after, nil
	}
	if rest, ok := strings.CutPrefix(s, "space"); ok && (rest == "" || !isWord(rune(rest[0]))) {
		span, rest, err := spanOf(rest)
		if err != nil {
			return s, err
		}
		return rest, d.add(d.current(), &block{space: true, span: span})
	}
	line, after, _ := strings.Cut(s, "\n")
	switch word, rest := nextWord(line); word {
	case "classDef", "style":
		names, style, _ := strings.Cut(strings.TrimSpace(rest), " ")
		target := d.styles
		if word == "classDef" {
			target = d.classes
		}
		for _, name := range strings.Split(names, ",") {
			target[name] = colors(style)
		}
		return after, nil
	case "class":
		fields := strings.Fields(rest)
		if len(fields) < 2 {
			return s, fmt.Errorf("can't read %q", line)
		}
		for _, id := range strings.Split(strings.Join(fields[:len(fields)-1], ""), ",") {
			if b := d.byID[id]; b != nil {
				b.classes = append(b.classes, strings.TrimSuffix(fields[len(fields)-1], ";"))
			}
		}
		return after, nil
	}
	b, fresh, rest, err := d.node(s)
	if err != nil {
		return s, err
	}
	span, rest, err := spanOf(rest)
	if err != nil {
		return s, err
	}
	parent := d.current()
	if fresh {
		b.span = span
		if err := d.add(parent, b); err != nil {
			return s, err
		}
	}
	return d.chain(b, parent, rest)
}

func nextWord(s string) (word, rest string) {
	s = strings.TrimLeft(s, " \t\n")
	end := strings.IndexAny(s, " \t\n")
	if end < 0 {
		return s, ""
	}
	return s[:end], s[end:]
}

func parseBlocks(src string) (*blockDiagram, error) {
	root := &block{group: true}
	d := &blockDiagram{root: root, byID: map[string]*block{}, open: []*block{root}, classes: map[string][2]uint32{}, styles: map[string][2]uint32{}}
	body := strings.Join(statements(src), "\n")
	_, s := nextWord(body)
	for s = strings.TrimLeft(s, " \t\n"); s != ""; s = strings.TrimLeft(s, " \t\n") {
		var err error
		if s, err = d.statement(s); err != nil {
			return nil, err
		}
	}
	switch {
	case len(d.open) > 1:
		return nil, errors.New("a block has no `end`")
	case len(root.kids) == 0:
		return nil, errors.New("this diagram is empty")
	}
	d.paintColors(root)
	return d, nil
}

func (d *blockDiagram) paintColors(b *block) {
	for _, col := range append([][2]uint32{d.classes["default"]}, d.colorsOf(b)...) {
		b.bg, b.fg = cmp.Or(col[0], b.bg), cmp.Or(col[1], b.fg)
	}
	for _, k := range b.kids {
		d.paintColors(k)
	}
}

func (d *blockDiagram) colorsOf(b *block) [][2]uint32 {
	var out [][2]uint32
	for _, c := range b.classes {
		out = append(out, d.classes[c])
	}
	return append(out, d.styles[b.id])
}

func arrowFace(b *block, wrap int) []string {
	lines := wrapText(b.label, wrap)
	has := func(way string) bool { return slices.Contains(b.points, way) }
	blank := b.label == ""
	mid := len(lines) / 2
	switch {
	case blank && (has("left") || has("right")):
		lines[mid] = "━━"
		if has("left") {
			lines[mid] = "◀" + lines[mid]
		}
		if has("right") {
			lines[mid] += "▶"
		}
	case blank:
		lines = []string{"┃"}
	default:
		if has("left") {
			lines[mid] = "◀━ " + lines[mid]
		}
		if has("right") {
			lines[mid] += " ━▶"
		}
	}
	if has("up") {
		lines = append([]string{"▲"}, lines...)
	}
	if has("down") {
		lines = append(lines, "▼")
	}
	return lines
}

func (b *block) leafSize(wrap int) {
	if b.points != nil {
		b.lines = arrowFace(b, wrap)
		b.w, b.h = maxWidth(b.lines)+2, len(b.lines)
		return
	}
	b.lines = wrapText(b.label, wrap)
	b.w, b.h = maxWidth(b.lines)+4, len(b.lines)+2
	switch b.shape {
	case diamond, double:
		b.w += 2
	case store:
		b.h++
	}
}

func (b *block) arrange() (rows int) {
	col, row := 0, 0
	for _, k := range b.kids {
		if b.columns > 0 {
			k.span = min(k.span, b.columns)
			if col+k.span > b.columns {
				col, row = 0, row+1
			}
		}
		k.col, k.row = col, row
		col += k.span
	}
	cols := 0
	for _, k := range b.kids {
		cols = max(cols, k.col+k.span)
	}
	b.colW, b.rowH = make([]int, max(cols, b.columns, 1)), make([]int, row+1)
	b.gapX, b.gapY = make([]int, len(b.colW)), make([]int, len(b.rowH))
	return row + 1
}

func (d *blockDiagram) spread(b *block) {
	gapX, gapY := 1, 0
	if len(d.edges) > 0 {
		gapX, gapY = 4, 1
	}
	for i := range b.gapX {
		b.gapX[i] = gapX
	}
	for i := range b.gapY {
		b.gapY[i] = gapY
	}
	for _, e := range d.edges {
		if !slices.Contains(b.kids, e.from) || !slices.Contains(b.kids, e.to) || e.edge.label == "" {
			continue
		}
		left, right := e.from, e.to
		if left.col > right.col {
			left, right = right, left
		}
		switch {
		case left.row == right.row && right.col > left.col:
			k := left.col + left.span - 1
			b.gapX[k] = max(b.gapX[k], width(e.edge.label)+6-(right.col-k-1)*8)
		case left.row != right.row:
			k := min(left.row, right.row)
			b.gapY[k] = max(b.gapY[k], 3)
		}
	}
}

func total(sizes, gaps []int, from, to int) int {
	n := 0
	for i := from; i < to; i++ {
		n += sizes[i]
		if i > from {
			n += gaps[i-1]
		}
	}
	return n
}

func (d *blockDiagram) measure(b *block, wrap int) {
	switch {
	case b.space:
		b.w, b.h = 3, 1
		return
	case !b.group:
		b.leafSize(wrap)
		return
	}
	for _, k := range b.kids {
		d.measure(k, wrap)
	}
	b.arrange()
	d.spread(b)
	for _, k := range b.kids {
		if k.span == 1 {
			b.colW[k.col] = max(b.colW[k.col], k.w)
		}
		b.rowH[k.row] = max(b.rowH[k.row], k.h)
	}
	for i := range b.colW {
		b.colW[i] = max(b.colW[i], 3)
	}
	for _, k := range b.kids {
		short := k.w - total(b.colW, b.gapX, k.col, k.col+k.span)
		for i := range max(short, 0) {
			b.colW[k.col+i%k.span]++
		}
	}
	b.contentW = total(b.colW, b.gapX, 0, len(b.colW))
	b.w, b.h = b.contentW, total(b.rowH, b.gapY, 0, len(b.rowH))
	b.frameH = b.h
	if b != d.root {
		b.w, b.h = max(b.w+4, width(b.label)+6), b.h+2
	}
}

func (d *blockDiagram) place(b *block, box rect) {
	b.box = box
	if !b.group {
		return
	}
	x0 := box.x0 + (box.x1-box.x0+1-b.contentW)/2
	y := box.y0 + (box.y1-box.y0+1-b.frameH)/2
	for row := range b.rowH {
		for _, k := range b.kids {
			if k.row != row {
				continue
			}
			x := x0 + total(b.colW, b.gapX, 0, k.col)
			if k.col > 0 {
				x += b.gapX[k.col-1]
			}
			d.place(k, rect{x, y, x + total(b.colW, b.gapX, k.col, k.col+k.span) - 1, y + b.rowH[row] - 1})
		}
		y += b.rowH[row] + b.gapY[row]
	}
}

func (d *blockDiagram) each(b *block, visit func(*block)) {
	for _, k := range b.kids {
		visit(k)
		d.each(k, visit)
	}
}

func drawBlocks(src string, maxW int) (*Canvas, error) {
	d, err := parseBlocks(src)
	if err != nil {
		return nil, err
	}
	for _, wrap := range []int{24, 16, 10} {
		d.measure(d.root, wrap)
		if d.root.w <= maxW {
			break
		}
	}
	d.place(d.root, rect{0, 0, d.root.w - 1, d.root.h - 1})
	return d.draw(), nil
}

func (d *blockDiagram) draw() *Canvas {
	var walls, frames []rect
	var links []gridLink
	hue := 0
	hues := map[*block]int8{}
	d.each(d.root, func(b *block) {
		switch {
		case b.space:
		case b.group:
			frames = append(frames, b.box)
		default:
			walls = append(walls, b.box)
			hues[b] = laneHue(hue)
			hue++
		}
	})
	for _, e := range d.edges {
		if !e.edge.hidden && e.from != e.to {
			links = append(links, gridLink{from: e.from.box, to: e.to.box, fromSides: anySide, toSides: anySide,
				head: e.edge.head, tail: e.edge.tail, label: e.edge.label, kind: e.edge.kind, hue: hues[e.from]})
		}
	}
	legend := legendFor(d.edges, d.root.w)
	c := newCanvas(d.root.w, d.root.h+len(legend))
	d.each(d.root, func(b *block) {
		if b.group {
			c.tint(b.box.x0, b.box.y0, b.box.x1, b.box.y1, GroupTint, b.bg)
			c.box(b.box.x0, b.box.y0, b.box.x1, b.box.y1, "╭╮╰╯─│", Frame, 0)
		}
	})
	var placed []routed
	var unrouted []gridLink
	if len(links) > 0 {
		placed, unrouted = c.wireUp(newRouter(d.root.w, d.root.h, walls, frames), links)
	}
	d.each(d.root, func(b *block) {
		switch {
		case b.space:
		case b.group:
			c.addJunctions(b.box.x0, b.box.y0, b.box.x1, b.box.y1, Frame, 0)
			if b.label != "" {
				c.frameTitle(b.box.x0, b.box.x1, b.box.y0, b.label)
			}
		default:
			n := &node{label: b.label, shape: b.shape, lines: b.lines, hue: hues[b], bg: b.bg, fg: b.fg}
			if b.points != nil {
				n.shape = borderless
				c.tint(b.box.x0, b.box.y0, b.box.x1, b.box.y1, n.hue, b.bg)
			}
			c.node(n, b.box.x0, b.box.y0, b.box.x1, b.box.y1)
		}
	})
	missed := len(unrouted)
	for _, l := range placed {
		if !c.finishLink(l, walls) {
			missed++
		}
	}
	if missed > 0 {
		for k, line := range legend {
			c.text(0, d.root.h+k, line, Label, 0)
		}
		return c
	}
	return c.trimmed(d.root.h)
}

func legendFor(edges []blockEdge, w int) []string {
	var out []string
	for _, e := range edges {
		if e.edge.label != "" {
			out = append(out, wrapName(e.from.label+" → "+e.to.label+": "+e.edge.label, max(w, 20), max(w, 20))...)
		}
	}
	return out
}

func (c *Canvas) trimmed(h int) *Canvas {
	c.H, c.Cells = h, c.Cells[:h*c.W]
	return c
}
