package diagram

import (
	"errors"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Mermaid draws a Mermaid diagram in at most maxW columns if it can. A diagram
// that can't be narrower comes back wider.
func Mermaid(src string, maxW int) (c *Canvas, err error) {
	defer func() { // a diagram must never take the reader down
		if r := recover(); r != nil {
			c, err = nil, fmt.Errorf("this diagram is too unusual to draw: %v", r)
		}
	}()
	lines := statements(src)
	if len(lines) == 0 {
		return nil, errors.New("this diagram is empty")
	}
	kind, _, _ := strings.Cut(lines[0], " ")
	kind = strings.TrimRight(kind, ":;")
	var g *graph
	switch kind {
	case "graph", "flowchart", "flowchart-elk":
		g, err = parseFlow(lines)
	case "stateDiagram", "stateDiagram-v2":
		g, err = parseState(lines[1:])
	case "erDiagram":
		g, err = parseER(lines[1:])
	case "classDiagram", "classDiagram-v2":
		g, err = parseClass(lines[1:])
	case "sequenceDiagram":
		return drawSequence(lines[1:], maxW)
	case "pie":
		return drawPie(lines, maxW)
	case "mindmap":
		return drawMindmap(src)
	default:
		return nil, fmt.Errorf("%s diagrams are not drawn yet", kind)
	}
	if err != nil {
		return nil, err
	}
	if c = g.draw(maxW); c == nil {
		return nil, errors.New("this diagram is empty")
	}
	return c, nil
}

var reUnclosed = regexp.MustCompile(`[\[({|]"[^"]*$`)

var reDirective = regexp.MustCompile(`(?s)%%\{.*?\}%%`)

// statements splits the source into trimmed lines, without comments and front
// matter. Indentation only matters to mind maps.
func statements(src string) []string {
	src = reDirective.ReplaceAllString(src, "")
	if t := strings.TrimSpace(src); strings.HasPrefix(t, "---\n") {
		if i := strings.Index(t[4:], "\n---"); i >= 0 {
			src = t[4+i+4:]
		}
	}
	var out []string
	open := "" // a quoted text that goes on
	for l := range strings.SplitSeq(src, "\n") {
		l = strings.TrimSpace(l)
		if open != "" {
			l, open = open+"<br>"+l, ""
		}
		if reUnclosed.MatchString(l) && strings.Count(l, `"`)%2 == 1 && len(l) < 4000 {
			open = l
			continue
		}
		if l != "" && !strings.HasPrefix(l, "%%") {
			out = append(out, l)
		}
	}
	return out
}

var (
	reBreak  = regexp.MustCompile(`(?i)\s*<br\s*/?>\s*|\\n`)
	reMarkup = regexp.MustCompile(`(?i)</?(?:b|i|u|em|strong|small|big|sub|sup|code|span|div|font|center|p|a)(?:\s[^>]*)?>`)
	reIcon   = regexp.MustCompile(`\bfa[bsrl]?:fa-[\w-]+\s*`)
	reCode   = regexp.MustCompile(`#(\w+);`)
)

// label cleans up text as written in a diagram.
func label(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`' { // a Markdown string
		s = strings.NewReplacer("**", "", "__", "").Replace(s[1 : len(s)-1])
	}
	s = reBreak.ReplaceAllString(s, "\n")
	s = reMarkup.ReplaceAllString(s, "")
	s = reIcon.ReplaceAllString(s, "")
	s = reCode.ReplaceAllStringFunc(s, func(m string) string {
		name := m[1 : len(m)-1]
		if n, err := strconv.Atoi(name); err == nil && n > 31 {
			return string(rune(n))
		}
		if t := html.UnescapeString("&" + name + ";"); !strings.HasPrefix(t, "&") || name == "amp" {
			return t
		}
		return m
	})
	s = html.UnescapeString(s)
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' {
			return ' '
		}
		return r
	}, s))
}

// flow parses flowcharts.
type flow struct {
	g       *graph
	stack   []*cluster
	classes map[string][2]uint32 // fill and text colors
	styles  map[string][2]uint32
}

func parseFlow(lines []string) (*graph, error) {
	f := &flow{g: newGraph(), classes: map[string][2]uint32{}, styles: map[string][2]uint32{}}
	head, rest, _ := strings.Cut(lines[0], ";")
	if w := strings.Fields(head); len(w) > 1 {
		f.g.dir = direction(w[1])
	}
	for _, l := range append([]string{rest}, lines[1:]...) {
		for _, s := range splitOutside(l, ';') {
			if err := f.statement(strings.TrimSpace(s)); err != nil {
				return nil, err
			}
		}
	}
	for _, n := range f.g.nodes {
		for _, c := range n.classes {
			if col, ok := f.classes[c]; ok {
				n.bg, n.fg = col[0], col[1]
			}
		}
		if col, ok := f.styles[n.id]; ok {
			n.bg, n.fg = col[0], col[1]
		}
	}
	f.linkClusters()
	return f.g, nil
}

func direction(s string) string {
	switch strings.ToUpper(strings.Trim(s, ";")) {
	case "LR":
		return "LR"
	case "RL":
		return "RL"
	case "BT":
		return "BT"
	}
	return "TB"
}

// splitOutside splits at sep, but not inside quotes or brackets.
func splitOutside(s string, sep byte) []string {
	var out []string
	depth, from, quoted := 0, 0, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			quoted = !quoted
		case quoted:
		case strings.IndexByte("([{", c) >= 0:
			depth++
		case strings.IndexByte(")]}", c) >= 0:
			depth--
		case c == sep && depth <= 0 && !(i > 1 && reCode.MatchString(s[max(i-9, 0):i+1]) && strings.LastIndexByte(s[:i], '#') > strings.LastIndexByte(s[:i], ' ')):
			out = append(out, s[from:i])
			from = i + 1
		}
	}
	return append(out, s[from:])
}

func (f *flow) statement(s string) error {
	if s == "" {
		return nil
	}
	word, rest, _ := strings.Cut(s, " ")
	rest = strings.TrimSpace(rest)
	switch word {
	case "subgraph":
		c := &cluster{title: label(rest)}
		c.id = c.title
		if i := strings.IndexByte(rest, '['); i > 0 && strings.HasSuffix(rest, "]") {
			c.id, c.title = strings.TrimSpace(rest[:i]), label(rest[i+1:len(rest)-1])
		}
		if n := len(f.stack); n > 0 {
			c.parent = f.stack[n-1]
			c.parent.kids = append(c.parent.kids, c)
		}
		f.stack = append(f.stack, c)
		f.g.clusters = append(f.g.clusters, c)
		return nil
	case "end":
		if len(f.stack) > 0 {
			f.stack = f.stack[:len(f.stack)-1]
		}
		return nil
	case "direction":
		return nil
	case "classDef":
		names, style, _ := strings.Cut(rest, " ")
		for _, n := range strings.Split(names, ",") {
			f.classes[n] = colors(style)
		}
		return nil
	case "class":
		ids, class, _ := strings.Cut(rest, " ")
		for _, id := range strings.Split(ids, ",") {
			if n := f.g.byID[strings.TrimSpace(id)]; n != nil {
				n.classes = append(n.classes, strings.TrimSpace(class))
			}
		}
		return nil
	case "style":
		ids, style, _ := strings.Cut(rest, " ")
		for _, id := range strings.Split(ids, ",") {
			f.styles[strings.TrimSpace(id)] = colors(style)
		}
		return nil
	case "linkStyle", "click", "accTitle:", "accDescr:":
		return nil
	}

	from, rest, err := f.nodes(s)
	if err != nil {
		return err
	}
	for rest = strings.TrimSpace(rest); rest != ""; rest = strings.TrimSpace(rest) {
		e, after, ok := parseLink(rest)
		if !ok {
			return fmt.Errorf("can't read %q", rest)
		}
		var to []*node
		if to, rest, err = f.nodes(strings.TrimSpace(after)); err != nil {
			return err
		}
		for _, a := range from {
			for _, b := range to {
				c := e
				c.from, c.to = a, b
				f.g.edges = append(f.g.edges, &c)
			}
		}
		from = to
	}
	return nil
}

// nodes reads "A & B[text]".
func (f *flow) nodes(s string) ([]*node, string, error) {
	var out []*node
	for {
		n, rest, err := f.node(s)
		if err != nil {
			return nil, "", err
		}
		out = append(out, n)
		if t := strings.TrimSpace(rest); strings.HasPrefix(t, "&") {
			s = strings.TrimSpace(t[1:])
			continue
		}
		return out, rest, nil
	}
}

// Brackets and the shapes they stand for, longest first.
var brackets = []struct {
	open, close string
	shape       shape
}{
	{"(((", ")))", circle}, {"((", "))", circle}, {"([", "])", circle}, {"[[", "]]", double}, {"[(", ")]", store},
	{"{{", "}}", diamond}, {"[/", "/]", square}, {"[/", `\]`, square}, {`[\`, `\]`, square}, {`[\`, "/]", square},
	{"[", "]", square}, {"(", ")", round}, {"{", "}", diamond}, {">", "]", square},
}

func isWord(r rune) bool {
	return r == '_' || r == '$' || r == '*' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7f
}

func (f *flow) node(s string) (*node, string, error) {
	i := 0
	rs := []rune(s)
	for i < len(rs) {
		r := rs[i]
		joins := (r == '-' || r == '.' || r == '/' || r == ':') && i > 0 && i+1 < len(rs) && isWord(rs[i-1]) && isWord(rs[i+1])
		if r == '"' && i == 0 { // a quoted name
			if j := strings.IndexByte(s[1:], '"'); j > 0 {
				i = len([]rune(s[:j+2]))
			}
			break
		}
		if !isWord(r) && !joins {
			break
		}
		i++
	}
	if i == 0 {
		return nil, "", fmt.Errorf("can't read %q", s)
	}
	id, rest := string(rs[:i]), string(rs[i:])
	id = strings.Trim(id, `"`)
	fresh := f.g.byID[id] == nil
	n := f.g.node(id)
	if len(f.stack) > 0 && (fresh || n.cl == nil) {
		n.cl = f.stack[len(f.stack)-1]
		n.cl.nodes = append(n.cl.nodes, n)
	}
	if strings.HasPrefix(rest, "@{") {
		if j := strings.IndexByte(rest, '}'); j > 0 {
			f.attributes(n, rest[2:j])
			rest = rest[j+1:]
		}
	}
	for _, b := range brackets {
		if !strings.HasPrefix(rest, b.open) {
			continue
		}
		if j := closing(rest[len(b.open):], b.close); j >= 0 {
			n.label, n.shape = label(rest[len(b.open):len(b.open)+j]), b.shape
			rest = rest[len(b.open)+j+len(b.close):]
			break
		}
	}
	if strings.HasPrefix(rest, ":::") {
		j := 3
		for j < len(rest) && (isWord(rune(rest[j])) || rest[j] == '-') {
			j++
		}
		n.classes = append(n.classes, rest[3:j])
		rest = rest[j:]
	}
	return n, rest, nil
}

var reAttr = regexp.MustCompile(`(\w+)\s*:\s*("[^"]*"|[^,]+)`)

func (f *flow) attributes(n *node, s string) {
	for _, m := range reAttr.FindAllStringSubmatch(s, -1) {
		switch v := label(m[2]); m[1] {
		case "label":
			n.label = v
		case "shape":
			n.shape = map[string]shape{"rounded": round, "event": round, "stadium": circle, "pill": circle, "circle": circle, "diam": diamond,
				"diamond": diamond, "decision": diamond, "cyl": store, "database": store, "db": store, "subproc": double, "fr-rect": double}[v]
		}
	}
}

// closing finds a closing bracket outside quotes.
func closing(s, end string) int {
	quoted := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			quoted = !quoted
		}
		if !quoted && strings.HasPrefix(s[i:], end) {
			return i
		}
	}
	return strings.Index(s, end)
}

var (
	// An arrow with no text inside: -->, ---, -.->, ==>, <-->, --o, --x, ~~~.
	reArrow = regexp.MustCompile(`^([<ox])?(-{2,}|={2,}|-\.+-|~{3,})([>ox])?`)
	// The start of one with text inside: "-- text -->".
	reOpen = regexp.MustCompile(`^([<ox])?(--|==|-\.)\s*`)
	reShut = regexp.MustCompile(`(-{2,}|={2,}|\.+-)([>ox])?`)
)

func parseLink(s string) (edge, string, bool) {
	e := edge{length: 1}
	heads := map[string]string{">": "arrow", "<": "arrow", "o": "circle", "x": "cross"}
	kindOf := func(body string) {
		switch {
		case strings.HasPrefix(body, "="):
			e.kind = thick
		case strings.Contains(body, "."):
			e.kind = dotted
		case strings.HasPrefix(body, "~"):
			e.hidden = true
		}
	}
	m := reArrow.FindStringSubmatch(s)
	// "--" alone opens a text, and so does "---" only when more follows as text.
	if m != nil && (m[3] != "" || len(m[2]) > 2) {
		rest := s[len(m[0]):]
		if m[3] == "o" || m[3] == "x" { // "---oak" is a line to oak
			if rest != "" && rest[0] != ' ' && rest[0] != '|' && len(m[2]) > 2 {
				rest = m[3] + rest
				m[3] = ""
			}
		}
		kindOf(m[2])
		e.head, e.tail = heads[m[3]], heads[m[1]]
		n := len(m[2])
		if m[3] == "" {
			n--
		}
		if e.kind == dotted {
			n = strings.Count(m[2], ".") + 1
		}
		e.length = max(n-1, 1)
		if t := strings.TrimSpace(rest); strings.HasPrefix(t, "|") {
			if j := closing(t[1:], "|"); j >= 0 {
				e.label = label(t[1 : 1+j])
				rest = t[j+2:]
			}
		}
		return e, rest, true
	}
	if m := reOpen.FindStringSubmatch(s); m != nil {
		rest := s[len(m[0]):]
		want := map[string]string{"--": "-", "==": "=", "-.": "."}[m[2]]
		for at := 0; at < len(rest); {
			loc := reShut.FindStringSubmatchIndex(rest[at:])
			if loc == nil {
				break
			}
			body := rest[at+loc[2] : at+loc[3]]
			if strings.HasPrefix(body, want) {
				kindOf(m[2])
				e.label, e.tail = label(rest[:at+loc[0]]), heads[m[1]]
				if loc[4] >= 0 {
					e.head = heads[rest[at+loc[4]:at+loc[5]]]
				}
				return e, rest[at+loc[1]:], true
			}
			at += loc[1]
		}
	}
	return e, "", false
}

// linkClusters points edges that name a group at a node inside it.
func (f *flow) linkClusters() {
	gone := map[*node]*node{}
	for _, c := range f.g.clusters {
		n := f.g.byID[c.id]
		if n == nil || gone[n] != nil || n.shape != square || n.label != n.id {
			continue
		}
		if inner := firstNode(c, func(k *node) bool { return k != n && gone[k] == nil }); inner != nil {
			gone[n] = inner
		}
	}
	if len(gone) == 0 {
		return
	}
	stays := func(n *node) *node {
		for gone[n] != nil {
			n = gone[n]
		}
		return n
	}
	for _, e := range f.g.edges {
		e.from, e.to = stays(e.from), stays(e.to)
	}
	left := func(n *node) bool { return gone[n] != nil }
	f.g.nodes = slices.DeleteFunc(f.g.nodes, left)
	for _, c := range f.g.clusters {
		c.nodes = slices.DeleteFunc(c.nodes, left)
	}
}

// firstNode returns a node of a group, or of a group inside it.
func firstNode(c *cluster, ok func(*node) bool) *node {
	for _, n := range c.nodes {
		if ok(n) {
			return n
		}
	}
	for _, k := range c.kids {
		if n := firstNode(k, ok); n != nil {
			return n
		}
	}
	return nil
}

var reColor = regexp.MustCompile(`(fill|color)\s*:\s*(#[0-9a-fA-F]{3,8}|[a-zA-Z]+)`)

// colors reads fill and text colors out of a style.
func colors(s string) [2]uint32 {
	var out [2]uint32
	for _, m := range reColor.FindAllStringSubmatch(s, -1) {
		i := 0
		if m[1] == "color" {
			i = 1
		}
		out[i] = color(m[2])
	}
	return out
}

var named = map[string]uint32{"red": 0xff0000, "green": 0x008000, "blue": 0x0000ff, "yellow": 0xffff00, "orange": 0xffa500, "purple": 0x800080,
	"pink": 0xffc0cb, "gray": 0x808080, "grey": 0x808080, "lightgreen": 0x90ee90, "lightblue": 0xadd8e6, "lightyellow": 0xffffe0, "black": 0x000000, "white": 0xffffff}

func color(s string) uint32 {
	if v, ok := named[strings.ToLower(s)]; ok {
		return v | 1<<24
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 || len(s) == 4 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) < 6 {
		return 0
	}
	v, err := strconv.ParseUint(s[:6], 16, 32)
	if err != nil {
		return 0
	}
	return uint32(v) | 1<<24
}

var reHead = regexp.MustCompile(`(?m)^(\s*)((?:graph|flowchart)(?:-elk)?)\s+(\w+)|^(\s*)(stateDiagram(?:-v2)?|erDiagram|classDiagram)\s*$`)

// Turn returns the source of a diagram that runs the other way.
func Turn(src string) string {
	m := reHead.FindStringSubmatchIndex(src)
	if m == nil {
		return src
	}
	if m[6] >= 0 {
		dir := "LR"
		if d := direction(src[m[6]:m[7]]); d == "LR" || d == "RL" {
			dir = "TB"
		}
		return src[:m[6]] + dir + src[m[7]:]
	}
	return src[:m[1]] + "\ndirection LR" + src[m[1]:]
}
