// Package diagram renders Mermaid diagrams and ASCII drawings on a character grid.
package diagram

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func Mermaid(src string, maxW int) (c *Canvas, err error) {
	heading := ""
	defer func() {
		if r := recover(); r != nil {
			c, err = nil, fmt.Errorf("this diagram is too unusual to draw: %v", r)
		} else if err == nil {
			c = titled(c, heading, maxW)
		}
	}()
	lines := statements(src)
	if len(lines) == 0 {
		return nil, errors.New("this diagram is empty")
	}
	kind, _, _ := strings.Cut(lines[0], " ")
	kind = strings.TrimRight(kind, ":;")
	if drawsFrontMatterTitle(kind) {
		heading = frontMatterTitle(src)
	}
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
	case "requirementDiagram":
		return drawRequirements(lines[1:], maxW)
	case "C4Context", "C4Container", "C4Component", "C4Dynamic", "C4Deployment":
		return drawC4(kind, lines[1:], maxW)
	case "sequenceDiagram":
		return drawSequence(lines[1:], maxW)
	case "architecture", "architecture-beta":
		return drawArchitecture(lines, maxW)
	case "block", "block-beta":
		return drawBlocks(src, maxW)
	case "kanban":
		return drawKanban(src, maxW)
	case "gitGraph":
		return drawGitGraph(src, maxW)
	case "pie":
		return drawPie(lines, maxW)
	case "mindmap":
		return drawMindmap(src)
	case "gantt":
		return drawGantt(src, maxW)
	case "timeline":
		return drawTimeline(src, maxW)
	case "journey":
		return drawJourney(src, maxW)
	case "quadrantChart":
		return drawQuadrant(src, maxW)
	case "xychart", "xychart-beta":
		return drawXY(src, maxW)
	case "radar", "radar-beta":
		return drawRadar(src, maxW)
	case "sankey", "sankey-beta":
		return drawSankey(src, maxW)
	case "treemap", "treemap-beta":
		return drawTreemap(src, maxW)
	case "packet", "packet-beta":
		return drawPacket(src, maxW)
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

func statements(src string) []string {
	_, src = splitFrontMatter(reDirective.ReplaceAllString(src, ""))
	var out []string
	open := ""
	hidden := false
	for l := range strings.SplitSeq(src, "\n") {
		l = strings.TrimSpace(l)
		if hidden {
			hidden = !strings.Contains(l, "}")
			continue
		}
		if open != "" {
			l, open = joinWrapped(open, l), ""
		}
		if block, ok := screenReaderText(l); ok {
			hidden = block
			continue
		}
		if (reUnclosed.MatchString(l) && strings.Count(l, `"`)%2 == 1 || dataContinues(l)) && len(l) < 4000 {
			open = l
			continue
		}
		if l != "" && !strings.HasPrefix(l, "%%") {
			out = append(out, l)
		}
	}
	if open != "" {
		out = append(out, open)
	}
	return out
}

func joinWrapped(above, l string) string {
	if strings.Count(above, `"`)%2 == 1 {
		return above + "<br>" + l
	}
	return above + ", " + l
}

func screenReaderText(l string) (opensBlock, ok bool) {
	rest, ok := strings.CutPrefix(l, "accTitle")
	if !ok {
		rest, ok = strings.CutPrefix(l, "accDescr")
	}
	rest = strings.TrimSpace(rest)
	if !ok || rest == "" || rest[0] != ':' && rest[0] != '{' {
		return false, false
	}
	return rest[0] == '{' && !strings.Contains(rest, "}"), true
}

func dataContinues(l string) bool {
	i := strings.Index(l, "@{")
	if i < 0 {
		return false
	}
	depth, quoted := 0, false
	for ; i < len(l); i++ {
		switch l[i] {
		case '"':
			quoted = !quoted
		case '{':
			if !quoted {
				depth++
			}
		case '}':
			if !quoted {
				depth--
			}
		}
	}
	return depth > 0
}

var (
	reBreak  = regexp.MustCompile(`(?i)\s*<br\s*/?>\s*|\\n`)
	reMarkup = regexp.MustCompile(`(?i)</?(?:b|i|u|em|strong|small|big|sub|sup|code|span|div|font|center|p|a)(?:\s[^>]*)?>`)
	reIcon   = regexp.MustCompile(`\bfa[bsrldk]?:fa-([\w-]+)\s*`)
	reCode   = regexp.MustCompile(`#(\w+);`)
)

func label(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	markdown := len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`'
	if markdown {
		s = s[1 : len(s)-1]
	}
	s = reBreak.ReplaceAllString(s, "\n")
	if markdown {
		s = withoutEmphasis(s)
	}
	s = reMarkup.ReplaceAllString(s, "")
	s = iconsRemovedOrNamed(s)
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

func iconsRemovedOrNamed(s string) string {
	if rest := reIcon.ReplaceAllString(s, ""); strings.TrimSpace(rest) != "" {
		return rest
	}
	if m := reIcon.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return s
}

func withoutEmphasis(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "**", ""), "__", "")
	if !strings.ContainsAny(s, "*_") {
		return s
	}
	wordy := func(i int) bool {
		return i >= 0 && i < len(s) && (s[i] >= 0x80 || isWord(rune(s[i])) && s[i] != '_' && s[i] != '*')
	}
	space := func(i int) bool { return i < 0 || i >= len(s) || s[i] == ' ' || s[i] == '\n' }
	out := []byte(s)
	for i := 0; i < len(s); i++ {
		if m := s[i]; (m != '*' && m != '_') || wordy(i-1) || space(i+1) || out[i] == 0 {
			continue
		}
		for j := i + 2; j < len(s) && s[j] != '\n'; j++ {
			if s[j] == s[i] && !space(j-1) && !wordy(j+1) {
				out[i], out[j] = 0, 0
				break
			}
		}
	}
	return string(bytes.ReplaceAll(out, []byte{0}, nil))
}

type flow struct {
	g            *graph
	stack        []*cluster
	classes      map[string][2]uint32
	styles       map[string][2]uint32
	classStrokes map[string]uint32
	namedEdges   map[string][]*edge
	linkStyles   []string
	collapsed    []string
}

func parseFlow(lines []string) (*graph, error) {
	f := &flow{g: newGraph(), classes: map[string][2]uint32{}, styles: map[string][2]uint32{}, classStrokes: map[string]uint32{}, namedEdges: map[string][]*edge{}}
	f.g.edgesNameGroups = true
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
	applyColors(f.g, f.classes, f.styles)
	f.applyLinkStyles()
	for _, id := range f.collapsed {
		f.g.collapseGroup(id)
	}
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
		case c == sep && depth <= 0:
			if i > 1 && reCode.MatchString(s[max(i-9, 0):i+1]) && strings.LastIndexByte(s[:i], '#') > strings.LastIndexByte(s[:i], ' ') {
				continue
			}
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
			c.id, c.title = strings.Trim(strings.TrimSpace(rest[:i]), `"`), label(rest[i+1:len(rest)-1])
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
		d := strings.ToUpper(strings.Trim(rest, "; "))
		if !slices.Contains([]string{"TB", "TD", "BT", "LR", "RL"}, d) {
			return fmt.Errorf("can't read %q", s)
		}
		if n := len(f.stack); n > 0 {
			f.stack[n-1].ownDir = direction(d)
		} else {
			f.g.dir = direction(d)
		}
		return nil
	case "classDef":
		names, style, _ := strings.Cut(rest, " ")
		for _, n := range strings.Split(names, ",") {
			f.classes[n] = colors(style)
			f.classStrokes[n] = strokeColor(style)
		}
		return nil
	case "class":
		ids, class, _ := strings.Cut(strings.TrimRight(rest, "; "), " ")
		for _, id := range strings.Split(ids, ",") {
			id = strings.TrimSpace(id)
			for _, name := range strings.Split(class, ",") {
				name = strings.TrimSpace(name)
				if n := f.g.byID[id]; n != nil {
					n.classes = append(n.classes, name)
				}
				for _, e := range f.namedEdges[id] {
					e.lineColor = cmp.Or(f.classStrokes[name], e.lineColor)
				}
			}
		}
		return nil
	case "style":
		ids, style, _ := strings.Cut(rest, " ")
		for _, id := range strings.Split(ids, ",") {
			f.styles[strings.TrimSpace(id)] = colors(style)
		}
		return nil
	case "linkStyle":
		f.linkStyles = append(f.linkStyles, rest)
		return nil
	case "click":
		return nil
	}
	if f.dataForEdgeOrGroup(s) {
		return nil
	}

	from, rest, err := f.nodes(s)
	if err != nil {
		return err
	}
	for rest = strings.TrimSpace(rest); rest != ""; rest = strings.TrimSpace(rest) {
		name := ""
		if name = edgeID(rest); name != "" {
			rest = rest[len(name)+1:]
		}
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
				if name != "" {
					f.namedEdges[name] = append(f.namedEdges[name], &c)
				}
			}
		}
		from = to
	}
	return nil
}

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

var brackets = []struct {
	open, close string
	shape       shape
}{
	{"(((", ")))", circle}, {"((", "))", circle}, {"([", "])", circle}, {"(-", "-)", round}, {"[[", "]]", double}, {"[(", ")]", store},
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
		if r == '"' && i == 0 {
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
		if j := closing(rest[2:], "}"); j >= 0 {
			if err := f.attributes(n, rest[2:2+j]); err != nil {
				return nil, "", err
			}
			rest = rest[j+3:]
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
	reArrow = regexp.MustCompile(`^([<ox])?(-{2,}|={2,}|-\.+-|~{3,})([>ox])?`)
	reOpen  = regexp.MustCompile(`^([<ox])?(--|==|-\.)\s*`)
	reShut  = regexp.MustCompile(`(-{2,}|={2,}|\.+-)([>ox])?`)
)

func (f *flow) dataForEdgeOrGroup(s string) bool {
	id, data, ok := strings.Cut(s, "@{")
	if !ok || !strings.HasSuffix(data, "}") {
		return false
	}
	id = strings.TrimSpace(id)
	if f.namedEdges[id] != nil {
		return true
	}
	for _, m := range compiledOnFirstUse(dataField).FindAllStringSubmatch(data, -1) {
		if m[1] == "view" {
			if strings.Trim(m[2], ` "'`) == "collapsed" {
				f.collapsed = append(f.collapsed, id)
			}
			return true
		}
	}
	return false
}

func edgeID(s string) string {
	at := strings.IndexByte(s, '@')
	if at <= 0 || strings.IndexFunc(s[:at], func(r rune) bool { return r != '-' && !isWord(r) }) >= 0 {
		return ""
	}
	link := s[at+1:]
	if link != "" && strings.IndexByte("<ox", link[0]) >= 0 {
		link = link[1:]
	}
	for _, p := range []string{"--", "==", "-.", "~~~"} {
		if strings.HasPrefix(link, p) {
			return s[:at]
		}
	}
	return ""
}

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
	if m != nil && (m[3] != "" || len(m[2]) > 2) {
		rest := s[len(m[0]):]
		if m[3] == "o" || m[3] == "x" {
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

var reHead = regexp.MustCompile(`(?m)^(\s*)((?:graph|flowchart)(?:-elk)?)\s+(\w+)|^(\s*)(stateDiagram(?:-v2)?|erDiagram|classDiagram)\s*$`)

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
