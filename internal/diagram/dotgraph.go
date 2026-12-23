package diagram

import (
	"cmp"
	"errors"
	"fmt"
	"html"
	"math"
	"slices"
	"strconv"
	"strings"
)

func Dot(src string, maxW int) (*Canvas, error) { return drawDot(src, maxW, asWritten) }

func TurnedDot(src string, maxW int) (*Canvas, error) { return drawDot(src, maxW, turned) }

func drawDot(src string, maxW int, facing orientation) (c *Canvas, err error) {
	defer func() {
		if r := recover(); r != nil {
			c, err = nil, drawingError(r)
		} else if err == nil {
			c.CanTurn = true
		}
	}()
	files, err := parseDot(src)
	if err != nil {
		return nil, err
	}
	var drawings []*Canvas
	for _, file := range files {
		g, err := file.layered()
		if err != nil {
			return nil, err
		}
		g.dir = facing.direction(g.dir)
		drawing := g.draw(maxW)
		if title := dotLabel(file.attrs, "label", dotNames{graph: file.name}); title != "" {
			if drawing == nil {
				drawing = newCanvas(1, 0)
			}
			drawing = titled(drawing, title, maxW)
		}
		if drawing != nil {
			drawings = append(drawings, drawing)
		}
	}
	switch len(drawings) {
	case 0:
		return nil, errors.New("this graph is empty")
	case 1:
		return drawings[0], nil
	}
	return pack(drawings, maxW), nil
}

type dotNames struct{ graph, node, tail, head string }

func dotEscapes(s string, names dotNames) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n', 'l', 'r':
			b.WriteByte('\n')
		case 'N':
			b.WriteString(names.node)
		case 'G':
			b.WriteString(names.graph)
		case 'T':
			b.WriteString(names.tail)
		case 'H':
			b.WriteString(names.head)
		case 'E':
			b.WriteString(names.tail + "→" + names.head)
		case 'L':
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func printable(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' {
			return ' '
		}
		return r
	}, html.UnescapeString(s))
	return strings.Trim(s, " \n")
}

func dotLabel(attrs dotAttrs, key string, names dotNames) string {
	a, ok := attrs.find(key)
	switch {
	case !ok:
		return ""
	case a.html:
		return htmlText(a.value)
	}
	return printable(dotEscapes(a.value, names))
}

type htmlTag struct {
	name, attrs, text string
	closing           bool
}

func nextTag(s string) (t htmlTag, rest string) {
	if after, ok := strings.CutPrefix(s, "<!--"); ok {
		_, rest, _ = strings.Cut(after, "-->")
		return htmlTag{}, rest
	}
	if !strings.HasPrefix(s, "<") {
		end := strings.IndexByte(s, '<')
		if end < 0 {
			end = len(s)
		}
		return htmlTag{text: s[:end]}, s[end:]
	}
	inside, rest, _ := strings.Cut(s[1:], ">")
	inside = strings.TrimSpace(strings.TrimSuffix(inside, "/"))
	inside, t.closing = strings.CutPrefix(inside, "/")
	t.name, t.attrs, _ = strings.Cut(inside, " ")
	t.name = strings.ToLower(strings.TrimSpace(t.name))
	return t, rest
}

func htmlAttr(attrs, key string) string {
	for attrs != "" {
		name, rest, ok := strings.Cut(attrs, "=")
		if !ok {
			return ""
		}
		rest = strings.TrimSpace(rest)
		var value string
		if quoted, is := strings.CutPrefix(rest, `"`); is {
			value, attrs, _ = strings.Cut(quoted, `"`)
		} else {
			value, attrs, _ = strings.Cut(rest, " ")
		}
		if strings.EqualFold(strings.TrimSpace(name), key) {
			return value
		}
	}
	return ""
}

func htmlWords(s string) string {
	return strings.NewReplacer("\n", "", "\r", "", "\t", "").Replace(s)
}

func htmlText(s string) string {
	var b strings.Builder
	for s != "" {
		var t htmlTag
		t, s = nextTag(s)
		switch {
		case t.text != "":
			b.WriteString(htmlWords(t.text))
		case t.name == "br" || t.name == "tr" && t.closing:
			b.WriteByte('\n')
		case t.name == "td" && t.closing:
			b.WriteByte(' ')
		}
	}
	return printable(b.String())
}

func htmlTable(s string) (*record, bool) {
	table := &record{vertical: true}
	var row, cell *record
	var text strings.Builder
	depth := 0
	for s != "" {
		var t htmlTag
		t, s = nextTag(s)
		switch {
		case t.name == "table" && t.closing:
			depth--
		case t.name == "table":
			depth++
		case depth == 1 && t.name == "tr" && !t.closing:
			row = &record{}
			table.kids = append(table.kids, row)
		case depth == 1 && t.name == "td" && !t.closing && row != nil:
			cell = &record{port: htmlAttr(t.attrs, "port")}
			row.kids = append(row.kids, cell)
			text.Reset()
		case depth == 1 && t.name == "td" && cell != nil:
			cell.setText(printable(text.String()))
			cell = nil
		case cell == nil:
		case t.text != "":
			text.WriteString(htmlWords(t.text))
		case t.name == "br" || t.name == "tr" && t.closing:
			text.WriteByte('\n')
		case t.name == "td" && t.closing:
			text.WriteByte(' ')
		case t.name == "img":
			text.WriteString("[image]")
		}
	}
	table.kids = slices.DeleteFunc(table.kids, func(r *record) bool { return len(r.kids) == 0 })
	return table, len(table.kids) > 0
}

const x11Colors = " aliceblue=f0f8ff bisque=ffe4c4 blueviolet=8a2be2 burlywood=deb887 cadetblue=5f9ea0 chocolate=d2691e" +
	" cornflowerblue=6495ed cornsilk=fff8dc darkgoldenrod=b8860b darkolivegreen=556b2f darkorchid=9932cc darksalmon=e9967a" +
	" darkseagreen=8fbc8f darkslateblue=483d8b darkslategray=2f4f4f darkturquoise=00ced1 darkviolet=9400d3 deeppink=ff1493" +
	" deepskyblue=00bfff dimgray=696969 dodgerblue=1e90ff firebrick=b22222 forestgreen=228b22 gainsboro=dcdcdc" +
	" goldenrod=daa520 gray=bebebe green=00ff00 grey=bebebe honeydew=f0fff0 indianred=cd5c5c ivory=fffff0" +
	" lemonchiffon=fffacd lightcoral=f08080 lightgoldenrod=eedd82 lightsalmon=ffa07a lightseagreen=20b2aa" +
	" lightskyblue=87cefa lightslategray=778899 lightsteelblue=b0c4de limegreen=32cd32 linen=faf0e6 maroon=b03060" +
	" mediumblue=0000cd mediumpurple=9370db mediumseagreen=3cb371 midnightblue=191970 mintcream=f5fffa mistyrose=ffe4e1" +
	" moccasin=ffe4b5 navyblue=000080 oldlace=fdf5e6 olivedrab=6b8e23 orangered=ff4500 palegoldenrod=eee8aa" +
	" palegreen=98fb98 paleturquoise=afeeee palevioletred=db7093 peachpuff=ffdab9 peru=cd853f powderblue=b0e0e6" +
	" purple=a020f0 rosybrown=bc8f8f saddlebrown=8b4513 sandybrown=f4a460 seagreen=2e8b57 seashell=fff5ee" +
	" sienna=a0522d slateblue=6a5acd snow=fffafa springgreen=00ff7f thistle=d8bfd8 violetred=d02090 wheat=f5deb3" +
	" whitesmoke=f5f5f5 yellowgreen=9acd32 "

func dotColor(s string) uint32 {
	s, _, _ = strings.Cut(s, ":")
	s, _, _ = strings.Cut(s, ";")
	s = strings.ToLower(strings.TrimSpace(s[strings.LastIndexByte(s, '/')+1:]))
	if parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }); len(parts) == 3 {
		return hsv(parts)
	}
	if i := strings.Index(x11Colors, " "+s+"="); i >= 0 && s != "" {
		return color("#" + x11Colors[i+len(s)+2:i+len(s)+8])
	}
	for _, grey := range [...]string{"gray", "grey"} {
		if level, ok := strings.CutPrefix(s, grey); ok {
			if n, err := strconv.Atoi(level); err == nil && n >= 0 && n <= 100 {
				v := uint32(math.Round(float64(n) * 2.55))
				return v<<16 | v<<8 | v | RGBFlag
			}
		}
	}
	return color(s)
}

func hsv(parts []string) uint32 {
	var v [3]float64
	for i, p := range parts {
		f, err := strconv.ParseFloat(p, 64)
		if err != nil || f < 0 || f > 1 {
			return 0
		}
		v[i] = f
	}
	channel := func(n float64) uint32 {
		k := math.Mod(n+v[0]*6, 6)
		return uint32(math.Round(255 * (v[2] - v[2]*v[1]*max(0, min(k, 4-k, 1)))))
	}
	return channel(5)<<16 | channel(3)<<8 | channel(1) | RGBFlag
}

func dotShape(name string) shape {
	switch strings.ToLower(name) {
	case "", "ellipse", "oval", "egg":
		return round
	case "circle", "mcircle":
		return circle
	case "doublecircle", "doubleoctagon", "tripleoctagon":
		return double
	case "point":
		return start
	case "plaintext", "plain", "none", "underline":
		return borderless
	case "diamond", "mdiamond", "hexagon", "octagon", "septagon", "pentagon", "polygon":
		return diamond
	case "cylinder":
		return store
	case "note":
		return note
	}
	return square
}

type dotStyle struct{ filled, dashed, dotted, bold, invisible, rounded bool }

func readDotStyle(s string) (st dotStyle) {
	for part := range strings.SplitSeq(s, ",") {
		switch strings.TrimSpace(part) {
		case "filled", "radial", "striped", "wedged":
			st.filled = true
		case "dashed":
			st.dashed = true
		case "dotted":
			st.dotted = true
		case "bold":
			st.bold = true
		case "invis", "invisible":
			st.invisible = true
		case "rounded":
			st.rounded = true
		}
	}
	return st
}

func borderGlyphs(s shape, st dotStyle) string {
	round := st.rounded || s == round || s == circle
	switch {
	case s == diamond && (st.dashed || st.dotted):
		return "╱╲╲╱┄┆"
	case s == diamond || s == borderless || s == double && !st.dashed && !st.dotted && !st.bold:
		return ""
	case st.bold:
		return "┏┓┗┛━┃"
	case (st.dashed || st.dotted) && round:
		return "╭╮╰╯┄┆"
	case st.dashed || st.dotted:
		return "┌┐└┘┄┆"
	case round:
		return "╭╮╰╯─│"
	}
	return ""
}

func (f *dotGraphFile) node(d *dotNode) (*node, error) {
	names := dotNames{graph: f.name, node: d.name}
	kind := d.attrs.get("shape")
	style := readDotStyle(d.attrs.get("style"))
	n := &node{id: d.name, shape: dotShape(kind), cl: d.cluster, label: printable(d.name)}
	text, labelled := d.attrs.find("label")
	table, isTable := (*record)(nil), false
	if labelled && text.html {
		table, isTable = htmlTable(text.value)
	}
	switch {
	case isTable:
		n.content = &recordBox{root: table, rounded: style.rounded, html: true}
		n.label = table.allText()
	case strings.EqualFold(kind, "record") || strings.EqualFold(kind, "mrecord"):
		source := d.name
		if labelled && !text.html {
			source = text.value
		}
		root, err := parseRecord(source, names)
		if err != nil {
			return nil, err
		}
		n.content = &recordBox{root: root, rounded: style.rounded || strings.EqualFold(kind, "mrecord")}
		n.label = root.allText()
	case labelled:
		n.label = dotLabel(d.attrs, "label", names)
	}
	if n.shape == start {
		n.label = ""
	}
	if extra := dotLabel(d.attrs, "xlabel", names); extra != "" {
		if box, ok := n.content.(*recordBox); ok {
			box.writeLoop(extra)
		} else {
			n.label = strings.Trim(n.label+"\n"+extra, "\n")
		}
	}
	n.glyphs = borderGlyphs(n.shape, style)
	line, fill := dotColor(d.attrs.get("color")), dotColor(d.attrs.get("fillcolor"))
	n.borderColor, n.fg = line, dotColor(d.attrs.get("fontcolor"))
	if style.filled {
		n.bg = cmp.Or(fill, line, color("lightgrey"))
	}
	if style.invisible {
		n.shape, n.content = unseen, nil
	}
	return n, nil
}

func arrowHead(name, otherwise string) string {
	switch {
	case name == "":
		return otherwise
	case strings.HasPrefix(name, "none"):
		return ""
	case name == "dot":
		return "circle"
	case name == "odot":
		return "ring"
	case name == "diamond":
		return "diamond"
	case name == "odiamond" || name == "ediamond":
		return "hollow"
	case name == "empty" || name == "onormal":
		return "triangle"
	}
	return "arrow"
}

func (f *dotGraphFile) edge(d *dotEdge, from, to *node) *edge {
	names := dotNames{graph: f.name, tail: d.from.node.name, head: d.to.node.name}
	e := &edge{from: from, to: to, fromPort: d.from.port, toPort: d.to.port, length: 1}
	if n, err := strconv.Atoi(d.attrs.get("minlen")); err == nil {
		e.length = max(min(n, 8), 1)
	}
	direction := d.attrs.get("dir")
	if direction == "" {
		direction = map[bool]string{true: "forward", false: "none"}[f.directed]
	}
	if direction == "forward" || direction == "both" {
		e.head = arrowHead(d.attrs.get("arrowhead"), "arrow")
	}
	if direction == "back" || direction == "both" {
		e.tail = arrowHead(d.attrs.get("arrowtail"), "arrow")
	}
	style := readDotStyle(d.attrs.get("style"))
	penwidth, _ := strconv.ParseFloat(d.attrs.get("penwidth"), 64)
	switch {
	case style.dashed || style.dotted:
		e.kind = dotted
	case style.bold || penwidth >= 2:
		e.kind = thick
	}
	e.hidden = style.invisible
	e.lineColor = dotColor(d.attrs.get("color"))
	e.label = strings.Trim(dotLabel(d.attrs, "label", names)+"\n"+dotLabel(d.attrs, "xlabel", names), "\n")
	e.fromText, e.toText = dotLabel(d.attrs, "taillabel", names), dotLabel(d.attrs, "headlabel", names)
	return e
}

func (f *dotGraphFile) layered() (*graph, error) {
	g := newGraph()
	switch rankdir := strings.ToUpper(f.attrs.get("rankdir")); rankdir {
	case "", "TB":
	case "BT", "LR", "RL":
		g.dir = rankdir
	default:
		return nil, fmt.Errorf("there is no rankdir %q", rankdir)
	}
	byNode := map[*dotNode]*node{}
	for _, d := range f.nodes {
		n, err := f.node(d)
		if err != nil {
			return nil, err
		}
		byNode[d], g.byID[d.name] = n, n
		g.nodes = append(g.nodes, n)
		if n.cl != nil {
			n.cl.nodes = append(n.cl.nodes, n)
		}
	}
	for _, d := range f.edges {
		g.edges = append(g.edges, f.edge(d, byNode[d.from.node], byNode[d.to.node]))
	}
	for _, c := range f.clusters {
		attrs := f.clusterAttrs[c]
		c.title = strings.ReplaceAll(dotLabel(attrs, "label", dotNames{graph: c.id}), "\n", " ")
		if readDotStyle(attrs.get("style")).filled || attrs.get("bgcolor") != "" {
			c.bg = dotColor(cmp.Or(attrs.get("bgcolor"), attrs.get("fillcolor"), attrs.get("color"), "lightgrey"))
		}
		c.dashed = readDotStyle(attrs.get("style")).dashed
	}
	g.clusters = f.clusters
	g.bulky = len(g.nodes) > 40 || len(g.clusters) > 2
	return g, nil
}
