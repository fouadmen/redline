package diagram

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

type arrow struct {
	mark, head             string
	dashed, both, atSource bool
}

var arrows = [...]arrow{
	{mark: "<<-->>", head: "arrow", dashed: true, both: true}, {mark: "<<->>", head: "arrow", both: true},
	{mark: "-->>", head: "arrow", dashed: true}, {mark: "--|\\", head: "upper", dashed: true}, {mark: "--|/", head: "lower", dashed: true},
	{mark: "--\\\\", head: "upper", dashed: true}, {mark: "--//", head: "lower", dashed: true},
	{mark: "/|--", head: "upper", dashed: true, atSource: true}, {mark: "\\|--", head: "lower", dashed: true, atSource: true},
	{mark: "//--", head: "upper", dashed: true, atSource: true}, {mark: "\\\\--", head: "lower", dashed: true, atSource: true},
	{mark: "->>", head: "arrow"}, {mark: "-|\\", head: "upper"}, {mark: "-|/", head: "lower"}, {mark: "-\\\\", head: "upper"},
	{mark: "-//", head: "lower"}, {mark: "/|-", head: "upper", atSource: true}, {mark: "\\|-", head: "lower", atSource: true},
	{mark: "//-", head: "upper", atSource: true}, {mark: "\\\\-", head: "lower", atSource: true},
	{mark: "--x", head: "cross", dashed: true}, {mark: "--X", head: "cross", dashed: true}, {mark: "--)", head: "open", dashed: true},
	{mark: "-->", dashed: true}, {mark: "-x", head: "cross"}, {mark: "-X", head: "cross"}, {mark: "-)", head: "open"}, {mark: "->"},
}

var quotedField = onFirstUse(`"(\w+)"\s*:\s*"([^"]*)"`)

func findArrow(s string) (at int, a arrow) {
	for i := 1; i < len(s); i++ {
		if c := s[i]; c != '-' && c != '<' && c != '/' && c != '\\' {
			continue
		}
		for _, a := range arrows {
			if strings.HasPrefix(s[i:], a.mark) {
				return i, a
			}
		}
	}
	return -1, arrow{}
}

func splitSemicolons(l string) []string {
	var out []string
	from := 0
	for i := 0; i < len(l); i++ {
		if l[i] == ';' && !endsEntity(l[from:i]) {
			out, from = append(out, l[from:i]), i+1
		}
	}
	return append(out, l[from:])
}

func endsEntity(before string) bool {
	i := strings.LastIndexByte(before, '#')
	return i >= 0 && i+1 < len(before) && strings.IndexFunc(before[i+1:], func(r rune) bool { return !isWord(r) }) < 0
}

type sequenceParser struct {
	s                    *sequence
	depth                int
	frames               []int
	number, increment    float64
	counting             bool
	box                  *actorBox
	creating, destroying *actor
}

func parseSequence(lines []string) (*sequence, error) {
	p := &sequenceParser{s: &sequence{byID: map[string]*actor{}}, number: 1, increment: 1}
	for _, line := range lines {
		for _, l := range splitSemicolons(line) {
			if l = strings.TrimSpace(l); l == "" || l[0] == '#' {
				continue
			}
			if err := p.statement(l); err != nil {
				return nil, err
			}
		}
	}
	switch {
	case len(p.s.actors) == 0:
		return nil, errors.New("this diagram is empty")
	case p.depth > 0 || p.box != nil:
		return nil, errors.New("a block has no `end`")
	case p.creating != nil || p.destroying != nil:
		return nil, errors.New("create and destroy need a message after them")
	}
	p.s.frameExtents()
	return p.s, nil
}

func (p *sequenceParser) actor(id string) *actor {
	a := p.s.actor(id)
	if p.box != nil && a.box == nil {
		a.box = p.box
	}
	return a
}

func (p *sequenceParser) statement(l string) error {
	word, rest, _ := strings.Cut(l, " ")
	rest = strings.TrimSpace(rest)
	switch keyword := strings.ToLower(word); keyword {
	case "participant", "actor":
		_, err := p.participant(keyword, rest)
		return err
	case "create":
		kind, rest, _ := strings.Cut(rest, " ")
		a, err := p.participant(strings.ToLower(kind), strings.TrimSpace(rest))
		if err != nil {
			return err
		}
		p.creating, a.created = a, true
		return nil
	case "destroy":
		if rest == "" {
			return fmt.Errorf("can't read %q", l)
		}
		p.destroying = p.actor(rest)
		return nil
	case "title", "title:":
		p.s.title = label(rest)
		return nil
	case "autonumber":
		return p.autonumber(rest)
	case "activate", "deactivate":
		if rest == "" {
			return fmt.Errorf("can't read %q", l)
		}
		st := step{kind: message}
		if keyword == "activate" {
			st.to, st.up = p.actor(rest), true
		} else {
			st.from, st.down = p.actor(rest), true
		}
		p.s.steps = append(p.s.steps, st)
		return nil
	case "loop", "alt", "opt", "par", "par_over", "critical", "break", "rect":
		p.frames = append(p.frames, len(p.s.steps))
		name := keyword
		switch name {
		case "rect":
			name, rest = "", ""
		case "par_over":
			name = "par"
		}
		p.s.steps = append(p.s.steps, step{kind: frameOpen, frame: name, text: label(rest), depth: p.depth, first: 1 << 30, end: -1})
		p.depth++
		return nil
	case "else", "and", "option":
		if p.depth == 0 {
			return fmt.Errorf("%q is outside a block", l)
		}
		p.s.steps = append(p.s.steps, step{kind: split, text: label(rest), depth: p.depth - 1})
		return nil
	case "box":
		p.openBox(rest)
		return nil
	case "end":
		switch {
		case p.box != nil:
			p.box = nil
		case p.depth > 0:
			p.depth--
			p.s.steps = append(p.s.steps, step{kind: shut, depth: p.depth, first: p.frames[len(p.frames)-1]})
			p.frames = p.frames[:len(p.frames)-1]
		}
		return nil
	case "links", "link", "properties", "details":
		return nil
	case "note":
		return p.note(l)
	}
	return p.message(l)
}

func (p *sequenceParser) participant(kind, rest string) (*actor, error) {
	if kind != "participant" && kind != "actor" || rest == "" {
		return nil, fmt.Errorf("can't read the participant %q", rest)
	}
	var id, alias, data string
	if before, after, ok := strings.Cut(rest, "@{"); ok {
		inside, tail, closed := strings.Cut(after, "}")
		if !closed {
			return nil, fmt.Errorf("can't read the participant %q", rest)
		}
		id, data = before, inside
		alias, _ = strings.CutPrefix(strings.TrimSpace(tail), "as ")
	} else {
		id, alias, _ = strings.Cut(rest, " as ")
	}
	a := p.actor(id)
	a.person = kind == "actor"
	for _, m := range quotedField().FindAllStringSubmatch(data, -1) {
		switch m[1] {
		case "type":
			a.kind = m[2]
		case "alias":
			a.label = label(m[2])
		}
	}
	if alias = strings.TrimSpace(alias); alias != "" {
		a.label = label(alias)
	}
	return a, nil
}

func (p *sequenceParser) openBox(rest string) {
	b := &actorBox{}
	if inside, after, ok := strings.Cut(rest, ")"); ok && (strings.HasPrefix(rest, "rgb") || strings.HasPrefix(rest, "hsl")) {
		b.color, rest = rgbColor(inside), after
	} else if first, after, _ := strings.Cut(rest, " "); first == "transparent" || color(first) != 0 {
		b.color, rest = color(first), after
	}
	b.title = label(strings.TrimSpace(rest))
	p.box = b
}

func rgbColor(s string) uint32 {
	inside, ok := strings.CutPrefix(s, "rgba(")
	if !ok {
		if inside, ok = strings.CutPrefix(s, "rgb("); !ok {
			return 0
		}
	}
	out := uint32(0)
	parts := strings.Split(inside, ",")
	if len(parts) < 3 {
		return 0
	}
	for _, part := range parts[:3] {
		v, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || v < 0 || v > 255 {
			return 0
		}
		out = out<<8 | uint32(v)
	}
	return out | RGBFlag
}

func (p *sequenceParser) autonumber(rest string) error {
	words := strings.Fields(rest)
	if len(words) == 1 && strings.EqualFold(words[0], "off") {
		p.counting = false
		return nil
	}
	if len(words) > 2 {
		return fmt.Errorf("can't read autonumber %q", rest)
	}
	for i, w := range words {
		v, err := strconv.ParseFloat(w, 64)
		if err != nil || v < 0 || v > 1e9 {
			return fmt.Errorf("can't read autonumber %q", rest)
		}
		if i == 0 {
			p.number = v
		} else {
			p.increment = v
		}
	}
	p.counting = true
	return nil
}

func (p *sequenceParser) note(l string) error {
	m := reSeqNote().FindStringSubmatch(l)
	if m == nil {
		return fmt.Errorf("can't read %q", l)
	}
	st := step{kind: noteStep, text: label(unwrapped(m[3])), depth: p.depth, frame: strings.ToLower(m[1])}
	for i, id := range strings.Split(m[2], ",") {
		if a := p.actor(id); i == 0 {
			st.from, st.to = a, a
		} else {
			st.to = a
		}
	}
	p.s.steps = append(p.s.steps, st)
	return nil
}

func unwrapped(text string) string {
	text = strings.TrimSpace(text)
	if rest, ok := strings.CutPrefix(text, "wrap:"); ok {
		return rest
	}
	rest, _ := strings.CutPrefix(text, "nowrap:")
	return rest
}

func (p *sequenceParser) message(l string) error {
	head, text, _ := strings.Cut(l, ":")
	at, a := findArrow(head)
	if at < 0 {
		return fmt.Errorf("can't read %q", l)
	}
	from, fromCentral := strings.CutSuffix(strings.TrimSpace(head[:at]), "()")
	to := strings.TrimSpace(head[at+len(a.mark):])
	to, toCentral := strings.CutPrefix(to, "()")
	to = strings.TrimSpace(to)
	activation := ""
	if to != "" && (to[0] == '+' || to[0] == '-') {
		activation, to = to[:1], strings.TrimSpace(to[1:])
	}
	to, central := strings.CutPrefix(to, "()")
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == "" || to == "" {
		return fmt.Errorf("can't read %q", l)
	}
	st := step{kind: message, arrow: a, text: label(unwrapped(text)), depth: p.depth, up: activation == "+", down: activation == "-", fromCentre: fromCentral, toCentre: toCentral || central}
	st.from, st.to = p.actor(from), p.actor(to)
	if p.creating != nil {
		if st.to != p.creating {
			return fmt.Errorf("the message after create %s must go to it", p.creating.id)
		}
		st.creates, p.creating = p.creating, nil
	}
	if p.destroying != nil {
		if st.to != p.destroying && st.from != p.destroying {
			return fmt.Errorf("the message after destroy %s must come from it or go to it", p.destroying.id)
		}
		st.destroys, p.destroying = p.destroying, nil
		st.destroys.destroyed = true
	}
	if p.counting {
		st.text = strconv.FormatFloat(math.Round(p.number*100)/100, 'f', -1, 64) + ". " + st.text
		p.number += p.increment
	}
	p.s.steps = append(p.s.steps, st)
	return nil
}

func (s *sequence) frameExtents() {
	index := func(a *actor) int { return slices.Index(s.actors, a) }
	for i := range s.steps {
		if s.steps[i].kind != shut {
			continue
		}
		o := &s.steps[s.steps[i].first]
		for _, st := range s.steps[s.steps[i].first+1 : i] {
			for _, a := range []*actor{st.from, st.to} {
				if a != nil {
					o.first, o.end = min(o.first, index(a)), max(o.end, index(a))
				}
			}
			if st.kind == message && st.from != nil && st.from == st.to {
				o.end = max(o.end, min(index(st.from)+1, len(s.actors)-1))
			}
		}
		if o.end < 0 {
			o.first, o.end = 0, 0
		}
	}
}
