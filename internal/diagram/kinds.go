package diagram

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	stateEnd   = `(\[\*\](?::::[\w-]+)?|[^\s:]+(?::::[\w-]+)?)`
	stateEdge  = `^` + stateEnd + `\s*-->\s*` + stateEnd + `\s*(?::\s*(.*))?$`
	stateAlias = `^state\s+"([^"]*)"\s+as\s+([^\s{]+)\s*(\{)?\s*(\})?$`
	stateOpen  = `^state\s+([^\s{"]+)\s*\{\s*(\})?$`
	stateKind  = `^state\s+(\S+)\s*(?:<<(\w+)>>|\[\[(\w+)\]\])$`
	stateText  = `^([^\s:]+(?::::[\w-]+)?)\s*:\s*(.*)$`
)

var reNote = regexp.MustCompile(`(?i)^note\s+(?:left of|right of|over|for)\s+([^:]+?)\s*(?::\s*(.*))?$`)

func floatingNote(l string) (string, bool) {
	rest, ok := strings.CutPrefix(l, `note "`)
	text, tail, closed := strings.Cut(rest, `"`)
	return text, ok && closed && strings.HasPrefix(strings.TrimSpace(tail), "as ")
}

func bareStateName(l string) (string, bool) {
	if rest, ok := strings.CutPrefix(l, "state "); ok {
		l = strings.TrimSpace(rest)
		if len(l) > 1 && l[0] == '"' && l[len(l)-1] == '"' {
			return l[1 : len(l)-1], true
		}
	}
	name, class, _ := strings.Cut(l, ":::")
	return l, name != "" && !strings.ContainsAny(name, " \t:{}\"") && !strings.ContainsAny(class, " \t:{}\"")
}

func withoutStateComment(l string) string {
	if strings.HasPrefix(l, "#") {
		return ""
	}
	quoted, described := false, false
	for i := 0; i < len(l); i++ {
		switch {
		case l[i] == '"':
			quoted = !quoted
		case quoted:
		case l[i] == ':':
			described = true
		case !described && strings.HasPrefix(l[i:], "%%"):
			return strings.TrimSpace(l[:i])
		}
	}
	return l
}

func titleCompositesByDescription(g *graph) {
	for _, c := range g.clusters {
		n := g.byID[c.id]
		if n == nil {
			continue
		}
		if n.label != n.id {
			c.title, n.label = strings.ReplaceAll(n.label, "\n", " "), n.id
		}
		n.shape = square
	}
}

func parseState(lines []string) (*graph, error) {
	g := newGraph()
	classes, styles := map[string][2]uint32{}, map[string][2]uint32{}
	var stack []*cluster
	top := func() *cluster {
		if len(stack) == 0 {
			return nil
		}
		return stack[len(stack)-1]
	}
	get := func(id string, first bool) *node {
		id, class, _ := strings.Cut(id, ":::")
		sh := round
		if id == "[*]" {
			where := ""
			if c := top(); c != nil {
				where = c.id
			}
			if sh, id = end, "end in "+where; first {
				sh, id = start, "start in "+where
			}
		}
		fresh := g.byID[id] == nil
		n := g.node(id)
		if fresh {
			n.shape, n.cl = sh, top()
			if n.cl != nil {
				n.cl.nodes = append(n.cl.nodes, n)
			}
		}
		if class != "" {
			n.classes = append(n.classes, class)
		}
		return n
	}
	add := func(c *cluster) {
		if c.parent != nil {
			c.parent.kids = append(c.parent.kids, c)
		}
		g.clusters = append(g.clusters, c)
		stack = append(stack, c)
	}
	open := func(id, title string) { add(&cluster{id: id, title: title, parent: top()}) }
	regions := map[*cluster]int{}
	region := map[*cluster]bool{}
	openRegion := func(c *cluster) *cluster {
		regions[c]++
		r := &cluster{id: fmt.Sprintf("%s\x00%d", c.id, regions[c]), parent: c, dashed: true}
		add(r)
		region[r] = true
		return r
	}
	moveContentsToFirstRegion := func(c *cluster) {
		nodes, kids := c.nodes, c.kids
		c.nodes, c.kids = nil, nil
		r := openRegion(c)
		r.nodes, r.kids = nodes, kids
		for _, n := range nodes {
			n.cl = r
		}
		for _, k := range kids {
			k.parent = r
		}
		stack = stack[:len(stack)-1]
	}
	nextRegion := func() error {
		c := top()
		if c == nil {
			return errors.New("`--` only works inside a state")
		}
		if region[c] {
			stack = stack[:len(stack)-1]
			c = top()
		}
		c.concurrent = true
		if regions[c] == 0 {
			moveContentsToFirstRegion(c)
		}
		openRegion(c)
		return nil
	}
	closeState := func() {
		if c := top(); c != nil && region[c] {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			stack = stack[:len(stack)-1]
		}
	}
	notes := 0
	noteNode := func(text string, c *cluster) *node {
		notes++
		n := g.node(fmt.Sprintf("note %d", notes))
		n.label, n.shape, n.cl = label(text), note, c
		if c != nil {
			c.nodes = append(c.nodes, n)
		}
		return n
	}
	for i := 0; i < len(lines); i++ {
		l := strings.TrimSpace(strings.TrimSuffix(withoutStateComment(lines[i]), ";"))
		word, rest, _ := strings.Cut(l, " ")
		rest = strings.TrimSpace(rest)
		floating, isFloating := floatingNote(l)
		name, isName := bareStateName(l)
		switch {
		case l == "":
		case l == "}":
			closeState()
		case l == "--":
			if err := nextRegion(); err != nil {
				return nil, err
			}
		case word == "direction":
			d := strings.ToUpper(rest)
			if !slices.Contains([]string{"TB", "TD", "BT", "LR", "RL"}, d) {
				return nil, fmt.Errorf("can't read %q", l)
			}
			if c := top(); c != nil {
				c.ownDir = direction(d)
			} else {
				g.dir = direction(d)
			}
		case word == "classDef":
			names, style, _ := strings.Cut(rest, " ")
			for _, name := range strings.Split(names, ",") {
				classes[name] = colors(style)
			}
		case word == "class":
			cut := strings.LastIndexByte(rest, ' ')
			if cut < 0 {
				return nil, fmt.Errorf("can't read %q", l)
			}
			for _, id := range strings.Split(rest[:cut], ",") {
				if n := g.byID[strings.TrimSpace(id)]; n != nil {
					n.classes = append(n.classes, rest[cut+1:])
				}
			}
		case word == "style":
			ids, style, _ := strings.Cut(rest, " ")
			for _, id := range strings.Split(ids, ",") {
				styles[id] = colors(style)
			}
		case word == "hide", word == "scale", word == "click":
		case word == "state" && compiledOnFirstUse(stateAlias).MatchString(l):
			m := compiledOnFirstUse(stateAlias).FindStringSubmatch(l)
			switch {
			case m[3] == "":
				get(m[2], false).label = label(m[1])
			case m[4] == "":
				open(m[2], label(m[1]))
			default:
				get(m[2], false).label = label(m[1])
			}
		case word == "state" && compiledOnFirstUse(stateOpen).MatchString(l):
			m := compiledOnFirstUse(stateOpen).FindStringSubmatch(l)
			if m[2] == "" {
				open(m[1], m[1])
			} else {
				get(m[1], false)
			}
		case word == "state" && compiledOnFirstUse(stateKind).MatchString(l):
			m := compiledOnFirstUse(stateKind).FindStringSubmatch(l)
			kind := strings.ToLower(m[2] + m[3])
			n := get(m[1], false)
			switch kind {
			case "fork", "join":
				n.shape, n.label = square, forkLine
			case "choice":
				n.shape, n.label = diamond, " "
			default:
				return nil, fmt.Errorf("can't read %q", l)
			}
		case isFloating:
			noteNode(floating, top())
		case reNote.MatchString(l):
			m := reNote.FindStringSubmatch(l)
			text := m[2]
			if text == "" {
				var body []string
				for i++; i < len(lines) && !strings.EqualFold(lines[i], "end note"); i++ {
					body = append(body, lines[i])
				}
				if i == len(lines) {
					return nil, errors.New("a note has no `end note`")
				}
				text = strings.Join(body, "\n")
			}
			at := get(m[1], false)
			g.edges = append(g.edges, &edge{from: at, to: noteNode(text, at.cl), kind: dotted, length: 1})
		case strings.Contains(l, "-->") && compiledOnFirstUse(stateEdge).MatchString(l):
			m := compiledOnFirstUse(stateEdge).FindStringSubmatch(l)
			a, b := get(m[1], true), get(m[2], false)
			g.edges = append(g.edges, &edge{from: a, to: b, label: label(m[3]), head: "arrow", length: 1})
		case compiledOnFirstUse(stateText).MatchString(l):
			m := compiledOnFirstUse(stateText).FindStringSubmatch(l)
			n := get(m[1], false)
			if n.label == n.id {
				n.label = label(m[2])
			} else {
				n.label += "\n" + label(m[2])
			}
		case isName:
			get(name, false)
		default:
			return nil, fmt.Errorf("can't read %q", l)
		}
	}
	applyColors(g, classes, styles)
	titleCompositesByDescription(g)
	g.edgesNameGroups = true
	return g, nil
}

var (
	reEREdge = regexp.MustCompile(`^("[^"]+"|[^\s"{]+)\s+(\|o|\|\||\}o|\}\|)(--|\.\.)(o\||\|\||o\{|\|\{)\s+("[^"]+"|[^\s":]+)\s*(?::\s*(.*))?$`)
	reEROpen = regexp.MustCompile(`^("[^"]+"|[^\s"{\[]+)\s*(?:\[\s*("[^"]*"|[^\]]*)\s*\])?\s*(\{)?\s*(\})?$`)
	reERRow  = regexp.MustCompile(`^(\S+)\s+(\S+)(?:\s+((?:PK|FK|UK)(?:\s*,\s*(?:PK|FK|UK))*))?\s*("[^"]*")?$`)
)

func parseER(lines []string) (*graph, error) {
	g := newGraph()
	entity := func(id string) *node {
		n := g.node(strings.Trim(id, `"`))
		n.shape = table
		return n
	}
	many := map[string]string{"|o": "0..1", "||": "1", "}o": "0..n", "}|": "1..n", "o|": "0..1", "o{": "0..n", "|{": "1..n"}
	var cur *node
	for _, l := range lines {
		if cur != nil {
			if l == "}" {
				cur = nil
				continue
			}
			m := reERRow.FindStringSubmatch(l)
			if m == nil {
				cur.rows = append(cur.rows, row{text: l})
				continue
			}
			tail := strings.ReplaceAll(m[3], " ", "")
			if note := label(m[4]); note != "" {
				tail = strings.TrimSpace(tail + " " + note)
			}
			cur.rows = append(cur.rows, row{lead: m[1], text: m[2], tail: tail})
			continue
		}
		if m := reEREdge.FindStringSubmatch(l); m != nil {
			e := &edge{from: entity(m[1]), to: entity(m[5]), length: 1}
			if m[3] == ".." {
				e.kind = dotted
			}
			e.label = many[m[2]] + "\n" + label(m[6]) + "\n" + many[m[4]]
			if label(m[6]) == "" {
				e.label = many[m[2]] + "\n" + many[m[4]]
			}
			g.edges = append(g.edges, e)
			continue
		}
		if strings.HasPrefix(l, "direction ") {
			g.dir = direction(l[10:])
			continue
		}
		if strings.HasPrefix(l, "style ") || strings.HasPrefix(l, "classDef ") || strings.HasPrefix(l, "class ") {
			continue
		}
		m := reEROpen.FindStringSubmatch(l)
		if m == nil {
			return nil, fmt.Errorf("can't read %q", l)
		}
		n := entity(m[1])
		if m[2] != "" {
			n.label = label(m[2])
		}
		if m[3] != "" && m[4] == "" {
			cur = n
		}
	}
	return g, nil
}

var (
	reClassEdge = regexp.MustCompile(`^(\S+)\s*(?:"([^"]*)")?\s*(<\||\*|o|<|\(\))?(--|\.\.)(\|>|\*|o|>|\(\))?\s*(?:"([^"]*)")?\s*(\S+)\s*(?::\s*(.*))?$`)
	reClassOpen = regexp.MustCompile(`^class\s+([^\s\[{]+)\s*(?:\[\s*("[^"]*")\s*\])?\s*(\{)?\s*(\})?$`)
	reGeneric   = regexp.MustCompile(`~([^~]*)~`)
)

func parseClass(lines []string) (*graph, error) {
	g := newGraph()
	name := func(s string) string { return reGeneric.ReplaceAllString(strings.Trim(s, "`"), "<$1>") }
	class := func(s string) *node {
		s, _, _ = strings.Cut(s, ":::")
		id := name(s)
		n := g.node(id)
		n.shape = table
		return n
	}
	member := func(n *node, s string) {
		s = strings.TrimSpace(name(s))
		if strings.HasPrefix(s, "<<") {
			n.label = "«" + strings.Trim(s, "<>") + "» " + n.label
			return
		}
		method := strings.Contains(s, "(")
		if method && len(n.rows) > 0 && !strings.Contains(n.rows[len(n.rows)-1].text, "(") && !n.rows[len(n.rows)-1].rule {
			n.rows = append(n.rows, row{rule: true})
		}
		n.rows = append(n.rows, row{text: s})
	}
	heads := map[string]string{"<|": "triangle", "|>": "triangle", "*": "diamond", "o": "hollow", "<": "arrow", ">": "arrow", "()": "circle"}
	var cur *node
	var stack []*cluster
	for _, l := range lines {
		switch {
		case cur != nil:
			if l == "}" {
				cur = nil
				continue
			}
			member(cur, l)
		case l == "}":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case strings.HasPrefix(l, "direction "):
			g.dir = direction(l[10:])
		case strings.HasPrefix(l, "namespace "):
			c := &cluster{id: l, title: strings.TrimSpace(strings.TrimSuffix(l[10:], "{"))}
			g.clusters = append(g.clusters, c)
			stack = append(stack, c)
		case strings.HasPrefix(l, "note"), strings.HasPrefix(l, "style "), strings.HasPrefix(l, "classDef "), strings.HasPrefix(l, "cssClass "), strings.HasPrefix(l, "click "), strings.HasPrefix(l, "link "), strings.HasPrefix(l, "callback "):
		case strings.HasPrefix(l, "<<"):
			if i := strings.Index(l, ">>"); i > 0 {
				member(class(strings.TrimSpace(l[i+2:])), l[:i+2])
			}
		case reClassOpen.MatchString(l):
			m := reClassOpen.FindStringSubmatch(l)
			n := class(m[1])
			if m[2] != "" {
				n.label = label(m[2])
			}
			if len(stack) > 0 && n.cl == nil {
				n.cl = stack[len(stack)-1]
				n.cl.nodes = append(n.cl.nodes, n)
			}
			if m[3] != "" && m[4] == "" {
				cur = n
			}
		case reClassEdge.MatchString(l):
			m := reClassEdge.FindStringSubmatch(l)
			e := &edge{from: class(m[1]), to: class(m[7]), tail: heads[m[3]], head: heads[m[5]], length: 1}
			if m[4] == ".." {
				e.kind = dotted
			}
			e.label = strings.Join(strings.Fields(m[2]+" "+label(m[8])+" "+m[6]), " ")
			g.edges = append(g.edges, e)
		default:
			id, text, ok := strings.Cut(l, ":")
			if !ok {
				return nil, fmt.Errorf("can't read %q", l)
			}
			member(class(strings.TrimSpace(id)), text)
		}
	}
	return g, nil
}
