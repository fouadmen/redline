package diagram

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

func generics(s string) string {
	if !strings.Contains(s, "~") {
		return s
	}
	out := []byte(s)
	from := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || strings.IndexByte(" (),", s[i]) >= 0 {
			pairTildes(out[from:i])
			from = i + 1
		}
	}
	return string(out)
}

func pairTildes(word []byte) {
	var at []int
	for i, b := range word {
		if b == '~' {
			at = append(at, i)
		}
	}
	if len(at)%2 == 1 {
		at = at[1:]
	}
	for i := range len(at) / 2 {
		word[at[i]], word[at[len(at)-1-i]] = '<', '>'
	}
}

func readClassName(s string) (name, generic, rest string) {
	if quoted, ok := strings.CutPrefix(s, "`"); ok {
		name, rest, _ = strings.Cut(quoted, "`")
	} else {
		i := 0
		for i < len(s) && !strings.ContainsRune(" \t<*\"`:{[~()|>=", rune(s[i])) && !strings.HasPrefix(s[i:], "--") && !strings.HasPrefix(s[i:], "..") {
			i++
		}
		name, rest = s[:i], s[i:]
	}
	if strings.HasPrefix(rest, "~") {
		end := strings.IndexAny(rest, " \t{[:\"")
		if end < 0 {
			end = len(rest)
		}
		if last := strings.LastIndexByte(rest[:end], '~'); last > 0 {
			generic, rest = rest[:last+1], rest[last+1:]
		}
	}
	return name, generic, strings.TrimSpace(rest)
}

var relationEnds = [...]struct{ mark, head string }{
	{"<|", "triangle"}, {"|>", "triangle"}, {"()", "circle"}, {"*", "diamond"}, {"o", "hollow"}, {"<", "arrow"}, {">", "arrow"},
}

func readRelationEnd(s string) (head, rest string) {
	for _, e := range relationEnds {
		rest, ok := strings.CutPrefix(s, e.mark)
		startsAWord := e.mark == "o" && rest != "" && isWord(rune(rest[0]))
		if ok && !startsAWord {
			return e.head, strings.TrimSpace(rest)
		}
	}
	return "", s
}

func readQuoted(s string) (text, rest string) {
	if quoted, ok := strings.CutPrefix(s, `"`); ok {
		if text, rest, ok = strings.Cut(quoted, `"`); ok {
			return text, strings.TrimSpace(rest)
		}
	}
	return "", s
}

type classRelation struct {
	edge             edge
	from, to         string
	fromType, toType string
}

func readClassRelation(from, fromGeneric, s string) (r classRelation, ok bool) {
	r.from, r.fromType = from, fromGeneric
	r.edge.fromText, s = readQuoted(s)
	r.edge.tail, s = readRelationEnd(s)
	rest, solidLine := strings.CutPrefix(s, "--")
	if !solidLine {
		var dashedLine bool
		if rest, dashedLine = strings.CutPrefix(s, ".."); !dashedLine {
			return r, false
		}
		r.edge.kind = dotted
	}
	r.edge.head, s = readRelationEnd(strings.TrimSpace(rest))
	r.edge.toText, s = readQuoted(s)
	r.to, r.toType, s = readClassName(s)
	text, labelled := strings.CutPrefix(s, ":")
	if labelled {
		r.edge.label = label(strings.TrimSpace(text))
	} else if s != "" {
		return r, false
	}
	return r, r.to != ""
}

type classParser struct {
	g               *graph
	namespaces      []*cluster
	open            *node
	declared        map[*node]bool
	classes, styles map[string][2]uint32
	notes           int
}

func (p *classParser) namespace() *cluster {
	if len(p.namespaces) == 0 {
		return nil
	}
	return p.namespaces[len(p.namespaces)-1]
}

func (p *classParser) place(n *node, c *cluster) {
	if c != nil && n.cl == nil {
		n.cl = c
		c.nodes = append(c.nodes, n)
	}
}

func (p *classParser) class(name, generic string) *node {
	fresh := p.g.byID[name] == nil
	n := p.g.node(name)
	if fresh {
		n.shape = table
	}
	if generic != "" && !strings.Contains(n.label, "<") {
		n.label = strings.Replace(n.label, name, name+generics(generic), 1)
	}
	return n
}

func (p *classParser) declare(name, generic string) *node {
	n := p.class(name, generic)
	p.declared[n] = true
	return n
}

func (p *classParser) member(n *node, s string) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
	case strings.HasPrefix(s, "<<"):
		n.label = "«" + strings.Trim(s, "<> ") + "» " + n.label
	default:
		n.rows = append(n.rows, row{text: generics(strings.Trim(s, "`"))})
	}
}

func (p *classParser) openNamespace(rest string) error {
	rest, opens := strings.CutSuffix(rest, "{")
	rest = strings.TrimSpace(rest)
	title := ""
	if i := strings.IndexByte(rest, '['); i >= 0 && strings.HasSuffix(rest, "]") {
		rest, title = strings.TrimSpace(rest[:i]), label(rest[i+1:len(rest)-1])
	}
	if rest == "" || !opens {
		return errors.New("a namespace needs a name and `{`")
	}
	parent := p.namespace()
	path := strings.Split(strings.Trim(rest, "`"), ".")
	for i, part := range path {
		id := part
		if parent != nil {
			id = parent.id + "." + part
		}
		k := slices.IndexFunc(p.g.clusters, func(c *cluster) bool { return c.id == id })
		if k < 0 {
			c := &cluster{id: id, title: part, parent: parent}
			if parent != nil {
				parent.kids = append(parent.kids, c)
			}
			p.g.clusters = append(p.g.clusters, c)
			k = len(p.g.clusters) - 1
		}
		parent = p.g.clusters[k]
		if i == len(path)-1 && title != "" {
			parent.title = title
		}
	}
	p.namespaces = append(p.namespaces, parent)
	return nil
}

func (p *classParser) note(rest string) error {
	target := ""
	if on, ok := strings.CutPrefix(rest, "for "); ok {
		var generic string
		target, generic, rest = readClassName(strings.TrimSpace(on))
		p.class(target, generic)
	}
	text, after := readQuoted(rest)
	if after != "" || text == "" {
		return fmt.Errorf("can't read the note %q", rest)
	}
	p.notes++
	n := p.g.node(fmt.Sprintf("\x00note %d", p.notes))
	n.label, n.shape = label(text), note
	at := p.namespace()
	if target != "" {
		of := p.g.byID[target]
		at = of.cl
		p.g.edges = append(p.g.edges, &edge{from: n, to: of, kind: dotted, length: 1})
	}
	p.place(n, at)
	return nil
}

func (p *classParser) classStatement(rest string) error {
	name, generic, rest := readClassName(rest)
	if name == "" {
		return errors.New("a class needs a name")
	}
	n := p.declare(name, generic)
	p.place(n, p.namespace())
	if inside, ok := strings.CutPrefix(rest, "["); ok {
		text, after, closed := strings.Cut(inside, "]")
		if !closed {
			return fmt.Errorf("can't read %q", rest)
		}
		n.label = strings.Replace(n.label, name, label(text), 1)
		rest = strings.TrimSpace(after)
	}
	if style, ok := strings.CutPrefix(rest, ":::"); ok {
		var after string
		style, after, _ = strings.Cut(style, " ")
		style, brace, opens := strings.Cut(style, "{")
		if opens {
			after = "{" + brace + " " + after
		}
		n.classes = append(n.classes, style)
		rest = strings.TrimSpace(after)
	}
	if annotated, ok := strings.CutPrefix(rest, "<<"); ok {
		kind, after, closed := strings.Cut(annotated, ">>")
		if !closed {
			return fmt.Errorf("can't read %q", rest)
		}
		p.member(n, "<<"+kind+">>")
		rest = strings.TrimSpace(after)
	}
	body, opens := strings.CutPrefix(rest, "{")
	if !opens {
		if rest != "" {
			return fmt.Errorf("can't read %q", rest)
		}
		return nil
	}
	body, closed := strings.CutSuffix(strings.TrimSpace(body), "}")
	p.member(n, body)
	if !closed {
		p.open = n
	}
	return nil
}

func (p *classParser) statement(l string) error {
	word, rest, _ := strings.Cut(l, " ")
	rest = strings.TrimSpace(rest)
	switch word {
	case "}":
		if len(p.namespaces) > 0 {
			p.namespaces = p.namespaces[:len(p.namespaces)-1]
		}
		return nil
	case "namespace":
		return p.openNamespace(rest)
	case "class":
		return p.classStatement(rest)
	case "note":
		return p.note(rest)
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
	case "cssClass":
		ids, style := readQuoted(rest)
		for _, id := range strings.Split(ids, ",") {
			if n := p.g.byID[strings.TrimSpace(id)]; n != nil {
				n.classes = append(n.classes, style)
			}
		}
		return nil
	case "click", "link", "callback":
		return nil
	}
	if annotated, ok := strings.CutPrefix(l, "<<"); ok {
		kind, rest, closed := strings.Cut(annotated, ">>")
		name, generic, after := readClassName(strings.TrimSpace(rest))
		if !closed || name == "" || after != "" {
			return fmt.Errorf("can't read %q", l)
		}
		p.member(p.declare(name, generic), "<<"+kind+">>")
		return nil
	}
	name, generic, after := readClassName(l)
	if name == "" {
		return fmt.Errorf("can't read %q", l)
	}
	if r, ok := readClassRelation(name, generic, after); ok {
		e := r.edge
		e.from, e.to, e.length = p.class(r.from, r.fromType), p.class(r.to, r.toType), 1
		p.g.edges = append(p.g.edges, &e)
		return nil
	}
	member, ok := strings.CutPrefix(after, ":")
	if !ok {
		return fmt.Errorf("can't read %q", l)
	}
	n := p.declare(name, generic)
	p.place(n, p.namespace())
	p.member(n, member)
	return nil
}

func (p *classParser) takeInlineStyle(l string) string {
	before, inline, ok := strings.Cut(l, ":::")
	words := strings.Fields(before)
	if !ok || strings.HasPrefix(l, "class ") || strings.Contains(before, ":") || len(words) == 0 {
		return l
	}
	name, _, _ := readClassName(words[len(words)-1])
	style, after, _ := strings.Cut(inline, " ")
	n := p.declare(name, "")
	n.classes = append(n.classes, style)
	return strings.TrimSpace(before + " " + after)
}

func (p *classParser) separateLollipops() {
	for i, e := range p.g.edges {
		for _, end := range [...]struct {
			node **node
			head string
		}{{&e.from, e.tail}, {&e.to, e.head}} {
			n := *end.node
			if end.head != "circle" || p.declared[n] || len(n.rows) > 0 {
				continue
			}
			own := p.g.node(fmt.Sprintf("\x00interface %d %s", i, n.id))
			own.label, own.shape = n.label, borderless
			*end.node = own
		}
	}
	linked := map[*node]bool{}
	for _, e := range p.g.edges {
		linked[e.from], linked[e.to] = true, true
	}
	p.g.nodes = slices.DeleteFunc(p.g.nodes, func(n *node) bool { return !linked[n] && !p.declared[n] && n.shape == table })
}

func methodsLast(rows []row) []row {
	isMethod := func(r row) int {
		if strings.Contains(r.text, "(") {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(rows, func(a, b row) int { return isMethod(a) - isMethod(b) })
	if i := slices.IndexFunc(rows, func(r row) bool { return isMethod(r) == 1 }); i > 0 {
		rows = slices.Insert(rows, i, row{rule: true})
	}
	return rows
}

func withoutTrailingComment(l string) string {
	quoted := false
	for i := 0; i < len(l); i++ {
		switch {
		case l[i] == '"':
			quoted = !quoted
		case !quoted && strings.HasPrefix(l[i:], "%%"):
			return strings.TrimSpace(l[:i])
		}
	}
	return l
}

func parseClass(lines []string) (*graph, error) {
	p := &classParser{g: newGraph(), declared: map[*node]bool{}, classes: map[string][2]uint32{}, styles: map[string][2]uint32{}}
	for _, l := range lines {
		l = withoutTrailingComment(l)
		if p.open != nil {
			body, closed := strings.CutSuffix(l, "}")
			p.member(p.open, body)
			if closed {
				p.open = nil
			}
			continue
		}
		if l == "" {
			continue
		}
		l = p.takeInlineStyle(l)
		if err := p.statement(l); err != nil {
			return nil, err
		}
	}
	if p.open != nil {
		return nil, errors.New("a class has no closing `}`")
	}
	for _, n := range p.g.nodes {
		n.rows = methodsLast(n.rows)
	}
	p.separateLollipops()
	applyColors(p.g, p.classes, p.styles)
	return p.g, nil
}
