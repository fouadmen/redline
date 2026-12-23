package diagram

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	maxCommits  = 1000
	maxBranches = 100
)

type gitCommit struct {
	id, msg, glyph string
	tags           []string
	merge          bool
	branch         *gitBranch
	parents        []*gitCommit
	seq, col, row  int
}

type gitBranch struct {
	name  string
	order float64
	head  *gitCommit
	lane  int
}

type gitSettings struct {
	mainName                           string
	mainOrder                          float64
	hideBranches, hideLabels, parallel bool
}

type history struct {
	gitSettings
	dir      string
	title    string
	branches []*gitBranch
	commits  []*gitCommit
	byID     map[string]*gitCommit
	current  *gitBranch
}

func setting(config, key string) string {
	_, rest, found := strings.Cut(config, key)
	rest, colon := strings.CutPrefix(strings.TrimLeft(rest, `'" `), ":")
	if !found || !colon {
		return ""
	}
	if end := strings.IndexAny(rest, ",}\n"); end >= 0 {
		rest = rest[:end]
	}
	return strings.Trim(strings.TrimSpace(rest), `'"`)
}

func readGitSettings(src string) gitSettings {
	front, _ := splitFrontMatter(src)
	config := front + strings.Join(reDirective().FindAllString(src, -1), "\n")
	order, _ := strconv.ParseFloat(setting(config, "mainBranchOrder"), 64)
	return gitSettings{
		mainName:     cmp.Or(setting(config, "mainBranchName"), "main"),
		mainOrder:    order,
		hideBranches: setting(config, "showBranches") == "false",
		hideLabels:   setting(config, "showCommitLabel") == "false",
		parallel:     setting(config, "parallelCommits") == "true",
	}
}

func gitWords(l string) ([]string, error) {
	var out []string
	for l = strings.TrimSpace(l); l != ""; l = strings.TrimSpace(l) {
		if strings.HasPrefix(l, "%%") {
			break
		}
		if quote := l[0]; quote == '"' || quote == '\'' {
			end := 1
			for end < len(l) && l[end] != quote {
				if l[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(l) {
				return nil, fmt.Errorf("a quote is not closed in %q", l)
			}
			out, l = append(out, `"`+strings.ReplaceAll(l[1:end], `\`+string(quote), string(quote))), l[end+1:]
			continue
		}
		end := strings.IndexAny(l, " \t\"':")
		switch {
		case end < 0:
			end = len(l)
		case l[end] == ':':
			end++
		}
		if end == 0 {
			return nil, fmt.Errorf("can't read %q", l)
		}
		out, l = append(out, l[:end]), l[end:]
	}
	return out, nil
}

func unquoted(w string) (string, bool) { return strings.CutPrefix(w, `"`) }

type gitFields struct {
	id, msg, kind, parent string
	tags                  []string
}

func readGitFields(words []string) (f gitFields, err error) {
	for i := 0; i < len(words); i++ {
		if text, ok := unquoted(words[i]); ok {
			f.msg = text
			continue
		}
		key := words[i]
		if i++; i == len(words) {
			return f, fmt.Errorf("%s needs a value", key)
		}
		value, quoted := unquoted(words[i])
		switch {
		case key == "type:" && !quoted:
			f.kind = value
		case key == "id:" && quoted:
			f.id = value
		case key == "msg:" && quoted:
			f.msg = value
		case key == "tag:" && quoted:
			f.tags = append(f.tags, value)
		case key == "parent:" && quoted:
			f.parent = value
		default:
			return f, fmt.Errorf("can't read %q", key+" "+value)
		}
	}
	return f, nil
}

func commitGlyph(kind, otherwise string) (string, error) {
	switch kind {
	case "":
		return otherwise, nil
	case "NORMAL":
		return "●", nil
	case "REVERSE":
		return "⊗", nil
	case "HIGHLIGHT":
		return "■", nil
	}
	return "", fmt.Errorf("there is no commit type %q", kind)
}

func (h *history) branch(name string) *gitBranch {
	i := slices.IndexFunc(h.branches, func(b *gitBranch) bool { return b.name == name })
	if i < 0 {
		return nil
	}
	return h.branches[i]
}

func (h *history) add(c *gitCommit) error {
	if len(h.commits) >= maxCommits {
		return errors.New("this history is too long to draw")
	}
	c.branch, c.seq, c.col = h.current, len(h.commits), len(h.commits)
	if h.current.head != nil {
		c.parents = append([]*gitCommit{h.current.head}, c.parents...)
	}
	if h.parallel {
		c.col = 0
		for _, p := range c.parents {
			c.col = max(c.col, p.col+1)
		}
	}
	h.commits = append(h.commits, c)
	h.current.head = c
	if c.id != "" {
		h.byID[c.id] = c
	}
	return nil
}

func (h *history) statement(words []string) error {
	verb, args := words[0], words[1:]
	name := ""
	if len(args) > 0 {
		name, _ = unquoted(args[0])
	}
	switch verb {
	case "commit":
		f, err := readGitFields(args)
		if err != nil {
			return err
		}
		glyph, err := commitGlyph(f.kind, "●")
		if err != nil {
			return err
		}
		return h.add(&gitCommit{id: f.id, msg: f.msg, tags: f.tags, glyph: glyph})
	case "branch":
		return h.newBranch(name, args)
	case "checkout", "switch":
		b := h.branch(name)
		if b == nil || len(args) != 1 {
			return fmt.Errorf("there is no branch %q", name)
		}
		h.current = b
		return nil
	case "merge":
		return h.merge(name, args)
	case "cherry-pick":
		return h.cherryPick(args)
	}
	return fmt.Errorf("can't read %q", strings.Join(words, " "))
}

func (h *history) newBranch(name string, args []string) error {
	switch {
	case name == "" || len(args) != 1 && (len(args) != 3 || args[1] != "order:"):
		return fmt.Errorf("can't read branch %q", name)
	case h.branch(name) != nil:
		return fmt.Errorf("the branch %q already exists", name)
	case len(h.branches) >= maxBranches:
		return errors.New("this history has too many branches to draw")
	}
	b := &gitBranch{name: name, order: float64(len(h.branches)) / maxBranches / 10, head: h.current.head}
	if len(args) == 3 {
		order, err := strconv.ParseFloat(args[2], 64)
		if err != nil {
			return fmt.Errorf("can't read the order %q", args[2])
		}
		b.order = order
	}
	h.branches = append(h.branches, b)
	h.current = b
	return nil
}

func (h *history) merge(name string, args []string) error {
	other := h.branch(name)
	switch {
	case other == nil:
		return fmt.Errorf("there is no branch %q to merge", name)
	case other == h.current:
		return fmt.Errorf("the branch %q can't merge itself", name)
	case other.head == nil || h.current.head == nil:
		return errors.New("a merge needs a commit on both branches")
	case other.head == h.current.head:
		return fmt.Errorf("the branch %q has nothing to merge", name)
	}
	f, err := readGitFields(args[1:])
	if err != nil {
		return err
	}
	glyph, err := commitGlyph(f.kind, "◉")
	if err != nil {
		return err
	}
	return h.add(&gitCommit{id: f.id, msg: f.msg, tags: f.tags, glyph: glyph, merge: true, parents: []*gitCommit{other.head}})
}

func (h *history) cherryPick(args []string) error {
	f, err := readGitFields(args)
	if err != nil {
		return err
	}
	source := h.byID[f.id]
	switch {
	case source == nil:
		return fmt.Errorf("there is no commit %q to cherry-pick", f.id)
	case source.branch == h.current:
		return fmt.Errorf("the commit %q is already on this branch", f.id)
	case h.current.head == nil:
		return errors.New("a cherry-pick needs a commit on this branch")
	case source.merge && f.parent == "":
		return fmt.Errorf("cherry-picking the merge %q needs a parent", f.id)
	}
	isParent := slices.ContainsFunc(source.parents, func(p *gitCommit) bool { return p.id == f.parent })
	if f.parent != "" && !isParent {
		return fmt.Errorf("%q is not a parent of %q", f.parent, f.id)
	}
	if len(f.tags) == 0 {
		tag := "cherry-pick:" + f.id
		if source.merge {
			tag += "|parent:" + f.parent
		}
		f.tags = []string{tag}
	}
	return h.add(&gitCommit{tags: f.tags, glyph: "◇"})
}

func parseHistory(src string) (*history, error) {
	h := &history{gitSettings: readGitSettings(src), dir: "LR", byID: map[string]*gitCommit{}}
	h.current = &gitBranch{name: h.mainName, order: h.mainOrder}
	h.branches = []*gitBranch{h.current}
	for i, l := range statements(src) {
		if i == 0 {
			l = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(l, "gitGraph"), ":"))
			dir, rest, _ := strings.Cut(l, ":")
			if d := strings.TrimSpace(dir); d == "LR" || d == "TB" || d == "BT" {
				h.dir, l = d, rest
			}
		}
		if title, ok := strings.CutPrefix(l, "title"); ok && (title == "" || title[0] == ' ') {
			h.title = label(title)
			continue
		}
		words, err := gitWords(l)
		if err != nil {
			return nil, err
		}
		if len(words) > 0 {
			if err := h.statement(words); err != nil {
				return nil, err
			}
		}
	}
	slices.SortStableFunc(h.branches, func(a, b *gitBranch) int { return cmp.Compare(a.order, b.order) })
	for i, b := range h.branches {
		b.lane = i
	}
	return h, nil
}

func (h *history) label(c *gitCommit) string {
	if h.hideLabels {
		return ""
	}
	return strings.ReplaceAll(cmp.Or(c.id, c.msg), "\n", " ")
}

func laneHue(lane int) int8 { return int8(lane%Hues) + 1 }

func forkWire(from, to *gitCommit) wire {
	return wire{src: maxBranches + from.seq + 1, hue: laneHue(to.branch.lane)}
}

func mergeWire(from, to *gitCommit) wire {
	return wire{src: maxBranches + maxCommits + from.seq + 1, dst: to.seq + 1, hue: laneHue(from.branch.lane)}
}

func drawGitGraph(src string, maxW int) (*Canvas, error) {
	h, err := parseHistory(src)
	if err != nil {
		return nil, err
	}
	if h.dir == "LR" {
		for _, room := range []int{18, 12} {
			if c := h.across(room); c != nil && c.W <= maxW {
				return titled(c, h.title, maxW), nil
			}
		}
	}
	return titled(h.down(maxW, h.dir == "BT"), h.title, maxW), nil
}

type gitColumn struct {
	start, width int
	forks, joins bool
}

type gitLane struct{ tagRows, labelRows, row int }

func (col gitColumn) centre() int { return col.start + col.width/2 }

func (h *history) columns(tags, labels [][]string) []gitColumn {
	last := 0
	for _, c := range h.commits {
		last = max(last, c.col)
	}
	cols := make([]gitColumn, last+1)
	for i, c := range h.commits {
		col := &cols[c.col]
		col.width = max(col.width, maxWidth(tags[i]), maxWidth(labels[i]), 1) | 1
		for k, p := range c.parents {
			switch {
			case p.branch == c.branch:
			case k == 0:
				cols[p.col].forks = true
			default:
				col.joins = true
			}
		}
	}
	x := 0
	if !h.hideBranches {
		for _, b := range h.branches {
			x = max(x, width(b.name)+2)
		}
	}
	for i := range cols {
		if i > 0 {
			x += 3
			if cols[i-1].forks && cols[i].joins {
				x++
			}
		}
		cols[i].start = x
		x += cols[i].width
	}
	return cols
}

func (h *history) across(room int) *Canvas {
	tags, labels := make([][]string, len(h.commits)), make([][]string, len(h.commits))
	lanes := make([]gitLane, len(h.branches))
	for i, c := range h.commits {
		for _, t := range c.tags {
			tags[i] = append(tags[i], wrapName("["+t+"]", room, room)...)
		}
		if text := h.label(c); text != "" {
			labels[i] = wrapName(text, room, room)
		}
		lane := &lanes[c.branch.lane]
		lane.tagRows, lane.labelRows = max(lane.tagRows, len(tags[i])), max(lane.labelRows, len(labels[i]))
	}
	y := 0
	for i := range lanes {
		if i > 0 && lanes[i-1].labelRows == 0 && lanes[i].tagRows == 0 {
			y++
		}
		lanes[i].row = y + lanes[i].tagRows
		y = lanes[i].row + 1 + lanes[i].labelRows
	}
	cols := h.columns(tags, labels)
	w := cols[len(cols)-1].start + cols[len(cols)-1].width
	for _, b := range h.branches {
		if !h.hideBranches {
			w = max(w, width(b.name))
		}
	}
	if tooBig(w, y) {
		return nil
	}
	c := newCanvas(w, y)
	for pass := range 2 {
		for _, q := range h.commits {
			for k, p := range q.parents {
				if (p.branch == q.branch) != (pass == 0) {
					continue
				}
				from, to := cols[p.col].centre(), cols[q.col].centre()
				a, b := lanes[p.branch.lane].row, lanes[q.branch.lane].row
				if pass == 0 {
					c.line(from, a, to, b, wire{src: q.branch.lane + 1, hue: laneHue(q.branch.lane)})
					continue
				}
				turn, way := cols[p.col].start+cols[p.col].width+1, forkWire(p, q)
				if k > 0 {
					turn, way = cols[q.col].start-2, mergeWire(p, q)
				}
				c.line(from, a, turn, a, way)
				c.line(turn, a, turn, b, way)
				c.line(turn, b, to, b, way)
			}
		}
	}
	c.settle()
	for _, b := range h.branches {
		if !h.hideBranches {
			c.text(0, lanes[b.lane].row, b.name, Strong, laneHue(b.lane))
		}
	}
	for i, q := range h.commits {
		x, row, hue := cols[q.col].centre(), lanes[q.branch.lane].row, laneHue(q.branch.lane)
		c.put(x, row, q.glyph, Arrow, hue)
		for k, t := range tags[i] {
			c.text(x-width(t)/2, row-len(tags[i])+k, t, Strong, hue)
		}
		for k, t := range labels[i] {
			c.text(x-width(t)/2, row+1+k, t, Label, hue)
		}
	}
	return c
}

func (h *history) down(maxW int, upwards bool) *Canvas {
	const spacing = 3
	textAt := len(h.branches)*spacing + 1
	room := max(maxW-textAt, 16)
	header := 0
	if !h.hideBranches {
		header = len(h.branches)
	}
	texts := make([][]string, len(h.commits))
	rows, w := 0, textAt
	for i, c := range h.commits {
		parts := []string{h.label(c)}
		for _, t := range c.tags {
			parts = append(parts, "["+t+"]")
		}
		if text := strings.TrimSpace(strings.Join(parts, "  ")); text != "" {
			texts[i] = wrapName(text, room, room)
			w = max(w, textAt+maxWidth(texts[i]))
		}
		c.row = rows
		rows += max(len(texts[i]), 1)
	}
	for _, b := range h.branches {
		if !h.hideBranches {
			w = max(w, b.lane*spacing+width(b.name))
		}
	}
	c := newCanvas(w, header+rows)
	at := func(row int) int {
		if upwards {
			return rows - 1 - row
		}
		return header + row
	}
	for pass := range 2 {
		for _, q := range h.commits {
			for k, p := range q.parents {
				if (p.branch == q.branch) != (pass == 0) {
					continue
				}
				from, to := p.branch.lane*spacing, q.branch.lane*spacing
				a, b := at(p.row), at(q.row)
				if pass == 0 {
					c.line(from, a, to, b, wire{src: q.branch.lane + 1, hue: laneHue(q.branch.lane)})
					continue
				}
				if k == 0 {
					way := forkWire(p, q)
					c.line(from, a, to, a, way)
					c.line(to, a, to, b, way)
					continue
				}
				way := mergeWire(p, q)
				c.line(from, a, from, b, way)
				c.line(from, b, to, b, way)
			}
		}
	}
	c.settle()
	for i, q := range h.commits {
		hue := laneHue(q.branch.lane)
		c.put(q.branch.lane*spacing, at(q.row), q.glyph, Arrow, hue)
		for k, t := range texts[i] {
			y := at(q.row) + k
			if upwards {
				y = at(q.row) - len(texts[i]) + 1 + k
			}
			c.text(textAt, y, t, Label, hue)
		}
	}
	for _, b := range h.branches {
		for k := range header - b.lane {
			y, text := b.lane+k, "┆"
			if k == 0 {
				text = b.name
			}
			if upwards {
				y = rows + header - 1 - y
			}
			c.text(b.lane*spacing, y, text, Strong, laneHue(b.lane))
		}
	}
	return c
}
