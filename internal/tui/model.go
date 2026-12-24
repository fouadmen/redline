// Package tui provides the terminal interface for reading and reviewing Markdown.
package tui

import (
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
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

type place struct {
	path string
	line int
	top  int
}

type model struct {
	out       io.Writer
	outputErr error
	files     []string
	agent     string

	index   int
	indexOf string
	asked   bool

	path                      string
	name, nameOf              string
	src                       string
	hash                      string
	book                      *mdparse.Book
	alreadyRead               *readDocument
	rev                       *review.Review
	hunks                     []review.Hunk
	compared                  comparison
	lint                      []review.Finding
	read                      []bool
	prints                    []uint64
	printedBook               *mdparse.Book
	readSections, unreadWords int
	docMod                    time.Time

	w, h              int
	scr               screen
	pictureMode       pictureMode
	cell              image.Point
	album             album
	look              look
	t                 *theme
	links             linkTable
	view              viewMode
	pages             []*page
	heights           pageHeights
	measuring         *mdparse.Book
	folds             folds
	found             []match
	matches           matchCounts
	items             []item
	drawn             map[int][]line
	lowestThroughItem []int32
	cur               int
	selection         selected
	top, total        int
	from              float64
	rail, col         int
	railW             int
	page              int
	room, margin      int
	query             string
	searchFrom        int
	hideResolved      bool
	hideLint          bool

	edit    *editor
	pick    *picker
	confirm *confirm
	search  *field
	zoom    *zoom
	glance  *glance
	grid    *grid
	slides  *slideshow
	help    bool
	helpTop int

	msg              string
	msgErr           bool
	back             []place
	ahead            []place
	blurred          bool
	unseen           bool
	status           string
	quit             bool
	holdsSpareMemory bool
	program          *program
	jobs             []cmd
	chores           []chore
	partial          bool
	isReloading      bool

	tree            *tree
	pendingBaseline cmd
}

func newModel(out io.Writer, files []string, agent string, w, h int) *model {
	m := &model{out: out, files: files, agent: agent, look: loadLook(), t: themes[0]}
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
	useLittleMemory()
	w, h := t.size()
	m := newModel(t.out, files, agent, w, h)
	m.preparePictures(t)
	return m
}

func RunStdin() (err error) {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, tty.Close()) }()
	t := newTerminal()
	t.in = tty
	m := t.reviewer(nil, "")
	if err := m.readStdin(os.Stdin); err != nil {
		return err
	}
	return m.run(t)
}

func (m *model) run(t *terminal) (err error) {
	defer func() {
		t.pause()
		err = errors.Join(err, t.finish())
		if m.status != "" {
			_, clearErr := t.out.WriteString(rex.Status("clear", "", "", ""))
			err = errors.Join(err, clearErr)
		}
	}()
	if err := t.start(); err != nil {
		return err
	}
	if err := m.draw(); err != nil {
		return err
	}
	m.askForGraphics()
	m.asked = m.path != "" && review.Asked(m.path)
	m.report()
	if m.look.Theme == "" {
		m.writeControl(askColor)
	}
	if m.outputErr != nil {
		return m.outputErr
	}
	t.listen()
	return m.loop(t)
}

func (m *model) readStdin(in io.Reader) error {
	src, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	return m.take(string(src), &review.Review{Next: 1})
}

func (m *model) loop(t *terminal) error {
	done := make(chan after, 8)
	running := 0
	start := func(c cmd) {
		if c != nil {
			running++
			go func() { done <- c() }()
		}
	}
	work := func() {
		for _, c := range m.jobs {
			start(c)
			m.holdsSpareMemory = true
		}
		m.jobs = nil
		if running > 0 {
			return
		}
		if next := m.nextChore(); next != nil {
			start(next)
			m.holdsSpareMemory = true
		} else if m.holdsSpareMemory {
			m.holdsSpareMemory = false
			go releaseSpareMemory()
		}
	}
	work()
	var poll <-chan time.Time
	if m.path != "" {
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		poll = ticker.C
	}
	var frames <-chan time.Time
	var morePictures <-chan struct{}
	atOnce := make(chan struct{})
	close(atOnce)
	handle := func(e event) {
		if e.graphics {
			m.usePictures(picturesByTerminal)
			return
		}
		if e.lostPicture > 0 {
			m.terminalLost(e.lostPicture)
			return
		}
		if e.size {
			m.measureCells(t)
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
			running--
			if f != nil {
				start(f(m))
			}
		case <-poll:
			if m.tree != nil && m.tree.shown && !m.blurred {
				m.scan(4 * time.Second)
			}
			m.refresh()
			m.refreshPictures()
			m.asked = review.Asked(m.path)
			m.report()
		case <-frames:
			m.glide()
		case <-morePictures:
		}
		if p := m.program; p != nil {
			m.program = nil
			t.pause()
			if err := t.finish(); err != nil {
				return err
			}
			err := p.run(t.in)
			if err := t.start(); err != nil {
				return err
			}
			t.read()
			m.terminalForgotPictures()
			m.resize(t.size())
			start(p.then(err)(m))
		}
		if err := m.draw(); err != nil {
			return err
		}
		work()
		morePictures, frames = nil, nil
		if m.album.isSending {
			morePictures = atOnce
		}
		if m.moving() {
			frames = time.After(8 * time.Millisecond)
		}
	}
	return nil
}

func (m *model) writeControl(s string) {
	if m.outputErr == nil {
		_, m.outputErr = io.WriteString(m.out, s)
	}
}

func (m *model) draw() error {
	if m.outputErr != nil {
		return m.outputErr
	}
	m.paint()
	if err := m.sendPictures(); err != nil {
		return err
	}
	if b := m.scr.flush(); b != nil {
		_, err := m.out.Write(b)
		return err
	}
	return nil
}

func (m *model) resize(w, h int) {
	if w == m.w && h == m.h {
		m.scr.shown = nil
		return
	}
	if m.zoom != nil && w != m.w {
		m.zoom.lay(max(w-2, 1))
	}
	m.w, m.h, m.helpTop = w, h, 0
	m.scr.resize(w, h)
	m.reflowSelection()
	if m.tree != nil {
		m.tree.follow(m.treeRows())
	}
	if it := m.current(); it != nil && (it.off >= m.top+m.bodyHeight() || it.bottom() <= m.top) {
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

func (m *model) say(format string, args ...any) {
	m.msg, m.msgErr = fmt.Sprintf(format, args...), false
}
func (m *model) fail(err error) { m.msg, m.msgErr = err.Error(), true }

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
	s := rex.Status(state, m.path, msg, fmt.Sprintf("%d-%d", start, min(end, m.book.Lines.Len()))) + ansi.SetWindowTitle(clean(filepath.Base(m.path)))
	if s != m.status {
		m.status = s
		m.writeControl(s)
	}
}

func (m *model) shownPath() string {
	if m.nameOf != m.path {
		m.nameOf, m.name = m.path, clean(m.rel(m.path))
	}
	return m.name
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

func (m *model) try(err error) {
	if err != nil {
		m.fail(err)
	}
}
