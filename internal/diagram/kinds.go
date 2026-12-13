package diagram

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	reStateEdge  = regexp.MustCompile(`^(\[\*\]|[^\s:]+)\s*-->\s*(\[\*\]|[^\s:]+)\s*(?::\s*(.*))?$`)
	reStateAlias = regexp.MustCompile(`^state\s+"([^"]*)"\s+as\s+(\S+)\s*(\{)?$`)
	reStateOpen  = regexp.MustCompile(`^state\s+(\S+)\s*\{$`)
	reStateKind  = regexp.MustCompile(`^state\s+(\S+)\s+<<(\w+)>>$`)
	reStateText  = regexp.MustCompile(`^([^\s:]+)\s*:\s*(.*)$`)
	reNote       = regexp.MustCompile(`(?i)^note\s+(?:left of|right of|over|for)\s+([^:]+?)\s*(?::\s*(.*))?$`)
)

func parseState(lines []string) (*graph, error) {
	g := newGraph()
	var stack []*cluster
	top := func() *cluster {
		if len(stack) == 0 {
			return nil
		}
		return stack[len(stack)-1]
	}
	get := func(id string, first bool) *node {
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
		id, class, _ := strings.Cut(id, ":::")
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
	open := func(id, title string) {
		c := &cluster{id: id, title: title, parent: top()}
		if c.parent != nil {
			c.parent.kids = append(c.parent.kids, c)
		}
		g.clusters = append(g.clusters, c)
		stack = append(stack, c)
	}
	notes := 0
	addNote := func(at, text string) {
		notes++
		n := g.node(fmt.Sprintf("note %d", notes))
		n.label, n.shape, n.cl = label(text), note, g.node(at).cl
		g.edges = append(g.edges, &edge{from: g.node(at), to: n, kind: dotted, length: 1})
	}
	for i := 0; i < len(lines); i++ {
		l := strings.TrimSuffix(lines[i], ";")
		switch {
		case l == "}":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case l == "--": // regions side by side
		case strings.HasPrefix(l, "direction "):
			if len(stack) == 0 {
				g.dir = direction(l[10:])
			}
		case strings.HasPrefix(l, "classDef "), strings.HasPrefix(l, "class "), strings.HasPrefix(l, "style "), strings.HasPrefix(l, "hide "), strings.HasPrefix(l, "scale "):
		case reStateAlias.MatchString(l):
			m := reStateAlias.FindStringSubmatch(l)
			if m[3] != "" {
				open(m[2], label(m[1]))
			} else {
				get(m[2], false).label = label(m[1])
			}
		case reStateOpen.MatchString(l):
			id := reStateOpen.FindStringSubmatch(l)[1]
			open(id, id)
		case reStateKind.MatchString(l):
			m := reStateKind.FindStringSubmatch(l)
			n := get(m[1], false)
			n.shape, n.label = diamond, " "
			if m[2] == "fork" || m[2] == "join" {
				n.shape, n.label = square, strings.Repeat("━", 9)
			}
		case reNote.MatchString(l):
			m := reNote.FindStringSubmatch(l)
			text := m[2]
			if text == "" {
				var body []string
				for i++; i < len(lines) && !strings.EqualFold(lines[i], "end note"); i++ {
					body = append(body, lines[i])
				}
				text = strings.Join(body, "\n")
			}
			get(m[1], false)
			addNote(m[1], text)
		case reStateEdge.MatchString(l):
			m := reStateEdge.FindStringSubmatch(l)
			a, b := get(m[1], true), get(m[2], false)
			g.edges = append(g.edges, &edge{from: a, to: b, label: label(m[3]), head: "arrow", length: 1})
		case strings.HasPrefix(l, "state "):
			get(strings.Trim(strings.TrimSpace(l[6:]), `"`), false)
		case reStateText.MatchString(l):
			m := reStateText.FindStringSubmatch(l)
			n := get(m[1], false)
			if n.label == n.id {
				n.label = label(m[2])
			} else {
				n.label += "\n" + label(m[2])
			}
		default:
			get(l, false)
		}
	}
	// A state that is also a group: point at what is inside.
	f := &flow{g: g}
	for _, c := range g.clusters {
		if n := g.byID[c.id]; n != nil {
			n.shape = square
		}
	}
	f.linkClusters()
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
