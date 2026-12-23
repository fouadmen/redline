package diagram

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const maxElements = 300

type macroCall struct {
	name  string
	args  []string
	named map[string]string
}

func (m macroCall) arg(i int, name string) string {
	if v, ok := m.named[name]; ok {
		return label(v)
	}
	if i < len(m.args) {
		return label(m.args[i])
	}
	return ""
}

func readArgument(s string) (value, rest string, err error) {
	s = strings.TrimLeft(s, " \t")
	if quoted, ok := strings.CutPrefix(s, `"`); ok {
		value, rest, ok = strings.Cut(quoted, `"`)
		if !ok {
			return "", s, fmt.Errorf("a quote is not closed in %q", firstLine(s))
		}
		return value, rest, nil
	}
	end := strings.IndexAny(s, ",)\n")
	if end < 0 {
		end = len(s)
	}
	return strings.TrimSpace(s[:end]), s[end:], nil
}

func readMacro(name, s string) (m macroCall, rest string, err error) {
	m = macroCall{name: name, named: map[string]string{}}
	for s = strings.TrimLeft(s, " \t\n"); s != ""; s = strings.TrimLeft(s, " \t\n") {
		switch s[0] {
		case ')':
			return m, s[1:], nil
		case ',':
			s = s[1:]
			if next := strings.TrimLeft(s, " \t\n"); strings.HasPrefix(next, ",") || strings.HasPrefix(next, ")") {
				m.args = append(m.args, "")
			}
			continue
		}
		key := ""
		if named, ok := strings.CutPrefix(s, "$"); ok {
			if key, s, ok = strings.Cut(named, "="); !ok {
				break
			}
		}
		var value string
		if value, s, err = readArgument(s); err != nil {
			return m, s, err
		}
		if key != "" {
			m.named[strings.TrimSpace(key)] = value
		} else {
			m.args = append(m.args, value)
		}
	}
	return m, s, fmt.Errorf("%s has no closing `)`", name)
}

var c4Elements = [...]string{
	"Person", "Person_Ext", "System", "SystemDb", "SystemQueue", "System_Ext", "SystemDb_Ext", "SystemQueue_Ext",
	"Container", "ContainerDb", "ContainerQueue", "Container_Ext", "ContainerDb_Ext", "ContainerQueue_Ext",
	"Component", "ComponentDb", "ComponentQueue", "Component_Ext", "ComponentDb_Ext", "ComponentQueue_Ext",
}

func stereotype(name string) string {
	name, external := strings.CutSuffix(name, "_Ext")
	for _, kind := range [...]string{"Db", "Queue"} {
		if base, ok := strings.CutSuffix(name, kind); ok {
			name = base + " " + kind
		}
	}
	if external {
		name = "external " + name
	}
	return "«" + strings.ToLower(name) + "»"
}

func elementGlyphs(name string) string {
	person, external := strings.HasPrefix(name, "Person"), strings.HasSuffix(name, "_Ext")
	switch {
	case person && external:
		return "╭╮╰╯┄┆"
	case person:
		return "╭╮╰╯─│"
	case external:
		return "┌┐└┘┄┆"
	}
	return ""
}

type c4Parser struct {
	g         *graph
	title     string
	open      []*cluster
	dynamic   bool
	relations int
}

func (p *c4Parser) parent() *cluster {
	if len(p.open) == 0 {
		return nil
	}
	return p.open[len(p.open)-1]
}

func (p *c4Parser) element(m macroCall) error {
	alias, name := m.arg(0, "alias"), m.arg(1, "label")
	if alias == "" {
		return fmt.Errorf("%s needs a name", m.name)
	}
	if len(p.g.nodes) >= maxElements {
		return errors.New("this diagram is too big to draw")
	}
	technology, description := "", m.arg(2, "descr")
	if strings.HasPrefix(m.name, "Container") || strings.HasPrefix(m.name, "Component") {
		technology, description = m.arg(2, "techn"), m.arg(3, "descr")
	}
	n := p.g.node(alias)
	n.shape, n.glyphs, n.prose = table, elementGlyphs(m.name), []row{}
	n.label = stereotype(m.name) + "\n" + strings.Join(wrapName(name, 30, 30), "\n")
	if technology != "" {
		n.prose = append(n.prose, row{text: "[" + technology + "]"})
	}
	if description != "" {
		n.prose = append(n.prose, row{text: description})
	}
	if c := p.parent(); c != nil && n.cl == nil {
		n.cl = c
		c.nodes = append(c.nodes, n)
	}
	return nil
}

func (p *c4Parser) boundary(m macroCall) error {
	alias, name := m.arg(0, "alias"), m.arg(1, "label")
	if alias == "" {
		return fmt.Errorf("%s needs a name", m.name)
	}
	kind := m.arg(2, "type")
	switch m.name {
	case "Enterprise_Boundary":
		kind = "enterprise"
	case "System_Boundary":
		kind = "system"
	case "Container_Boundary":
		kind = "container"
	}
	title := name
	if kind != "" {
		title += " [" + kind + "]"
	}
	if description := m.arg(3, "descr"); description != "" && strings.Contains(m.name, "Node") {
		title += " " + description
	}
	title = strings.Join(strings.Fields(title), " ")
	c := &cluster{id: alias, title: title, parent: p.parent()}
	if c.parent != nil {
		c.parent.kids = append(c.parent.kids, c)
	}
	if len(p.open) >= maxNesting {
		return errors.New("these boundaries are nested too deeply to draw")
	}
	p.g.clusters = append(p.g.clusters, c)
	p.open = append(p.open, c)
	return nil
}

func (p *c4Parser) relation(m macroCall) error {
	if m.name == "RelIndex" && len(m.args) > 0 {
		m.args = m.args[1:]
	}
	from, to := p.g.byID[m.arg(0, "from")], p.g.byID[m.arg(1, "to")]
	if from == nil || to == nil {
		return fmt.Errorf("%s names something that is not there: %q, %q", m.name, m.arg(0, "from"), m.arg(1, "to"))
	}
	text := strings.ReplaceAll(m.arg(2, "label"), "\n", " ")
	if p.relations++; p.dynamic {
		text = strconv.Itoa(p.relations) + ". " + text
	}
	for _, extra := range []string{m.arg(3, "techn"), m.arg(4, "descr")} {
		if extra != "" {
			text += "\n[" + extra + "]"
		}
	}
	e := &edge{from: from, to: to, label: text, head: "arrow", length: 1}
	switch m.name {
	case "BiRel":
		e.tail = "arrow"
	case "Rel_Back":
		e.from, e.to = to, from
	case "Rel_U", "Rel_Up":
		e.from, e.to, e.head, e.tail = to, from, "", "arrow"
	}
	p.g.edges = append(p.g.edges, e)
	return nil
}

func (p *c4Parser) restyle(m macroCall) error {
	if m.name == "UpdateElementStyle" {
		n := p.g.byID[m.arg(0, "elementName")]
		if n == nil {
			return fmt.Errorf("there is nothing called %q to style", m.arg(0, "elementName"))
		}
		n.bg, n.fg, n.borderColor = color(m.arg(1, "bgColor")), color(m.arg(2, "fontColor")), color(m.arg(3, "borderColor"))
		return nil
	}
	from, to := p.g.byID[m.arg(0, "from")], p.g.byID[m.arg(1, "to")]
	for _, e := range p.g.edges {
		if e.from == from && e.to == to || e.from == to && e.to == from {
			e.lineColor = color(m.arg(3, "lineColor"))
			if e.lineColor == 0 {
				e.lineColor = color(m.arg(2, "textColor"))
			}
		}
	}
	return nil
}

func (p *c4Parser) macro(m macroCall) error {
	switch {
	case slices.Contains(c4Elements[:], m.name):
		return p.element(m)
	case m.name == "Boundary" || m.name == "Enterprise_Boundary" || m.name == "System_Boundary" || m.name == "Container_Boundary",
		m.name == "Deployment_Node" || m.name == "Node" || m.name == "Node_L" || m.name == "Node_R":
		return p.boundary(m)
	}
	switch m.name {
	case "Rel", "BiRel", "Rel_U", "Rel_Up", "Rel_D", "Rel_Down", "Rel_L", "Rel_Left", "Rel_R", "Rel_Right", "Rel_Back", "RelIndex":
		return p.relation(m)
	case "UpdateElementStyle", "UpdateRelStyle":
		return p.restyle(m)
	case "UpdateLayoutConfig", "Lay_U", "Lay_Up", "Lay_D", "Lay_Down", "Lay_L", "Lay_Left", "Lay_R", "Lay_Right":
		return nil
	}
	return fmt.Errorf("there is no C4 statement called %q", m.name)
}

func (p *c4Parser) statement(s string) (string, error) {
	if rest, ok := strings.CutPrefix(s, "}"); ok {
		if len(p.open) == 0 {
			return s, errors.New("there is a `}` without a boundary")
		}
		p.open = p.open[:len(p.open)-1]
		return rest, nil
	}
	end := strings.IndexFunc(s, func(r rune) bool { return !isWord(r) })
	if end < 0 {
		end = len(s)
	}
	word, rest := s[:end], s[end:]
	line, after, _ := strings.Cut(rest, "\n")
	switch word {
	case "title":
		p.title = label(line)
		return after, nil
	case "accDescription":
		return after, nil
	case "direction":
		d := strings.ToUpper(strings.TrimSpace(line))
		if !slices.Contains([]string{"TB", "BT", "LR", "RL"}, d) {
			return s, fmt.Errorf("can't read direction %q", d)
		}
		if len(p.open) == 0 {
			p.g.dir = direction(d)
		}
		return after, nil
	}
	inside, ok := strings.CutPrefix(strings.TrimLeft(rest, " \t"), "(")
	if !ok || word == "" {
		return s, fmt.Errorf("can't read %q", firstLine(s))
	}
	m, rest, err := readMacro(word, inside)
	if err != nil {
		return s, err
	}
	depth := len(p.open)
	if err := p.macro(m); err != nil {
		return s, err
	}
	if len(p.open) > depth {
		body, ok := strings.CutPrefix(strings.TrimLeft(rest, " \t\n"), "{")
		if !ok {
			return s, fmt.Errorf("%s needs a `{`", word)
		}
		return body, nil
	}
	return rest, nil
}

func parseC4(kind string, lines []string) (*graph, string, error) {
	p := &c4Parser{g: newGraph(), dynamic: kind == "C4Dynamic"}
	s := strings.Join(lines, "\n")
	for s = strings.TrimLeft(s, " \t\n"); s != ""; s = strings.TrimLeft(s, " \t\n") {
		var err error
		if s, err = p.statement(s); err != nil {
			return nil, "", err
		}
	}
	if len(p.open) > 0 {
		return nil, "", errors.New("a boundary has no closing `}`")
	}
	return p.g, p.title, nil
}

func drawC4(kind string, lines []string, maxW int) (*Canvas, error) {
	g, title, err := parseC4(kind, lines)
	if err != nil {
		return nil, err
	}
	g.bulky = true
	c := g.draw(maxW)
	if c == nil {
		return nil, errors.New("this diagram is empty")
	}
	return titled(c, title, maxW), nil
}
