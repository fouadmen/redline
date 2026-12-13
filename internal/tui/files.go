package tui

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"redline/internal/review"
)

// The folder: its Markdown files as a tree on the left. Moving over a file shows
// it at once. Leaving the tree keeps it open.

// node is a folder or a file.
type node struct {
	name    string // a folder that holds only a folder shows both, such as "docs/design"
	path    string
	key     string // the path below the root in lower case, to filter by
	dir     bool
	depth   int
	kids    []*node
	doc     review.DocInfo
	files   int  // Markdown files inside, or 1
	open    int  // open comments inside
	changed bool // something inside changed since your last review
}

type tree struct {
	root     string
	nodes    []*node // the top level
	rows     []*node // what shows, in order
	expanded map[string]bool
	cur, top int
	filter   *field // while you type a filter
	query    string
	shown    bool  // beside the text, or over it in a narrow pane
	focus    bool  // keys go to the tree
	from     place // where you were before browsing
	scanned  time.Time
	scanning bool
}

// fill shows a new list of files. Folders stay open and the cursor stays on the
// same file.
func (t *tree) fill(docs []review.DocInfo) {
	t.nodes = build(t.root, docs)
	t.refill()
}

// build makes the tree of the files under root.
func build(root string, docs []review.DocInfo) []*node {
	prefix := strings.TrimSuffix(root, "/") + "/"
	top := &node{dir: true, path: root}
	dirs := map[string]*node{root: top}
	var folder func(string) *node
	folder = func(p string) *node {
		if n := dirs[p]; n != nil {
			return n
		}
		n := &node{name: filepath.Base(p), path: p, dir: true}
		parent := folder(filepath.Dir(p))
		parent.kids = append(parent.kids, n)
		dirs[p] = n
		return n
	}
	seen := map[string]bool{}
	for _, d := range docs {
		rel, ok := strings.CutPrefix(d.Path, prefix)
		if !ok || rel == "" || seen[d.Path] {
			continue
		}
		seen[d.Path] = true
		parent := folder(filepath.Dir(d.Path))
		parent.kids = append(parent.kids, &node{name: filepath.Base(d.Path), path: d.Path, key: strings.ToLower(rel), doc: d})
	}
	settle(top.kids, 0)
	return top.kids
}

// settle joins folders that hold only a folder, adds up what is inside, and
// sorts folders before files.
func settle(ns []*node, depth int) (files, open int, changed bool) {
	for i, n := range ns {
		for n.dir && len(n.kids) == 1 && n.kids[0].dir {
			k := n.kids[0]
			k.name = n.name + "/" + k.name
			n = k
		}
		ns[i] = n
		n.depth = depth
		if n.dir {
			n.files, n.open, n.changed = settle(n.kids, depth+1)
		} else {
			n.files, n.open, n.changed = 1, n.doc.Open, n.doc.Changed
		}
		files, open, changed = files+n.files, open+n.open, changed || n.changed
	}
	slices.SortFunc(ns, func(a, b *node) int {
		if a.dir != b.dir {
			return map[bool]int{true: -1, false: 1}[a.dir]
		}
		return cmp.Or(cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name)), cmp.Compare(a.name, b.name))
	})
	return files, open, changed
}

// refill lists the rows that show. With a filter, that is every file that
// matches and the folders it is in.
func (t *tree) refill() {
	at := ""
	if n := t.current(); n != nil {
		at = n.path
	}
	words := strings.Fields(strings.ToLower(t.query))
	t.rows = t.rows[:0]
	var walk func([]*node) bool
	walk = func(ns []*node) (any bool) {
		for _, n := range ns {
			i := len(t.rows)
			t.rows = append(t.rows, n)
			switch {
			case !n.dir:
				if !matchAll(n.key, words) {
					t.rows = t.rows[:i]
					continue
				}
			case len(words) > 0:
				if !walk(n.kids) {
					t.rows = t.rows[:i]
					continue
				}
			case t.expanded[n.path]:
				walk(n.kids)
			}
			any = true
		}
		return any
	}
	walk(t.nodes)
	if i := slices.IndexFunc(t.rows, func(n *node) bool { return n.path == at }); i >= 0 {
		t.cur = i
	}
	t.cur = min(max(t.cur, 0), max(len(t.rows)-1, 0))
}

func matchAll(s string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}

func (t *tree) current() *node {
	if t.cur >= 0 && t.cur < len(t.rows) {
		return t.rows[t.cur]
	}
	return nil
}

func (t *tree) isOpen(n *node) bool { return n.dir && (t.expanded[n.path] || t.query != "") }

func (t *tree) toggle(n *node) {
	if t.query == "" {
		t.expanded[n.path] = !t.expanded[n.path]
		t.refill()
	}
}

// reveal opens the folders down to a file and puts the cursor on it.
func (t *tree) reveal(path string) {
	ns := t.nodes
	for len(ns) > 0 {
		i := slices.IndexFunc(ns, func(n *node) bool {
			return n.path == path || n.dir && strings.HasPrefix(path, n.path+"/")
		})
		if i < 0 {
			break
		}
		n := ns[i]
		if n.path == path {
			t.refill()
			if k := slices.Index(t.rows, n); k >= 0 {
				t.cur = k
			}
			return
		}
		t.expanded[n.path] = true
		ns = n.kids
	}
	t.refill()
}

// clear drops the filter and stays on the same row, opening the folders it is in.
func (t *tree) clear() {
	at := ""
	if n := t.current(); n != nil {
		at = n.path
	}
	t.filter, t.query = nil, ""
	t.reveal(at)
}

// unfold opens every folder, if all of it fits in h rows.
func (t *tree) unfold(h int) {
	var dirs []string
	all := 0
	var walk func([]*node)
	walk = func(ns []*node) {
		for _, n := range ns {
			if all++; n.dir {
				dirs = append(dirs, n.path)
				walk(n.kids)
			}
		}
	}
	walk(t.nodes)
	if all <= h {
		for _, d := range dirs {
			t.expanded[d] = true
		}
	}
	t.refill()
}

// follow scrolls so the cursor shows, with a little room around it.
func (t *tree) follow(rows int) {
	pad := max(min(2, (rows-1)/2), 0)
	t.top = min(t.top, t.cur-pad)
	t.top = max(t.top, t.cur-rows+1+pad)
	t.top = max(min(t.top, len(t.rows)-rows), 0)
}

// treeW is the width of the tree beside the text.
func (m *model) treeW() int { return min(max(m.w/5, 26), 36) }

// docked reports whether the tree sits beside the text. It does when the text
// keeps a comfortable measure, and lies over it otherwise.
func (m *model) docked() bool {
	return m.tree != nil && m.tree.shown && m.w >= m.treeW()+3+minProse+3
}

// dockW is the columns the tree takes from the text.
func (m *model) dockW() int {
	if m.docked() {
		return m.treeW()
	}
	return 0
}

// treeEdge is the first column right of the tree, or 0 when it is hidden.
func (m *model) treeEdge() int {
	switch {
	case m.docked():
		return m.treeW()
	case m.tree != nil && m.tree.focus:
		return max(min(m.w-6, 44), min(m.w, 20))
	}
	return 0
}

// treeListY is the row of the first file.
func (m *model) treeListY() int {
	if t := m.tree; t.filter != nil || t.query != "" {
		return headRows + 2
	}
	return headRows + 1
}

func (m *model) treeRows() int { return max(headRows+m.bodyHeight()-m.treeListY(), 1) }

// browseRoot is the folder to show for a file: where you are, if the file is in
// it, or else the repository of the file.
func (m *model) browseRoot() string {
	dir, _ := os.Getwd()
	if dir = review.Canon(dir); !strings.HasPrefix(m.path, dir+"/") {
		dir = review.Root(filepath.Dir(m.path))
	}
	return dir
}

// openFolder opens the first file. With a root, the folder shows beside it and
// has the keys.
func (m *model) openFolder(root string, docs []review.DocInfo) error {
	if root == "" {
		return m.open(m.files[0], 0)
	}
	m.tree = &tree{root: root, expanded: map[string]bool{}}
	m.peeking = true
	err := m.open(m.files[0], 0)
	m.peeking = false
	if err != nil {
		return err
	}
	m.msg = ""
	m.listed(build(root, docs))
	m.browse()
	return nil
}

// browse shows the folder and gives it the keys.
func (m *model) browse() {
	if m.tree == nil { // the file you are on shows at once, the rest when the folder is read
		m.tree = &tree{root: m.browseRoot(), expanded: map[string]bool{}}
		m.tree.fill([]review.DocInfo{{Path: m.path}})
	}
	t := m.tree
	t.shown, t.focus, t.from = true, true, m.here()
	t.reveal(m.path)
	t.follow(m.treeRows())
	m.scan(time.Second)
	m.layout()
}

// scan reads the folder again in the background, if the list is older than age.
func (m *model) scan(age time.Duration) {
	t := m.tree
	if t == nil || t.scanning || time.Since(t.scanned) < age {
		return
	}
	t.scanning = true
	root := t.root
	m.jobs = append(m.jobs, func() after {
		nodes := build(root, review.Docs(root))
		return func(m *model) cmd {
			t.scanning = false
			if m.tree == t {
				m.listed(nodes)
			}
			return nil
		}
	})
}

// listed takes a fresh tree of the folder.
func (m *model) listed(nodes []*node) {
	t := m.tree
	first := t.scanned.IsZero()
	t.scanned = time.Now()
	t.nodes = nodes
	t.refill()
	if first {
		t.unfold(m.treeRows())
		t.reveal(m.path)
	}
	t.follow(m.treeRows())
}

// leave gives the keys back to the text. The file the tree showed stays open,
// and esc goes back to the one you were reading before.
func (m *model) leave(hide bool) {
	t := m.tree
	if hide || !m.docked() {
		t.shown = false
	}
	t.focus, t.filter = false, nil
	if f := t.from; f.path != "" && f.path != m.path {
		m.back, m.ahead = append(m.back, f), nil
	}
	t.from = place{}
	if m.firstLook != nil {
		m.jobs = append(m.jobs, m.firstLook)
		m.firstLook = nil
	}
	m.layout()
}

// peek shows the file under the cursor and keeps the keys in the tree.
func (m *model) peek() {
	t := m.tree
	t.follow(m.treeRows())
	n := t.current()
	if n == nil || n.dir || n.path == m.path {
		return
	}
	m.peeking = true
	err := m.open(n.path, 0)
	m.peeking = false
	m.msg = ""
	m.try(err)
}

func (m *model) treeKey(k string) cmd {
	t := m.tree
	move := func(to int) {
		t.cur = min(max(to, 0), max(len(t.rows)-1, 0))
		m.peek()
	}
	if t.filter != nil {
		switch k {
		case "esc", "ctrl+c":
			t.clear()
			t.follow(m.treeRows())
			return nil
		case "tab":
			k = "down"
		case "shift+tab":
			k = "up"
		case "up", "down", "ctrl+n", "ctrl+p", "pgup", "pgdown": // move, and keep typing
		case "enter":
			t.filter = nil
		default:
			t.filter.key(k, 1000)
			m.filtered()
			return nil
		}
	}
	n := t.current()
	switch k {
	case "q", "ctrl+c":
		m.quit = true
	case "?":
		m.help, m.helpTop = true, 0
	case "j", "down", "ctrl+n":
		move(t.cur + 1)
	case "k", "up", "ctrl+p":
		move(t.cur - 1)
	case "ctrl+d", "pgdown":
		move(t.cur + max(m.treeRows()/2, 1))
	case "ctrl+u", "pgup":
		move(t.cur - max(m.treeRows()/2, 1))
	case "g", "home":
		move(0)
	case "G", "end":
		move(len(t.rows) - 1)
	case "l", "right":
		switch {
		case n == nil:
		case !n.dir:
			m.leave(false)
		case !t.isOpen(n):
			t.toggle(n)
		default:
			move(t.cur + 1)
		}
	case "h", "left":
		switch {
		case n == nil:
		case n.dir && t.isOpen(n) && t.query == "":
			t.toggle(n)
		default: // up to the folder it is in
			for i := t.cur - 1; i >= 0; i-- {
				if t.rows[i].depth < n.depth {
					move(i)
					break
				}
			}
		}
	case "enter", "space":
		switch {
		case n == nil:
		case n.dir:
			t.toggle(n)
		default:
			m.leave(false)
		}
	case "/":
		t.filter = newField(t.query, true)
	case "esc":
		if t.query != "" {
			t.clear()
			break
		}
		m.leave(false)
	case "tab", "shift+tab":
		m.leave(false)
	case "f":
		m.leave(true)
	case "e":
		if n != nil && !n.dir {
			return m.editFile(n.path, 1)
		}
	}
	if m.tree.focus {
		t.follow(m.treeRows())
	}
	return nil
}

// filtered narrows the tree to what the filter says, and shows the first file
// that matches.
func (m *model) filtered() {
	t := m.tree
	q := strings.TrimSpace(t.filter.String())
	if q == t.query {
		return
	}
	t.query = q
	t.refill()
	if i := slices.IndexFunc(t.rows, func(n *node) bool { return !n.dir }); i >= 0 {
		t.cur = i
	}
	m.peek()
}

// treeMouse handles the mouse over the tree: the wheel scrolls it, a click
// opens a folder or a file.
func (m *model) treeMouse(e event, dir int) {
	t := m.tree
	if dir != 0 {
		t.top = max(min(t.top+3*dir, len(t.rows)-m.treeRows()), 0)
		return
	}
	i := e.y - m.treeListY() + t.top
	if e.y < m.treeListY() || i >= len(t.rows) {
		return
	}
	if !t.focus {
		t.focus, t.from = true, m.here()
	}
	t.cur = i
	if n := t.rows[i]; n.dir {
		t.toggle(n)
		return
	}
	m.peek()
	m.leave(false)
}

// paintTree draws the folder on the left: beside the text, or over it.
func (m *model) paintTree(h int) {
	t, s, tr := m.t, &m.scr, m.tree
	w := m.treeEdge()
	bg := t.stripe
	if !m.docked() {
		bg = t.panel
	}
	s.fill(0, headRows, w, headRows+h, style{fg: t.text, bg: bg})
	if t.plain || !m.docked() { // the edge, where no color shows it
		for y := headRows; y < headRows+h; y++ {
			s.put(w-1, y, text("│", style{fg: t.faint}), m.w)
		}
		if !m.docked() && !t.plain {
			s.shade(w, headRows, w+1, headRows+h, m.fade(0.6))
		}
	}
	end := w - 1 // keep off the edge

	// The title, and how many files there are.
	title := style{fg: t.muted, attr: bold}
	if tr.focus {
		title.fg = t.gold
	}
	head := text(" Files ", title)
	head.add(" "+clean(base(tr.root)), style{fg: t.note})
	total := 0
	for _, n := range tr.nodes {
		total += n.files
	}
	count := text(fmt.Sprint(total), style{fg: t.note})
	if tr.scanned.IsZero() {
		count = text("…", style{fg: t.note})
	}
	s.put(0, headRows, head, end-count.w-2)
	s.put(end-count.w-1, headRows, count, end)

	if tr.filter != nil || tr.query != "" {
		y := headRows + 1
		s.put(1, y, text("›", style{fg: t.gold, attr: bold}), end)
		if tr.filter != nil {
			ls, cx, _ := tr.filter.draw(max(end-5, 1), 1, style{fg: t.bright})
			s.put(3, y, ls[0], end-1)
			if len(tr.filter.text) == 0 {
				s.put(3, y, text("filter", style{fg: t.note, attr: italic}), end-1)
			}
			s.cursorX, s.cursorY = 3+cx, y
		} else {
			s.put(3, y, text(clean(tr.query), style{fg: t.link}), end-1)
		}
	}

	y0, rows := m.treeListY(), m.treeRows()
	tr.top = max(min(tr.top, len(tr.rows)-rows), 0)
	if len(tr.rows) == 0 {
		msg := "Nothing matches."
		if tr.query == "" {
			msg = "Reading the folder…"
		}
		s.put(2, y0, text(msg, style{fg: t.note, attr: italic}), end)
	}
	deepest := max((w-14)/2, 0)
	for i := tr.top; i < len(tr.rows) && i-tr.top < rows; i++ {
		n := tr.rows[i]
		y := y0 + i - tr.top
		here := !n.dir && n.path == m.path
		cursor := i == tr.cur && tr.focus
		if cursor {
			s.fill(0, y, end, y+1, style{fg: t.text, bg: t.band})
			s.put(0, y, text("▌", style{fg: t.gold}), end)
		}
		depth := min(n.depth, deepest)
		for d := range depth { // lines down from each open folder
			s.put(2+2*d, y, text("│", style{fg: t.faint.mix(bg, 0.4)}), end)
		}
		x := 2 + 2*depth

		// On the right: comments, changes, approval, and how fresh it is.
		var right line
		badge := func(s string, st style) {
			if right.w > 0 {
				right.add(" ", style{})
			}
			right.add(s, st)
		}
		if !n.dir || !tr.isOpen(n) {
			if n.changed {
				badge("•", style{fg: t.amber})
			}
			if n.open > 0 {
				badge(fmt.Sprintf("●%d", n.open), style{fg: t.violet})
			}
		}
		switch {
		case n.dir && !tr.isOpen(n) && right.w == 0:
			badge(fmt.Sprint(n.files), style{fg: t.note})
		case !n.dir && n.doc.Approved:
			badge("✓", style{fg: t.green})
		}
		if !n.dir && !n.doc.Mod.IsZero() && time.Since(n.doc.Mod) < 24*time.Hour && (cursor || right.w == 0) {
			badge(review.Age(n.doc.Mod), style{fg: t.note})
		}

		name := style{fg: t.text}
		if !tr.focus {
			name.fg = t.muted
		}
		if cursor {
			name = style{fg: t.bright, attr: bold}
		}
		if here {
			name = style{fg: t.gold, attr: bold}
		}
		lead := "  "
		if n.dir {
			lead = map[bool]string{true: "▾ ", false: "▸ "}[tr.isOpen(n)]
		}
		l := text(lead, style{fg: t.muted})
		stem, ext := clean(n.name), ""
		if !n.dir { // every file is Markdown, so the extension is quiet
			if e := filepath.Ext(stem); e != stem {
				stem, ext = strings.TrimSuffix(stem, e), e
			}
		}
		if room := end - x - right.w - 1 - l.w; width(stem+ext) > room { // keep the start, which is what you look for
			stem, ext = cut(stem+ext, max(room, 1)), ""
		}
		l.add(stem, name)
		l.add(ext, style{fg: t.note})
		s.put(x, y, l, end)
		if right.w > 0 && x+l.w+1 <= end-right.w {
			s.put(end-right.w-1, y, right, end)
		}
	}
}
