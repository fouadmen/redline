package diagram

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var requirementKinds = [...]string{"requirement", "functionalRequirement", "interfaceRequirement",
	"performanceRequirement", "physicalRequirement", "designConstraint", "element"}

var relationKinds = [...]string{"contains", "copies", "derives", "satisfies", "verifies", "refines", "traces"}

func requirementKind(word string) (string, bool) {
	for _, kind := range requirementKinds {
		if strings.EqualFold(word, kind) {
			return kind, true
		}
	}
	return "", false
}

func requirementValue(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 1 && s[0] == '"' && s[len(s)-1] == '"' {
		return withoutEmphasis(label(s))
	}
	return label(s)
}

func requirementField(kind, line string) (row, error) {
	key, value, ok := strings.Cut(line, ":")
	key = strings.ToLower(strings.TrimSpace(key))
	value = requirementValue(value)
	allowed := map[bool]string{true: " type docref ", false: " id text risk verifymethod "}[kind == "element"]
	if !ok || !strings.Contains(allowed, " "+key+" ") {
		return row{}, fmt.Errorf("can't read %q", line)
	}
	lower := strings.ToLower(value)
	switch {
	case key == "risk" && lower != "low" && lower != "medium" && lower != "high":
		return row{}, fmt.Errorf("a risk can't be %q", value)
	case key == "verifymethod" && lower != "analysis" && lower != "demonstration" && lower != "inspection" && lower != "test":
		return row{}, fmt.Errorf("a verify method can't be %q", value)
	case key == "verifymethod":
		key = "verify"
	case key == "docref":
		key = "doc"
	}
	return row{lead: key, text: value}, nil
}

type requirementParser struct {
	g               *graph
	relations       [][3]string
	open            *node
	kind            string
	classes, styles map[string][2]uint32
}

func requirementName(s string) (name, rest string) {
	s = strings.TrimSpace(s)
	if quoted, ok := strings.CutPrefix(s, `"`); ok {
		name, rest, _ = strings.Cut(quoted, `"`)
		return name, strings.TrimSpace(rest)
	}
	end := len(s)
	for _, stop := range []string{" - ", " <- ", " -> ", ":::", "{", "<-", "->"} {
		if i := strings.Index(s, stop); i >= 0 {
			end = min(end, i)
		}
	}
	return strings.TrimSpace(s[:end]), strings.TrimSpace(s[end:])
}

func (p *requirementParser) define(kind, rest string) error {
	name, rest := requirementName(rest)
	rest, opens := strings.CutSuffix(rest, "{")
	classes, styled := strings.CutPrefix(strings.TrimSpace(rest), ":::")
	body := ""
	if !opens {
		if classes, body, opens = strings.Cut(classes, "{"); !opens {
			return fmt.Errorf("can't read the %s %q", kind, name)
		}
	}
	if name == "" || !styled && strings.TrimSpace(rest) != "" && body == "" {
		return fmt.Errorf("can't read the %s %q", kind, name)
	}
	if p.g.byID[name] != nil {
		return fmt.Errorf("%q is defined twice", name)
	}
	n := p.g.node(name)
	n.shape, n.label, n.prose = table, "«"+kind+"»\n"+withoutEmphasis(label(name)), []row{}
	if styled {
		n.classes = strings.Split(strings.TrimSpace(classes), ",")
	}
	p.open, p.kind = n, kind
	if body, closed := strings.CutSuffix(strings.TrimSpace(body), "}"); closed {
		p.open = nil
		if strings.TrimSpace(body) != "" {
			return fmt.Errorf("put each field of %q on its own line", name)
		}
	}
	return nil
}

func (p *requirementParser) relation(line string) error {
	for s := line; s != ""; {
		first, rest := requirementName(s)
		backwards := false
		if after, ok := strings.CutPrefix(rest, "<-"); ok {
			backwards, rest = true, after
		} else if after, ok := strings.CutPrefix(rest, "-"); ok {
			rest = after
		} else {
			return fmt.Errorf("can't read %q", line)
		}
		kind, rest := requirementName(rest)
		arrow := "->"
		if backwards {
			arrow = "-"
		}
		rest, ok := strings.CutPrefix(rest, arrow)
		kind = strings.ToLower(kind)
		if !ok || !slices.Contains(relationKinds[:], kind) {
			return fmt.Errorf("can't read %q", line)
		}
		second, after := requirementName(rest)
		if first == "" || second == "" {
			return fmt.Errorf("can't read %q", line)
		}
		if backwards {
			first, second = second, first
		}
		p.relations = append(p.relations, [3]string{first, kind, second})
		s = after
	}
	return nil
}

func (p *requirementParser) statement(l string) error {
	if p.open != nil {
		if l == "}" {
			p.open = nil
			return nil
		}
		field, err := requirementField(p.kind, l)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(p.open.prose, func(r row) bool { return r.lead == field.lead }) {
			p.open.prose = append(p.open.prose, field)
		}
		return nil
	}
	word, rest, _ := strings.Cut(l, " ")
	rest = strings.TrimSpace(rest)
	if kind, ok := requirementKind(word); ok {
		return p.define(kind, rest)
	}
	switch word {
	case "direction":
		d := strings.ToUpper(rest)
		if !slices.Contains([]string{"TB", "TD", "BT", "LR", "RL"}, d) {
			return fmt.Errorf("can't read %q", l)
		}
		p.g.dir = direction(d)
		return nil
	case "style", "classDef":
		names, style, _ := strings.Cut(rest, " ")
		target := p.styles
		if word == "classDef" {
			target = p.classes
		}
		for _, name := range strings.Split(names, ",") {
			target[name] = colors(style)
		}
		return nil
	case "class":
		ids, classes, _ := strings.Cut(rest, " ")
		return p.addClasses(ids, classes)
	}
	if name, classes, ok := strings.Cut(l, ":::"); ok {
		return p.addClasses(strings.TrimSpace(name), classes)
	}
	return p.relation(l)
}

func (p *requirementParser) addClasses(ids, classes string) error {
	for _, id := range strings.Split(ids, ",") {
		n := p.g.byID[strings.TrimSpace(id)]
		if n == nil {
			return fmt.Errorf("there is nothing called %q", id)
		}
		n.classes = append(n.classes, strings.Split(strings.TrimSpace(classes), ",")...)
	}
	return nil
}

func (p *requirementParser) connect() error {
	for _, r := range p.relations {
		from, to := p.g.byID[r[0]], p.g.byID[r[2]]
		switch {
		case from == nil:
			return fmt.Errorf("there is nothing called %q", r[0])
		case to == nil:
			return fmt.Errorf("there is nothing called %q", r[2])
		}
		e := &edge{from: from, to: to, label: "«" + r[1] + "»", kind: dotted, head: "arrow", length: 1}
		if r[1] == "contains" {
			e.kind, e.head, e.tail = solid, "", "contains"
		}
		p.g.edges = append(p.g.edges, e)
	}
	return nil
}

func parseRequirements(lines []string) (*graph, error) {
	p := &requirementParser{g: newGraph(), classes: map[string][2]uint32{}, styles: map[string][2]uint32{}}
	for _, l := range lines {
		if strings.HasPrefix(l, "#") {
			continue
		}
		if err := p.statement(l); err != nil {
			return nil, err
		}
	}
	if p.open != nil {
		return nil, errors.New("a block has no closing `}`")
	}
	if err := p.connect(); err != nil {
		return nil, err
	}
	applyColors(p.g, p.classes, p.styles)
	return p.g, nil
}

func drawRequirements(lines []string, maxW int) (*Canvas, error) {
	g, err := parseRequirements(lines)
	if err != nil {
		return nil, err
	}
	c := g.draw(maxW)
	if c == nil {
		return nil, errors.New("this diagram is empty")
	}
	return c, nil
}
