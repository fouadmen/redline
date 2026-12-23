package diagram

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	maxDotNodes = 400
	maxDotEdges = 800
)

type dotToken struct {
	kind   byte
	text   string
	quoted bool
}

const (
	dotEnd  = byte(0)
	dotID   = byte('i')
	dotHTML = byte('h')
	dotTo   = byte('>')
	dotLink = byte('~')
)

type dotLexer struct {
	src string
	at  int
}

func (l *dotLexer) skip() error {
	for l.at < len(l.src) {
		rest := l.src[l.at:]
		switch {
		case rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\n' || rest[0] == '\r':
			l.at++
		case rest[0] == '#' || strings.HasPrefix(rest, "//"):
			end := strings.IndexByte(rest, '\n')
			if end < 0 {
				end = len(rest)
			}
			l.at += end
		case strings.HasPrefix(rest, "/*"):
			end := strings.Index(rest[2:], "*/")
			if end < 0 {
				return errors.New("a comment is not closed")
			}
			l.at += end + 4
		default:
			return nil
		}
	}
	return nil
}

func isDotName(c byte) bool {
	return c == '_' || c >= 0x80 || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func (l *dotLexer) quotedString() (string, error) {
	var b strings.Builder
	for i := l.at + 1; i < len(l.src); i++ {
		switch c := l.src[i]; {
		case c == '"':
			l.at = i + 1
			return b.String(), nil
		case c == '\\' && i+1 < len(l.src):
			switch next := l.src[i+1]; next {
			case '"':
				b.WriteByte('"')
			case '\n':
			default:
				b.WriteByte('\\')
				b.WriteByte(next)
			}
			i++
		default:
			b.WriteByte(c)
		}
	}
	return "", errors.New("a quote is not closed")
}

func (l *dotLexer) htmlString() (string, error) {
	depth := 0
	for i := l.at; i < len(l.src); i++ {
		switch l.src[i] {
		case '<':
			depth++
		case '>':
			if depth--; depth == 0 {
				text := l.src[l.at+1 : i]
				l.at = i + 1
				return text, nil
			}
		}
	}
	return "", errors.New("an HTML label is not closed")
}

func (l *dotLexer) next() (dotToken, error) {
	if err := l.skip(); err != nil {
		return dotToken{}, err
	}
	if l.at >= len(l.src) {
		return dotToken{}, nil
	}
	rest := l.src[l.at:]
	switch c := rest[0]; {
	case c == '"':
		text, err := l.quotedString()
		return dotToken{kind: dotID, text: text, quoted: true}, err
	case c == '<':
		text, err := l.htmlString()
		return dotToken{kind: dotHTML, text: text, quoted: true}, err
	case strings.HasPrefix(rest, "->"):
		l.at += 2
		return dotToken{kind: dotTo, text: "->"}, nil
	case strings.HasPrefix(rest, "--"):
		l.at += 2
		return dotToken{kind: dotLink, text: "--"}, nil
	case isDotName(c) || c == '.' || c == '-':
		end := 1
		for end < len(rest) && (isDotName(rest[end]) || rest[end] == '.') {
			end++
		}
		l.at += end
		return dotToken{kind: dotID, text: rest[:end]}, nil
	case strings.IndexByte("{}[]=;,:+", c) >= 0:
		l.at++
		return dotToken{kind: c, text: rest[:1]}, nil
	default:
		return dotToken{}, fmt.Errorf("can't read %q", firstLine(rest))
	}
}

type dotAttr struct {
	key, value string
	html       bool
}

type dotAttrs []dotAttr

func (a dotAttrs) find(key string) (dotAttr, bool) {
	for i := len(a) - 1; i >= 0; i-- {
		if a[i].key == key {
			return a[i], true
		}
	}
	return dotAttr{}, false
}

func (a dotAttrs) get(key string) string {
	found, _ := a.find(key)
	return found.value
}

type dotNode struct {
	name    string
	attrs   dotAttrs
	cluster *cluster
}

type dotEnding struct {
	node *dotNode
	port string
}

type dotEdge struct {
	from, to dotEnding
	attrs    dotAttrs
}

type dotGraphFile struct {
	name             string
	directed, strict bool
	attrs            dotAttrs
	nodes            []*dotNode
	byName           map[string]*dotNode
	edges            []*dotEdge
	byEnds           map[[2]*dotNode]*dotEdge
	clusters         []*cluster
	clusterAttrs     map[*cluster]dotAttrs
}

type dotScope struct {
	node, edge, graph dotAttrs
	cluster           *cluster
	depth             int
	members           []*dotNode
	seen              map[*dotNode]bool
}

type dotParser struct {
	lex   dotLexer
	token dotToken
	g     *dotGraphFile
}

func (p *dotParser) advance() (err error) {
	p.token, err = p.lex.next()
	return err
}

func (p *dotParser) keyword(word string) bool {
	return p.token.kind == dotID && !p.token.quoted && strings.EqualFold(p.token.text, word)
}

func (p *dotParser) expect(kind byte, what string) error {
	if p.token.kind != kind {
		return fmt.Errorf("expected %s near %q", what, tokenText(p.token))
	}
	return p.advance()
}

func tokenText(t dotToken) string {
	if t.kind == dotEnd {
		return "the end"
	}
	return t.text
}

func (p *dotParser) id() (dotToken, error) {
	t := p.token
	if t.kind != dotID && t.kind != dotHTML {
		return t, fmt.Errorf("expected a name near %q", tokenText(t))
	}
	if err := p.advance(); err != nil {
		return t, err
	}
	for t.quoted && t.kind == dotID && p.token.kind == '+' {
		if err := p.advance(); err != nil {
			return t, err
		}
		if p.token.kind != dotID || !p.token.quoted {
			return t, errors.New("only quoted texts can be joined with +")
		}
		t.text += p.token.text
		if err := p.advance(); err != nil {
			return t, err
		}
	}
	return t, nil
}

func (p *dotParser) attributeLists(into dotAttrs) (dotAttrs, error) {
	for p.token.kind == '[' {
		if err := p.advance(); err != nil {
			return into, err
		}
		for p.token.kind != ']' {
			if p.token.kind == ';' || p.token.kind == ',' {
				if err := p.advance(); err != nil {
					return into, err
				}
				continue
			}
			key, err := p.id()
			if err != nil {
				return into, err
			}
			value := dotToken{kind: dotID, text: "true"}
			if p.token.kind == '=' {
				if err := p.advance(); err != nil {
					return into, err
				}
				if value, err = p.id(); err != nil {
					return into, err
				}
			}
			into = append(into, dotAttr{key.text, value.text, value.kind == dotHTML})
		}
		if err := p.advance(); err != nil {
			return into, err
		}
	}
	return into, nil
}

func (s *dotScope) mention(n *dotNode) {
	if !s.seen[n] {
		s.seen[n] = true
		s.members = append(s.members, n)
	}
}

func (p *dotParser) node(name string, s *dotScope) (*dotNode, error) {
	n := p.g.byName[name]
	if n == nil {
		if len(p.g.nodes) >= maxDotNodes {
			return nil, errors.New("this graph is too big to draw")
		}
		n = &dotNode{name: name, attrs: slices.Clip(s.node)}
		p.g.byName[name] = n
		p.g.nodes = append(p.g.nodes, n)
	}
	if s.cluster != nil && (n.cluster == nil || within(s.cluster, n.cluster)) {
		n.cluster = s.cluster
	}
	s.mention(n)
	return n, nil
}

func (p *dotParser) port() (string, error) {
	port := ""
	for i := 0; i < 2 && p.token.kind == ':'; i++ {
		if err := p.advance(); err != nil {
			return "", err
		}
		t, err := p.id()
		if err != nil {
			return "", err
		}
		if i == 0 {
			port = t.text
		}
	}
	return port, nil
}

func (p *dotParser) endings(s *dotScope) ([]dotEnding, error) {
	if p.token.kind == '{' || p.keyword("subgraph") {
		members, err := p.subgraph(s)
		if err != nil {
			return nil, err
		}
		out := make([]dotEnding, len(members))
		for i, n := range members {
			out[i] = dotEnding{node: n}
		}
		return out, nil
	}
	var out []dotEnding
	for {
		name, err := p.id()
		if err != nil {
			return nil, err
		}
		port, err := p.port()
		if err != nil {
			return nil, err
		}
		n, err := p.node(name.text, s)
		if err != nil {
			return nil, err
		}
		out = append(out, dotEnding{n, port})
		if p.token.kind != ',' {
			return out, nil
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
	}
}

func (p *dotParser) subgraph(parent *dotScope) ([]*dotNode, error) {
	name := ""
	if p.keyword("subgraph") {
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.token.kind == dotID {
			t, err := p.id()
			if err != nil {
				return nil, err
			}
			name = t.text
		}
	}
	if err := p.expect('{', "`{`"); err != nil {
		return nil, err
	}
	s := &dotScope{node: slices.Clip(parent.node), edge: slices.Clip(parent.edge), cluster: parent.cluster, depth: parent.depth + 1, seen: map[*dotNode]bool{}}
	if s.depth > maxNesting {
		return nil, errors.New("these subgraphs are nested too deeply to draw")
	}
	if strings.HasPrefix(name, "cluster") {
		c := &cluster{id: name, parent: parent.cluster}
		if c.parent != nil {
			c.parent.kids = append(c.parent.kids, c)
		}
		p.g.clusters = append(p.g.clusters, c)
		s.cluster = c
	}
	if err := p.statements(s); err != nil {
		return nil, err
	}
	if s.cluster != parent.cluster {
		p.g.clusterAttrs[s.cluster] = s.graph
	}
	if err := p.expect('}', "`}`"); err != nil {
		return nil, err
	}
	for _, n := range s.members {
		parent.mention(n)
	}
	return s.members, nil
}

func (p *dotParser) connect(from, to dotEnding, attrs dotAttrs) error {
	key := [2]*dotNode{from.node, to.node}
	if p.g.strict {
		old := p.g.byEnds[key]
		if old == nil && !p.g.directed {
			old = p.g.byEnds[[2]*dotNode{to.node, from.node}]
		}
		if old != nil {
			old.attrs = append(old.attrs, attrs...)
			return nil
		}
	}
	if len(p.g.edges) >= maxDotEdges {
		return errors.New("this graph is too big to draw")
	}
	e := &dotEdge{from, to, attrs}
	p.g.byEnds[key] = e
	p.g.edges = append(p.g.edges, e)
	return nil
}

func (p *dotParser) statement(s *dotScope) error {
	for _, kind := range [...]struct {
		word string
		into *dotAttrs
	}{{"node", &s.node}, {"edge", &s.edge}, {"graph", &s.graph}} {
		if p.keyword(kind.word) {
			if err := p.advance(); err != nil {
				return err
			}
			if p.token.kind != '[' {
				return fmt.Errorf("%s needs `[`", kind.word)
			}
			var err error
			*kind.into, err = p.attributeLists(*kind.into)
			return err
		}
	}
	if p.token.kind == dotID && !p.keyword("subgraph") {
		saved, token := p.lex, p.token
		name, err := p.id()
		if err != nil {
			return err
		}
		if p.token.kind == '=' {
			if err := p.advance(); err != nil {
				return err
			}
			value, err := p.id()
			s.graph = append(s.graph, dotAttr{name.text, value.text, value.kind == dotHTML})
			return err
		}
		p.lex, p.token = saved, token
	}
	first, err := p.endings(s)
	if err != nil {
		return err
	}
	chain := [][]dotEnding{first}
	for p.token.kind == dotTo || p.token.kind == dotLink {
		switch {
		case p.g.directed && p.token.kind == dotLink:
			return errors.New("a digraph joins nodes with ->")
		case !p.g.directed && p.token.kind == dotTo:
			return errors.New("an undirected graph joins nodes with --")
		}
		if err := p.advance(); err != nil {
			return err
		}
		next, err := p.endings(s)
		if err != nil {
			return err
		}
		chain = append(chain, next)
	}
	attrs, err := p.attributeLists(nil)
	if err != nil {
		return err
	}
	if len(chain) == 1 {
		for _, e := range first {
			e.node.attrs = append(e.node.attrs, attrs...)
		}
		return nil
	}
	all := append(slices.Clip(s.edge), attrs...)
	for i := 1; i < len(chain); i++ {
		for _, from := range chain[i-1] {
			for _, to := range chain[i] {
				if err := p.connect(from, to, slices.Clip(all)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (p *dotParser) statements(s *dotScope) error {
	for p.token.kind != '}' && p.token.kind != dotEnd {
		if p.token.kind == ';' {
			if err := p.advance(); err != nil {
				return err
			}
			continue
		}
		if err := p.statement(s); err != nil {
			return err
		}
	}
	return nil
}

func (p *dotParser) graph() (*dotGraphFile, error) {
	g := &dotGraphFile{byName: map[string]*dotNode{}, byEnds: map[[2]*dotNode]*dotEdge{}, clusterAttrs: map[*cluster]dotAttrs{}}
	p.g = g
	if p.keyword("strict") {
		g.strict = true
		if err := p.advance(); err != nil {
			return nil, err
		}
	}
	switch {
	case p.keyword("digraph"):
		g.directed = true
	case !p.keyword("graph"):
		return nil, fmt.Errorf("a graph starts with `graph` or `digraph`, not %q", tokenText(p.token))
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.token.kind == dotID || p.token.kind == dotHTML {
		name, err := p.id()
		if err != nil {
			return nil, err
		}
		g.name = name.text
	}
	if err := p.expect('{', "`{`"); err != nil {
		return nil, err
	}
	root := &dotScope{seen: map[*dotNode]bool{}}
	if err := p.statements(root); err != nil {
		return nil, err
	}
	g.attrs = root.graph
	return g, p.expect('}', "`}`")
}

func parseDot(src string) ([]*dotGraphFile, error) {
	p := &dotParser{lex: dotLexer{src: src}}
	if err := p.advance(); err != nil {
		return nil, err
	}
	var out []*dotGraphFile
	for p.token.kind != dotEnd {
		g, err := p.graph()
		if err != nil {
			return nil, err
		}
		if out = append(out, g); len(out) > maxNesting {
			return nil, errors.New("there are too many graphs to draw")
		}
	}
	if len(out) == 0 {
		return nil, errors.New("this graph is empty")
	}
	return out, nil
}
