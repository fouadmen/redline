package tui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"redline/internal/mdparse"
	"redline/internal/review"
	"redline/internal/rex"
)

type cmd func() after

type after func(*model) cmd

type viewMode int

const (
	viewRead viewMode = iota
	viewSource
	viewDiff
)

type item struct {
	unit
	comment *review.Comment
	changed bool
	off     int
	x       int
	side    bool
}

type section struct {
	start, end int
	title      string
	level      int
	read       bool
	words      int
	print      string
}

type place struct {
	path string
	line int
	top  int
}

const noSelection = -1

type model struct {
	out   io.Writer
	files []string
	agent string

	index   int
	indexOf string
	asked   bool

	path                      string
	src                       string
	hash                      string
	doc                       *mdparse.Doc
	rev                       *review.Review
	hunks                     []review.Hunk
	lint                      []review.Finding
	sections                  []section
	readSections, unreadWords int
	docMod                    time.Time

	w, h                 int
	scr                  screen
	look                 look
	t                    *theme
	cache                *cache
	links                linkTable
	view                 viewMode
	items                []item
	marks                []int
	maxBottomThroughItem []int
	cur, selectionAnchor int
	top, total           int
	from                 float64
	rail, col            int
	railW                int
	page                 int
	room, margin         int
	query                string
	searchFrom           int
	hideResolved         bool
	hideLint             bool

	edit    *editor
	pick    *picker
	confirm *confirm
	search  *field
	zoom    *zoom
	help    bool
	helpTop int

	msg     string
	msgErr  bool
	back    []place
	ahead   []place
	blurred bool
	unseen  bool
	status  string
	quit    bool
	program *program
	jobs    []cmd
	partial bool
	parsed  *mdparse.Doc

	tree            *tree
	pendingBaseline cmd
}

func newModel(out io.Writer, files []string, agent string, w, h int) *model {
	m := &model{out: out, files: files, agent: agent, selectionAnchor: noSelection, cache: newCache(), look: loadLook(), t: themes[0]}
	m.scr.links = &m.links
	m.scr.cursorX = -1
	m.w, m.h = w, h
	m.scr.resize(w, h)
	m.useTheme()
	return m
}

func Run(files []string, agent string) error {
	if len(files) == 0 {
		return fmt.Errorf("no files to open")
	}
	t := newTerminal()
	m := t.reviewer(files, agent)
	if err := m.open(files[0], 0); err != nil {
		return err
	}
	return m.run(t)
}

func Browse(root string, docs []review.DocInfo, agent string) error {
	if len(docs) == 0 {
		return fmt.Errorf("no files to open")
	}
	files := make([]string, len(docs))
	for i, d := range docs {
		files[i] = d.Path
	}
	t := newTerminal()
	m := t.reviewer(files, agent)
	if err := m.openFolder(root, docs); err != nil {
		return err
	}
	return m.run(t)
}

func (t *terminal) reviewer(files []string, agent string) *model {
	debug.SetGCPercent(400)
	w, h := t.size()
	return newModel(t.out, files, agent, w, h)
}

func RunStdin() error {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return err
	}
	defer tty.Close()
	t := newTerminal()
	t.in = tty
	m := t.reviewer(nil, "")
	if err := m.readStdin(os.Stdin); err != nil {
		return err
	}
	return m.run(t)
}

func (m *model) run(t *terminal) error {
	if err := t.start(); err != nil {
		return err
	}
	defer func() {
		t.finish()
		if m.status != "" {
			fmt.Fprint(t.out, rex.Status("clear", "", "", ""))
		}
	}()
	m.draw()
	m.asked = m.path != "" && review.Asked(m.path)
	m.report()
	if m.look.Theme == "" {
		fmt.Fprint(t.out, askColor)
	}
	t.listen()
	m.loop(t)
	return nil
}

func (m *model) readStdin(in io.Reader) error {
	src, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	return m.take(string(src), &review.Review{Next: 1})
}

func (m *model) loop(t *terminal) {
	done := make(chan after, 8)
	start := func(c cmd) {
		if c != nil {
			go func() { done <- c() }()
		}
	}
	work := func() {
		for _, c := range m.jobs {
			start(c)
		}
		m.jobs = nil
	}
	work()
	var poll <-chan time.Time
	if m.path != "" {
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		poll = ticker.C
	}
	var frames <-chan time.Time
	handle := func(e event) {
		if e.size {
			m.resize(t.size())
			return
		}
		start(m.event(e))
	}
	for !m.quit {
		select {
		case e := <-t.events:
			handle(e)
			for more := true; more && !m.quit; {
				select {
				case e := <-t.events:
					handle(e)
				default:
					more = false
				}
			}
			if m.moving() {
				m.glide()
			}
		case f := <-done:
			if f != nil {
				start(f(m))
			}
		case <-poll:
			if m.tree != nil && m.tree.shown && !m.blurred {
				m.scan(4 * time.Second)
			}
			m.refresh()
			m.asked = review.Asked(m.path)
			m.report()
		case <-frames:
			m.glide()
		}
		if p := m.program; p != nil {
			m.program = nil
			t.pause()
			t.finish()
			err := p.run(t.in)
			t.start()
			t.read()
			m.resize(t.size())
			start(p.then(err)(m))
		}
		m.draw()
		work()
		frames = nil
		if m.moving() {
			frames = time.After(8 * time.Millisecond)
		}
	}
}

func (m *model) draw() {
	m.paint()
	if b := m.scr.flush(); b != nil {
		m.out.Write(b)
	}
}

func (m *model) resize(w, h int) {
	if w == m.w && h == m.h {
		m.scr.shown = nil
		return
	}
	if m.zoom != nil && !m.zoom.art && w != m.w {
		m.zoom.lay(max(w-2, 1))
	}
	m.w, m.h, m.helpTop = w, h, 0
	m.scr.resize(w, h)
	m.reflowSelection()
	if m.tree != nil {
		m.tree.follow(m.treeRows())
	}
	if it := m.current(); it != nil && (it.off >= m.top+m.bodyHeight() || it.off+len(it.lines) <= m.top) {
		m.show(m.cur)
	}
	m.from = float64(m.top)
}

func (m *model) moving() bool { return m.shownTop() != m.top }

func (m *model) shownTop() int { return int(m.from + 0.5) }

func (m *model) glide() {
	gap := float64(m.top) - m.from
	if step := gap * 0.34; step > 0.5 || step < -0.5 {
		m.from += step
	} else {
		m.from = float64(m.top)
	}
}

func (m *model) settle() {
	far := float64(m.bodyHeight())
	if !m.look.Motion {
		m.from = float64(m.top)
	}
	m.from = min(max(m.from, float64(m.top)-far, 0), float64(m.top)+far, float64(max(m.total+1-m.bodyHeight(), 0)))
	if gap := float64(m.top) - m.from; gap > -3 && gap < 3 {
		m.from = float64(m.top)
	}
}

func (m *model) open(path string, line int) error {
	if err := m.previewFile(path, line); err != nil {
		return err
	}
	m.queueBaseline()
	return nil
}

func (m *model) queueBaseline() {
	if m.pendingBaseline != nil {
		m.jobs = append(m.jobs, m.pendingBaseline)
		m.pendingBaseline = nil
	}
}

func (m *model) previewFile(path string, line int) error {
	path = review.Canon(path)
	docMod := review.ModTime(path)
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	rev, err := review.Load(path)
	if err != nil {
		return err
	}
	m.pendingBaseline = nil
	if rev.Baseline == nil {
		first := string(src)
		m.pendingBaseline = func() after {
			_, err := review.Update(path, func(r *review.Review) error {
				if r.Baseline == nil {
					r.Baseline = &first
				}
				return nil
			})
			return func(m *model) cmd { m.try(err); return nil }
		}
	}
	m.path, m.view, m.query, m.docMod, m.asked = path, viewRead, "", docMod, false
	m.items, m.cur, m.top, m.from = nil, 0, 0, 0
	m.lint = nil
	if line == 0 && len(rev.Read) == 0 && m.previewLargeDocument(string(src), rev) {
		return nil
	}
	if err := m.take(string(src), rev); err != nil {
		return err
	}
	if line > 0 {
		m.gotoLine(line)
	} else if i := m.firstUnread(); i > 0 {
		m.gotoLine(m.sections[i].start)
		m.say("Back at the first section you haven't read. g goes to the top.")
	}
	m.from = float64(m.top)
	m.report()
	return nil
}

func (m *model) whole() {
	at, top := m.cur, m.top
	m.partial = false
	m.try(m.load())
	m.cur, m.top = min(at, len(m.items)-1), top
	m.clamp()
}

const previewLines = 400

func (m *model) previewLargeDocument(src string, rev *review.Review) bool {
	cut := 0
	for range previewLines {
		n := strings.IndexByte(src[cut:], '\n')
		if n < 0 {
			return false
		}
		cut += n + 1
	}
	if strings.Count(src[cut:], "\n") < 2*previewLines {
		return false
	}
	m.src, m.doc, m.rev = src[:cut], mdparse.Parse(src[:cut]), &review.Review{Path: rev.Path}
	m.hash, m.hunks, m.sections = "", nil, sections(m.doc)
	m.partial = true
	m.readProgress()
	m.layout()
	m.from = float64(m.top)
	m.report()
	m.jobs = append(m.jobs, func() after {
		doc := mdparse.Parse(src)
		return func(m *model) cmd {
			if !m.partial || m.path != rev.Path {
				return nil
			}
			m.parsed = doc
			m.try(m.take(src, rev))
			m.report()
			return nil
		}
	})
	return true
}

func (m *model) load() error {
	docMod := review.ModTime(m.path)
	src, err := os.ReadFile(m.path)
	if err != nil {
		return err
	}
	rev, err := review.Load(m.path)
	if err != nil {
		return err
	}
	m.docMod = docMod
	return m.take(string(src), rev)
}

func (m *model) take(src string, rev *review.Review) error {
	var err error
	doc := m.parsed
	if m.parsed = nil; doc == nil {
		doc = mdparse.Parse(src)
	}
	m.partial = false
	if rev.Sync(doc) {
		if rev, err = review.Update(m.path, func(r *review.Review) error { r.Sync(doc); return nil }); err != nil {
			return err
		}
	}
	if it := m.current(); it != nil && it.comment == nil {
		if at, _, ok := review.Locate(doc, it.start, it.end, m.text(it.start, it.end)); ok {
			it.start = at
		}
	}
	m.src, m.hash, m.doc = src, review.Hash(src), doc
	path := m.path
	m.jobs = append(m.jobs, func() after {
		lint := review.Lint(path, doc)
		return func(m *model) cmd {
			if m.doc == doc && !slices.Equal(m.lint, lint) {
				m.lint = lint
				m.layout()
			}
			return nil
		}
	})
	m.sections = sections(doc)
	m.adopt(rev)
	return nil
}

func (m *model) adopt(rev *review.Review) {
	m.rev = rev
	m.readProgress()
	m.hunks = nil
	if rev.Baseline != nil && *rev.Baseline != m.src {
		m.hunks = review.Hunks(mdparse.Lines(*rev.Baseline), m.doc.Lines)
	}
	if m.view == viewDiff && len(m.hunks) == 0 {
		m.view = viewRead
	}
	m.layout()
}

func (m *model) change(fn func(*review.Review) error) bool {
	if m.path == "" {
		if err := fn(m.rev); err != nil {
			m.fail(err)
			return false
		}
		m.adopt(m.rev)
		return true
	}
	rev, err := review.Update(m.path, func(r *review.Review) error {
		r.Sync(m.doc)
		return fn(r)
	})
	if err != nil {
		m.fail(err)
		return false
	}
	m.adopt(rev)
	m.report()
	return true
}

func (m *model) say(format string, args ...any) {
	m.msg, m.msgErr = fmt.Sprintf(format, args...), false
}
func (m *model) fail(err error) { m.msg, m.msgErr = err.Error(), true }

func (m *model) refresh() {
	docMod, revMod := review.ModTime(m.path), review.ModTime(review.File(m.path))
	if m.partial {
		return
	}
	if docMod.IsZero() {
		if !m.docMod.IsZero() {
			m.docMod = time.Time{}
			m.msg, m.msgErr = "This file is gone from disk. Showing the last version.", true
		}
		return
	}
	docNew := !docMod.Equal(m.docMod)
	if !docNew && revMod.Equal(m.rev.Mod) {
		return
	}
	before, src := m.rev, m.src
	if err := m.load(); err != nil {
		m.docMod, m.rev.Mod = docMod, revMod
		m.fail(err)
		return
	}
	switch {
	case m.src != src:
		m.say("File changed, %s since your last review. Press ) to see them.", count(len(m.hunks), "change"))
		if len(m.hunks) == 0 {
			m.say("File changed back to the version you reviewed.")
		}
	case len(m.rev.Open()) < len(before.Open()):
		m.say("%s resolved.", count(len(before.Open())-len(m.rev.Open()), "comment"))
	case replies(m.rev) > replies(before):
		m.say("New reply.")
	default:
		return
	}
	m.unseen = m.unseen || m.blurred
	m.report()
}

func replies(r *review.Review) (n int) {
	for _, c := range r.Comments {
		n += len(c.Replies)
	}
	return n
}

func count(n int, word string) string {
	if n != 1 {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}

func (m *model) report() {
	if m.path == "" || !rex.Inside() {
		return
	}
	state, msg := "idle", "Reviewing "+filepath.Base(m.path)
	if n := len(m.rev.Open()); n > 0 {
		msg += ", " + count(n, "open comment")
	}
	if m.unseen {
		state, msg = "done", filepath.Base(m.path)+" changed, ready for another look"
	}
	if m.asked {
		state, msg = "blocked:kind=question", "An agent waits for your review of "+filepath.Base(m.path)
	}
	start, end := m.selected()
	s := rex.Status(state, m.path, msg, fmt.Sprintf("%d-%d", start, min(end, len(m.doc.Lines)))) + ansi.SetWindowTitle(clean(filepath.Base(m.path)))
	if s != m.status {
		m.status = s
		fmt.Fprint(m.out, s)
	}
}

func sections(d *mdparse.Doc) []section {
	var out []section
	add := func(s section) {
		if len(out) > 0 {
			out[len(out)-1].end = s.start - 1
		}
		out = append(out, s)
	}
	for _, b := range d.Blocks {
		if b.Kind == mdparse.KHeading {
			add(section{start: b.Start, title: mdparse.PlainText(b.Text, d.Refs), level: b.Level})
		} else if len(out) == 0 && b.Kind != mdparse.KFrontMatter {
			add(section{start: b.Start, title: "Introduction", level: 1})
		}
	}
	for i := range out {
		if i == len(out)-1 {
			out[i].end = len(d.Lines)
		}
		for _, l := range d.Lines[out[i].start-1 : out[i].end] {
			in := false
			for k := 0; k < len(l); k++ {
				if space := l[k] == ' '; !space && !in {
					in = true
					out[i].words++
				} else if space {
					in = false
				}
			}
		}
	}
	return out
}

func (m *model) fingerprint(i int) string {
	s := &m.sections[i]
	if s.print == "" {
		s.print = review.Hash(strings.TrimSpace(strings.Join(m.doc.Lines[s.start-1:s.end], "\n")))
	}
	return s.print
}

func (m *model) firstUnread() int {
	for i := range m.sections {
		if !m.isRead(i) {
			return i
		}
	}
	return -1
}

func (m *model) readProgress() {
	known := make(map[string]bool, len(m.rev.Read))
	for _, fingerprint := range m.rev.Read {
		known[fingerprint] = true
	}
	m.readSections, m.unreadWords = 0, 0
	for i := range m.sections {
		s := &m.sections[i]
		s.read = len(known) > 0 && known[m.fingerprint(i)]
		if s.read {
			m.readSections++
		} else {
			m.unreadWords += s.words
		}
	}
}

func (m *model) isRead(i int) bool { return m.sections[i].read }

func (m *model) sectionAt(line int) int {
	i, found := slices.BinarySearchFunc(m.sections, line, func(s section, n int) int { return s.start - n })
	if found {
		return i
	}
	return i - 1
}

const headRows, footRows = 2, 1

func (m *model) arrange() {
	const railMin, gap = 20, 3
	left := m.dockW()
	m.page, m.rail, m.margin = left, -1, 0
	if railW := min(max((m.w-left)/8, railMin), 32); m.view == viewRead && len(m.sections) > 2 && m.w-left-1-railW-gap >= minProse+12 {
		m.rail, m.railW = left+1, railW
		m.page = m.rail + m.railW + gap
	}
	available := m.w - m.page
	gutter := min(max(available/16, 3), 6)
	measure := proseWidth(available) * 100 / m.look.percent()
	m.room = max(min(available-2*gutter, measure), 1)
	m.col = max(left+(m.w-left-m.room)/2, m.page+gutter)
	if m.view != viewRead {
		return
	}
	if right := m.w - m.col - m.room - 3; right >= 34 {
		m.margin = min(right, 48)
	}
}

func (m *model) newRenderer() *renderer {
	wide := m.w - m.page - 6
	return &renderer{doc: m.doc, t: m.t, room: m.room, wide: max(wide, m.room), query: strings.ToLower(m.query), links: &m.links, cache: m.cache}
}

func (m *model) reflowSelection() {
	anchor := m.selectionAnchor
	m.layout()
	m.selectionAnchor = anchor
}

func (m *model) layout() {
	if m.doc == nil {
		return
	}
	old := m.current()
	screenRow := 0
	if old != nil {
		screenRow = old.off - m.top
	}
	m.arrange()
	r := m.newRenderer()
	var units []unit
	switch m.view {
	case viewSource:
		units = r.source()
	case viewDiff:
		units = r.diff(m.hunks)
	default:
		units = r.units()
	}
	if len(units) == 0 {
		l := text("This file is empty.", style{fg: m.t.note, attr: italic})
		units = []unit{{start: 1, end: 1, block: -1, lines: []line{l}, w: l.w}}
	}

	last := func(at int) int {
		i, _ := slices.BinarySearchFunc(units, at+1, func(u unit, n int) int { return u.start - n })
		return max(i-1, 0)
	}
	with := map[int][]*review.Comment{}
	for _, c := range m.rev.Comments {
		if !c.Resolved || !m.hideResolved {
			at := last(c.End)
			with[at] = append(with[at], c)
		}
	}
	if !m.hideLint {
		for _, f := range m.lint {
			u := &units[last(f.Line)]
			u.lines = slices.Clip(u.lines)
			u.lines = append(u.lines, r.wrapper().wrap([]span{{"⚠ " + f.Msg, style{fg: m.t.amber, attr: italic}}}, fixed(r.room))...)
		}
	}

	items := make([]item, 0, len(units)+len(m.rev.Comments))
	row, noteRow := 0, 0
	if m.h >= 16 {
		row = 1
	}
	hunk := 0
	for i, u := range units {
		it := item{unit: u}
		if u.w > m.room || u.centered {
			it.x = (m.room - u.w) / 2
		}
		if u.w > m.room {
			it.x = max(min(it.x, m.w-3-u.w-m.col), m.page+3-m.col)
			row = max(row, noteRow-u.gap)
		}
		if m.view != viewDiff {
			for hunk < len(m.hunks) && m.hunks[hunk].End < u.start && m.hunks[hunk].Start < u.start {
				hunk++
			}
			it.changed = hunk < len(m.hunks) && m.hunks[hunk].Touches(u.start, u.end)
		}
		if i > 0 {
			row += u.gap
		}
		it.off = row
		row += len(u.lines)
		items = append(items, it)
		for _, c := range with[i] {
			w := r.wrapper()
			n := item{comment: c, unit: unit{start: c.Start, end: c.End, block: -1}}
			if m.margin > 0 && it.x+u.w <= m.room {
				n.side, n.x = true, m.room+3
				n.lines = m.card(r, w, c, m.margin-2)
				n.off = max(it.off, noteRow)
				noteRow = n.off + len(n.lines) + 1
			} else {
				n.x = 2
				n.lines = m.card(r, w, c, min(m.room, 74)-4)
				n.off = row
				row += len(n.lines)
			}
			n.plain = w.plain.String()
			items = append(items, n)
		}
	}
	m.items = items
	m.marks, m.maxBottomThroughItem = m.marks[:0], m.maxBottomThroughItem[:0]
	maxBottom := 0
	for i := range items {
		it := &items[i]
		maxBottom = max(maxBottom, it.off+len(it.lines))
		m.maxBottomThroughItem = append(m.maxBottomThroughItem, maxBottom)
		if it.changed || it.comment != nil && !it.comment.Resolved {
			m.marks = append(m.marks, i)
		}
	}
	m.total = max(row, noteRow-1)
	m.selectionAnchor = noSelection
	if old != nil {
		m.cur = m.find(old)
		if screenRow < 0 && -screenRow < len(old.lines) {
			screenRow = screenRow * len(m.items[m.cur].lines) / max(len(old.lines), 1)
		}
		top := m.items[m.cur].off - screenRow
		m.from += float64(top - m.top)
		m.top = top
	}
	m.cur = min(max(m.cur, 0), len(m.items)-1)
	m.clamp()
}

func (m *model) find(old *item) int {
	at := 0
	for i, it := range m.items {
		if old.comment != nil && it.comment != nil && it.comment.ID == old.comment.ID {
			return i
		}
		if it.comment == nil && it.start <= old.start {
			at = i
		}
	}
	return at
}

func (m *model) current() *item {
	if m.cur < 0 || m.cur >= len(m.items) {
		return nil
	}
	return &m.items[m.cur]
}

func (m *model) bodyHeight() int {
	h := m.h - headRows - footRows
	if m.edit != nil {
		h -= m.edit.height(m.h) + 2
	}
	return max(h, 1)
}

func (m *model) clamp() {
	m.top = max(min(m.top, m.total+1-m.bodyHeight()), 0)
	m.settle()
}

func (m *model) show(i int) {
	it, h := m.items[i], m.bodyHeight()
	if bottom := it.off + len(it.lines); bottom > m.top+h {
		m.top = bottom - h
	}
	m.top = min(m.top, max(it.off-1, 0))
	m.clamp()
}

func (m *model) selectItem(i int, jump bool) {
	m.cur = min(max(i, 0), len(m.items)-1)
	if jump {
		m.top = m.items[m.cur].off - 1
		m.clamp()
	}
	m.show(m.cur)
}

func (m *model) step(dir int) {
	it, h := m.current(), m.bodyHeight()
	bottom := it.off + len(it.lines)
	if dir > 0 && it.off <= m.top+h && bottom > m.top+h {
		m.top = min(m.top+max(h/2, 1), bottom-h)
		m.clamp()
		return
	}
	if dir < 0 && it.off < m.top && bottom > m.top {
		m.top = max(m.top-max(h/2, 1), it.off-1)
		m.clamp()
		return
	}
	m.selectItem(m.cur+dir, false)
}

func (m *model) scroll(rows int) {
	m.top += rows
	m.clamp()
	h := m.bodyHeight()
	for m.cur < len(m.items)-1 && m.items[m.cur].off+len(m.items[m.cur].lines) <= m.top {
		m.cur++
	}
	for m.cur > 0 && m.items[m.cur].off >= m.top+h {
		m.cur--
	}
}

func (m *model) jump(dir int, what string, match func(*item) bool) {
	n := len(m.items)
	for k := 1; k <= n; k++ {
		i := ((m.cur+dir*k)%n + n) % n
		if match(&m.items[i]) {
			wrapped := dir > 0 && i <= m.cur || dir < 0 && i >= m.cur
			m.selectItem(i, true)
			if wrapped {
				m.say("Back around to the %s %s.", map[int]string{1: "first", -1: "last"}[dir], what)
			}
			return
		}
	}
	m.say("No %s here.", what)
}

func (m *model) gotoLine(line int) {
	at := 0
	for i, it := range m.items {
		if it.comment == nil && it.start <= line {
			at = i
		}
	}
	m.selectItem(at, true)
}

func (m *model) selectedItems() (int, int) {
	if m.selectionAnchor == noSelection {
		return m.cur, m.cur
	}
	return min(m.cur, m.selectionAnchor), max(m.cur, m.selectionAnchor)
}

func (m *model) selected() (start, end int) {
	a, b := m.selectedItems()
	start, end = len(m.doc.Lines)+1, 0
	for _, it := range m.items[a : b+1] {
		start, end = min(start, it.start), max(end, it.end)
	}
	return start, end
}

func (m *model) text(start, end int) string {
	if start < 1 || end > len(m.doc.Lines) || start > end {
		return ""
	}
	return strings.Join(m.doc.Lines[start-1:end], "\n")
}

func (m *model) rel(path string) string {
	cwd, err := os.Getwd()
	if err != nil {
		return path
	}
	if r, err := filepath.Rel(review.Canon(cwd), path); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, home+"/") {
		return "~" + path[len(home):]
	}
	return path
}
