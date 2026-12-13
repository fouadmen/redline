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

// cmd is work done in the background. What it returns runs on the model.
type cmd func() after

type after func(*model) cmd

type viewMode int

const (
	viewRead viewMode = iota
	viewSource
	viewDiff
)

// item is one stop for the cursor: a piece of the document or a comment.
type item struct {
	unit
	comment *review.Comment
	changed bool
	off     int  // its first row
	x       int  // its first column, counted from the text
	side    bool // it sits in the margin
}

// section is a heading and the text up to the next heading.
type section struct {
	start, end int
	title      string
	level      int
	read       bool
	words      int
	print      string // a fingerprint of the text, once somebody asked
}

type place struct {
	path string
	line int
	top  int // the row that was at the top
}

type model struct {
	out   io.Writer // for escape sequences that aren't part of the screen
	files []string  // to step through with Tab
	agent string    // the pane to send reviews to, if known

	index   int // of indexOf among files
	indexOf string
	asked   bool // an agent waits for this review

	path                      string
	src                       string
	hash                      string // of src
	doc                       *mdparse.Doc
	rev                       *review.Review
	hunks                     []review.Hunk
	lint                      []review.Finding
	sections                  []section
	readSections, unreadWords int
	docMod                    time.Time

	w, h         int
	scr          screen
	look         look
	t            *theme
	cache        *cache
	links        linkTable
	view         viewMode
	items        []item
	marks        []int   // items with a comment or a change
	reach        []int   // the lowest row of each item and all before it
	cur, mark    int     // mark is the other end of a range, or -1
	top, total   int     // first row shown, rows in all
	from         float64 // where the view is on its way to top
	rail, col    int     // columns where the outline and the text start
	railW        int     // columns for the outline
	page         int     // first column right of the tree and the outline
	room, margin int     // columns for text, and for notes beside it
	query        string
	searchFrom   int // where the cursor was before searching
	hideResolved bool
	hideLint     bool

	// At most one of these is open.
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
	unseen  bool // the file changed while the pane was out of focus
	status  string
	quit    bool
	program *program // to run in the foreground
	jobs    []cmd    // to start once the screen is drawn
	partial bool     // only the start of the file is in
	parsed  *mdparse.Doc

	tree      *tree // the folder on the left, once asked for
	peeking   bool  // a file shows while you browse, and isn't opened yet
	firstLook cmd   // keeps the file as you first saw it, once it is opened
}

func newModel(out io.Writer, files []string, agent string, w, h int) *model {
	m := &model{out: out, files: files, agent: agent, mark: -1, cache: newCache(), look: loadLook(), t: themes[0]}
	m.scr.links = &m.links
	m.scr.cursorX = -1
	m.w, m.h = w, h
	m.scr.resize(w, h)
	m.useTheme()
	return m
}

// Run opens the reviewer on the first file.
func Run(files []string, agent string) error { return run(files, agent, "", nil) }

// Browse opens a folder: its files on the left, and the first one beside them.
func Browse(root string, docs []review.DocInfo, agent string) error {
	files := make([]string, len(docs))
	for i, d := range docs {
		files[i] = d.Path
	}
	return run(files, agent, root, docs)
}

func run(files []string, agent, root string, docs []review.DocInfo) error {
	debug.SetGCPercent(400) // memory is cheap, a pause while scrolling isn't
	t := newTerminal()
	w, h := t.size()
	m := newModel(t.out, files, agent, w, h)
	if err := m.openFolder(root, docs); err != nil {
		return err
	}
	if err := t.start(); err != nil {
		return err
	}
	defer func() {
		t.finish()
		if m.status != "" {
			fmt.Fprint(t.out, rex.Status("clear", "", "", ""))
		}
	}()
	m.draw() // before anything else, so it's there at once
	m.asked = review.Asked(m.path)
	m.report()
	if m.look.Theme == "" { // pick one that suits the terminal
		fmt.Fprint(t.out, askColor)
	}
	t.listen()
	m.loop(t)
	return nil
}

// loop runs until you quit. It draws as soon as an event is handled.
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
	poll := time.NewTicker(400 * time.Millisecond)
	defer poll.Stop()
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
			for more := true; more && !m.quit; { // take everything that is waiting, then draw once
				select {
				case e := <-t.events:
					handle(e)
				default:
					more = false
				}
			}
			if m.moving() { // the first step comes with the key, not a frame later
				m.glide()
			}
		case f := <-done:
			if f != nil {
				start(f(m))
			}
		case <-poll.C:
			if m.tree != nil && m.tree.shown && !m.blurred { // new files appear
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
			err := p.run()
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

// draw brings the screen up to date.
func (m *model) draw() {
	m.paint()
	if b := m.scr.flush(); b != nil {
		m.out.Write(b)
	}
}

func (m *model) resize(w, h int) {
	if w == m.w && h == m.h {
		m.scr.shown = nil // something else may have drawn on the screen
		return
	}
	if m.zoom != nil && !m.zoom.art && w != m.w {
		m.zoom.lay(max(w-2, 1))
	}
	mark := m.mark
	m.w, m.h, m.helpTop = w, h, 0
	m.scr.resize(w, h)
	m.layout()
	if m.tree != nil {
		m.tree.follow(m.treeRows())
	}
	if it := m.current(); it != nil && (it.off >= m.top+m.bodyHeight() || it.off+len(it.lines) <= m.top) {
		m.show(m.cur)
	}
	m.mark = mark // resizing only changes the wrapping
	m.from = float64(m.top)
}

// Moving goes fast at first and then settles, in about a tenth of a second.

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

// settle starts the way to a new place. A long jump only shows its end.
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

// open shows a file at a line. Line 0 is the first unread section.
func (m *model) open(path string, line int) error {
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
	m.firstLook = nil
	if rev.Baseline == nil { // the first look is what later edits are compared with
		first := string(src)
		look := func() after {
			_, err := review.Update(path, func(r *review.Review) error {
				if r.Baseline == nil {
					r.Baseline = &first
				}
				return nil
			})
			return func(m *model) cmd { m.try(err); return nil }
		}
		if m.peeking { // passing over a file in the tree isn't a look
			m.firstLook = look
		} else {
			m.jobs = append(m.jobs, look)
		}
	}
	m.path, m.view, m.query, m.docMod, m.asked = path, viewRead, "", docMod, false
	m.items, m.cur, m.top, m.from = nil, 0, 0, 0
	m.lint = nil
	if line == 0 && len(rev.Read) == 0 && m.preview(string(src), rev) {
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

// whole takes in the rest of a file that shows only its start.
func (m *model) whole() {
	at, top := m.cur, m.top
	m.partial = false
	m.try(m.load())
	m.cur, m.top = min(at, len(m.items)-1), top
	m.clamp()
}

// previewLines is enough to fill any screen.
const previewLines = 400

// preview shows the start of a very long file at once, and takes in the rest
// right after. It reports false for files where that isn't worth it.
func (m *model) preview(src string, rev *review.Review) bool {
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
	// Comments come with the whole file: where they belong depends on all of it.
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
			if !m.partial || m.path != rev.Path { // something else was opened meanwhile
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

// load reads the file and its review again.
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

// take shows a version of the file with its review.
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
	// Stay on the same text, even if lines were added above it.
	if it := m.current(); it != nil && it.comment == nil {
		if at, _, ok := review.Locate(doc, it.start, it.end, m.text(it.start, it.end)); ok {
			it.start = at
		}
	}
	m.src, m.hash, m.doc = src, review.Hash(src), doc
	// Checking links reads other files. Show the text first.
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

// adopt shows a new version of the review.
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

// change edits the stored review and shows the result.
func (m *model) change(fn func(*review.Review) error) bool {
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

// refresh reloads what changed on disk.
func (m *model) refresh() {
	docMod, revMod := review.ModTime(m.path), review.ModTime(review.File(m.path))
	if m.partial {
		return // the whole file is on its way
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
		m.docMod, m.rev.Mod = docMod, revMod // don't report the same problem twice a second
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

// report tells Rex what is going on here. "done" makes Rex mark the tab, so a
// reviewer in the background can say that the agent has answered.
func (m *model) report() {
	if !rex.Inside() {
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
	s := rex.Status(state, m.path, msg, fmt.Sprintf("%d-%d", start, min(end, len(m.doc.Lines)))) + ansi.SetWindowTitle("✎ "+clean(filepath.Base(m.path)))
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

// fingerprint identifies the text of section i, so that an edit makes it unread.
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

// Reading progress only changes when the document or its review changes.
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

// sectionAt returns the index of the section a line is in, or -1.
func (m *model) sectionAt(line int) int {
	i, found := slices.BinarySearchFunc(m.sections, line, func(s section, n int) int { return s.start - n })
	if found {
		return i
	}
	return i - 1
}

// Rows above the text, and below it.
const headRows, footRows = 2, 1

// The tree and the outline keep their own columns, like any sidebar, so what
// a document holds never moves or hides them. Whether the outline shows
// depends on the pane alone. Prose is centered on the pane when that clears
// them, and right beside them otherwise. Notes take the right gutter.
func (m *model) arrange() {
	const railMin, gap = 20, 3
	left := m.dockW()
	m.page, m.rail, m.margin = left, -1, 0
	// It shows when the prose beside it keeps its full measure, gutters included.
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
	wide := m.w - m.page - 6 // reserve the selection bar and the scroll map
	return &renderer{doc: m.doc, t: m.t, room: m.room, wide: max(wide, m.room), query: strings.ToLower(m.query), links: &m.links, cache: m.cache}
}

// layout places everything again and keeps the cursor where it was.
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

	// A comment shows with the last unit that starts at or before its end.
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
			u.lines = slices.Clip(u.lines) // the rest is shared with the cache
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
			// Center wide blocks on the prose, inside the page. Finish any
			// preceding margin note before using its columns.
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
	m.marks, m.reach = m.marks[:0], m.reach[:0]
	low := 0
	for i := range items {
		it := &items[i]
		low = max(low, it.off+len(it.lines))
		m.reach = append(m.reach, low)
		if it.changed || it.comment != nil && !it.comment.Resolved {
			m.marks = append(m.marks, i)
		}
	}
	m.total = max(row, noteRow-1)
	m.mark = -1
	if old != nil {
		m.cur = m.find(old)
		// Partway down a long paragraph, keep the same fraction in view
		// as its words rewrap.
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

// find returns the item closest to one from an earlier layout.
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

// bodyHeight is the number of rows for the document.
func (m *model) bodyHeight() int {
	h := m.h - headRows - footRows
	if m.edit != nil {
		h -= m.edit.height(m.h) + 2
	}
	return max(h, 1)
}

func (m *model) clamp() {
	// Leave a little air below the end.
	m.top = max(min(m.top, m.total+1-m.bodyHeight()), 0)
	m.settle()
}

// show scrolls until item i is visible. A tall item shows its top.
func (m *model) show(i int) {
	it, h := m.items[i], m.bodyHeight()
	if bottom := it.off + len(it.lines); bottom > m.top+h {
		m.top = bottom - h
	}
	m.top = min(m.top, max(it.off-1, 0))
	m.clamp()
}

// selectItem moves the cursor. With jump, the item goes to the top.
func (m *model) selectItem(i int, jump bool) {
	m.cur = min(max(i, 0), len(m.items)-1)
	if jump {
		m.top = m.items[m.cur].off - 1
		m.clamp()
	}
	m.show(m.cur)
}

// step moves one item, but first scrolls through an item taller than the pane.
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

// scroll moves the view and brings the cursor along if it would be left behind.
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

// jump selects the next item that matches, going around at the end.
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

// selected returns the source lines under the cursor, or under the range.
func (m *model) selected() (start, end int) {
	a, b := m.cur, m.cur
	if m.mark >= 0 {
		a, b = min(m.cur, m.mark), max(m.cur, m.mark)
	}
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
