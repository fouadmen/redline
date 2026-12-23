package diagram

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var cardinalities = [...]struct{ mark, count string }{
	{"one or zero", "0..1"}, {"zero or one", "0..1"}, {"one or more", "1..n"}, {"one or many", "1..n"},
	{"zero or more", "0..n"}, {"zero or many", "0..n"}, {"only one", "1"}, {"many(1)", "1..n"}, {"many(0)", "0..n"},
	{"many", "0..n"}, {"one", "1"}, {"1+", "1..n"}, {"0+", "0..n"}, {"1", "1"},
	{"|o", "0..1"}, {"o|", "0..1"}, {"||", "1"}, {"}o", "0..n"}, {"o{", "0..n"}, {"}|", "1..n"}, {"|{", "1..n"}, {"u", "parent"},
}

func readCardinality(s string) (count, rest string, ok bool) {
	for _, c := range cardinalities {
		rest, found := strings.CutPrefix(s, c.mark)
		endsInWord := isWord(rune(c.mark[len(c.mark)-1])) && c.mark != "u"
		cutsAWord := endsInWord && rest != "" && isWord(rune(rest[0]))
		if found && !cutsAWord {
			return c.count, strings.TrimSpace(rest), true
		}
	}
	return "", s, false
}

func readIdentification(s string) (dashed bool, rest string, ok bool) {
	for _, mark := range [...]string{"optionally to", "to", "..", "--", ".-", "-."} {
		if rest, found := strings.CutPrefix(s, mark); found {
			return mark != "to" && mark != "--", strings.TrimSpace(rest), true
		}
	}
	return false, s, false
}

type erEntity struct{ id, alias, classes string }

func readEntity(s string) (e erEntity, rest string) {
	if quoted, ok := strings.CutPrefix(s, `"`); ok {
		e.id, rest, _ = strings.Cut(quoted, `"`)
	} else {
		end := strings.IndexAny(s, " \t|}{:[")
		if end < 0 {
			end = len(s)
		}
		if end > 1 && s[end-1] == 'o' && strings.HasPrefix(s[end:], "{") {
			end--
		}
		e.id, rest = s[:end], s[end:]
	}
	rest = strings.TrimSpace(rest)
	if inside, ok := strings.CutPrefix(rest, "["); ok {
		e.alias, rest, _ = strings.Cut(inside, "]")
		rest = strings.TrimSpace(rest)
	}
	if classes, ok := strings.CutPrefix(rest, ":::"); ok {
		end := strings.IndexFunc(classes, func(r rune) bool { return r != ',' && r != '-' && !isWord(r) })
		if end < 0 {
			end = len(classes)
		}
		e.classes, rest = classes[:end], strings.TrimSpace(classes[end:])
	}
	return e, rest
}

type erRelation struct {
	from, to           erEntity
	fromCount, toCount string
	role               string
	dashed             bool
}

func readRelation(first erEntity, s string) (r erRelation, ok bool) {
	r.from = first
	if r.fromCount, s, ok = readCardinality(s); !ok {
		return r, false
	}
	if r.dashed, s, ok = readIdentification(s); !ok {
		return r, false
	}
	if r.toCount, s, ok = readCardinality(s); !ok {
		return r, false
	}
	r.to, s = readEntity(s)
	role, hasRole := strings.CutPrefix(s, ":")
	r.role = label(strings.TrimSpace(role))
	return r, hasRole && r.to.id != ""
}

func attributeWords(s string) []string {
	var out []string
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimLeft(s, " \t,") {
		end := strings.IndexAny(s, " \t,")
		if quote := s[0]; quote == '"' || quote == '`' {
			if closing := strings.IndexByte(s[1:], quote); closing >= 0 {
				end = closing + 2
			}
		}
		if end <= 0 {
			end = len(s)
		}
		out, s = append(out, s[:end]), s[end:]
	}
	return out
}

func isKey(w string) bool { return w == "PK" || w == "FK" || w == "UK" }

func attributes(line string) []row {
	words := attributeWords(line)
	var out []row
	for len(words) > 0 {
		if len(words) == 1 {
			return append(out, row{text: words[0]})
		}
		r := row{lead: generics(strings.Trim(words[0], "`")), text: generics(strings.Trim(words[1], "`"))}
		words = words[2:]
		var keys []string
		for len(words) > 0 && isKey(words[0]) {
			keys, words = append(keys, words[0]), words[1:]
		}
		r.tail = strings.Join(keys, ",")
		if len(words) > 0 && strings.HasPrefix(words[0], `"`) {
			r.tail, words = strings.TrimSpace(r.tail+" "+label(words[0])), words[1:]
		}
		out = append(out, r)
	}
	return out
}

type erParser struct {
	g               *graph
	groups          []*cluster
	open            *node
	classes, styles map[string][2]uint32
}

func (p *erParser) entity(e erEntity) *node {
	fresh := p.g.byID[e.id] == nil
	n := p.g.node(e.id)
	if fresh {
		n.shape, n.label = table, withoutEmphasis(label(e.id))
	}
	if e.alias != "" {
		n.label = withoutEmphasis(label(e.alias))
	}
	if e.classes != "" {
		n.classes = append(n.classes, strings.Split(e.classes, ",")...)
	}
	if len(p.groups) > 0 && n.cl == nil {
		n.cl = p.groups[len(p.groups)-1]
		n.cl.nodes = append(n.cl.nodes, n)
	}
	return n
}

func (p *erParser) openGroup(rest string) {
	c := &cluster{title: label(rest)}
	c.id = c.title
	if i := strings.IndexByte(rest, '['); i > 0 && strings.HasSuffix(rest, "]") {
		c.id, c.title = strings.Trim(strings.TrimSpace(rest[:i]), `"`), label(rest[i+1:len(rest)-1])
	}
	if len(p.groups) > 0 {
		c.parent = p.groups[len(p.groups)-1]
		c.parent.kids = append(c.parent.kids, c)
	}
	p.groups = append(p.groups, c)
	p.g.clusters = append(p.g.clusters, c)
}

func (p *erParser) statement(l string) error {
	word, rest, _ := strings.Cut(l, " ")
	rest = strings.TrimSpace(rest)
	switch word {
	case "subgraph":
		p.openGroup(rest)
		return nil
	case "end":
		if len(p.groups) > 0 {
			p.groups = p.groups[:len(p.groups)-1]
		}
		return nil
	case "direction":
		d := strings.ToUpper(rest)
		if !slices.Contains([]string{"TB", "TD", "BT", "LR", "RL"}, d) {
			return fmt.Errorf("can't read %q", l)
		}
		if len(p.groups) > 0 {
			p.groups[len(p.groups)-1].ownDir = direction(d)
		} else {
			p.g.dir = direction(d)
		}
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
		for _, id := range strings.Split(ids, ",") {
			if n := p.g.byID[id]; n != nil {
				n.classes = append(n.classes, strings.Split(strings.TrimSpace(classes), ",")...)
			}
		}
		return nil
	}

	first, after := readEntity(l)
	if first.id == "" {
		return fmt.Errorf("can't read %q", l)
	}
	if r, ok := readRelation(first, after); ok {
		e := &edge{from: p.entity(r.from), to: p.entity(r.to), label: r.role, fromText: r.fromCount, toText: r.toCount, length: 1}
		if r.dashed {
			e.kind = dotted
		}
		p.g.edges = append(p.g.edges, e)
		return nil
	}
	body, opens := strings.CutPrefix(after, "{")
	if !opens && after != "" {
		return fmt.Errorf("can't read %q", l)
	}
	n := p.entity(first)
	if !opens {
		return nil
	}
	body, closed := strings.CutSuffix(strings.TrimSpace(body), "}")
	n.rows = append(n.rows, attributes(body)...)
	if !closed {
		p.open = n
	}
	return nil
}

func (p *erParser) linkGroups() {
	for _, c := range p.g.clusters {
		if n := p.g.byID[c.id]; n != nil && len(n.rows) == 0 {
			n.shape, n.label = square, n.id
		}
	}
	p.g.edgesNameGroups = true
}

func parseER(lines []string) (*graph, error) {
	p := &erParser{g: newGraph(), classes: map[string][2]uint32{}, styles: map[string][2]uint32{}}
	for _, l := range lines {
		if p.open != nil {
			body, closed := strings.CutSuffix(l, "}")
			p.open.rows = append(p.open.rows, attributes(body)...)
			if closed {
				p.open = nil
			}
			continue
		}
		if err := p.statement(strings.TrimSpace(strings.TrimSuffix(l, ";"))); err != nil {
			return nil, err
		}
	}
	if p.open != nil {
		return nil, errors.New("an entity has no closing `}`")
	}
	applyColors(p.g, p.classes, p.styles)
	p.linkGroups()
	return p.g, nil
}
