package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"redline/internal/bigfile"
	"redline/internal/mdparse"
	"redline/internal/review"
)

const mostFindingsShown = 1000

func (m *model) open(path string, line int) error {
	if err := m.previewFile(path, line); err != nil {
		return err
	}
	m.queueBaseline()
	return nil
}

func (m *model) queueBaseline() {
	if m.pendingBaseline != nil {
		m.whenQuiet(nil, m.pendingBaseline)
		m.pendingBaseline = nil
	}
}

func readSource(path string) (string, error) { return bigfile.Read(path, review.StateDir()) }

func (m *model) previewFile(path string, line int) error {
	path = review.Canon(path)
	docMod := review.ModTime(path)
	src, err := readSource(path)
	if err != nil {
		return err
	}
	rev, err := review.Load(path)
	if err != nil {
		return err
	}
	m.pendingBaseline = nil
	if rev.Seen == "" {
		m.pendingBaseline = func() after {
			_, err := review.Update(path, func(r *review.Review) error {
				if r.Seen == "" {
					r.See(src)
				}
				return nil
			})
			return func(m *model) cmd { m.try(err); return nil }
		}
	}
	m.path, m.view, m.query, m.docMod, m.asked = path, viewRead, "", docMod, false
	m.items, m.pages, m.folds, m.compared, m.pictures = nil, nil, folds{}, comparison{}, nil
	m.cur, m.top, m.from = 0, 0, 0
	m.lint = nil
	if line == 0 && len(rev.Read) == 0 && m.previewLargeDocument(src, rev) {
		return nil
	}
	if err := m.take(src, rev); err != nil {
		return err
	}
	if line > 0 {
		m.gotoLine(line)
	} else if i := m.firstUnread(); i > 0 {
		m.gotoLine(m.sectionStart(i))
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

func startOfDocument(src string) (start string, isMuchLonger bool) {
	cut := 0
	for range previewLines {
		n := strings.IndexByte(src[cut:], '\n')
		if n < 0 {
			return src, false
		}
		cut += n + 1
	}
	rest := src[cut:min(len(src), cut+bigfile.Large)]
	return src[:cut], strings.Count(rest, "\n") >= 2*previewLines
}

func (m *model) previewLargeDocument(src string, rev *review.Review) bool {
	start, isMuchLonger := startOfDocument(src)
	if !isMuchLonger {
		return false
	}
	m.src, m.book, m.rev = start, mdparse.Open(rev.Path, start), &review.Review{Path: rev.Path}
	m.hash, m.hunks, m.compared = "", nil, comparison{}
	m.partial = true
	m.readProgress()
	m.layout()
	m.from = float64(m.top)
	m.report()
	m.readInBackground(src, func(m *model, read *readDocument) {
		if m.partial && m.path == rev.Path {
			m.alreadyRead = read
			m.try(m.take(src, rev))
			m.report()
		}
	})
	return true
}

type readDocument struct {
	book *mdparse.Book
	hash string
}

func (m *model) readInBackground(src string, then func(*model, *readDocument)) {
	path := m.path
	m.jobs = append(m.jobs, func() after {
		read := &readDocument{mdparse.Open(path, src), review.Hash(src)}
		return func(m *model) cmd { then(m, read); return nil }
	})
}

func (m *model) load() error {
	docMod := review.ModTime(m.path)
	src, err := readSource(m.path)
	if err != nil {
		return err
	}
	rev, err := review.Load(m.path)
	if err != nil {
		return err
	}
	m.docMod = docMod
	return m.take(src, rev)
}

func (m *model) take(src string, rev *review.Review) error {
	var err error
	read := m.alreadyRead
	if m.alreadyRead = nil; read == nil {
		read = &readDocument{mdparse.Open(m.path, src), review.Hash(src)}
	}
	book := read.book
	m.partial = false
	if rev.Sync(book) {
		if rev, err = review.Update(m.path, func(r *review.Review) error { r.Sync(book); return nil }); err != nil {
			return err
		}
	}
	if it := m.current(); it != nil && it.comment == nil {
		if at, _, ok := review.Locate(book, it.start, it.end, m.text(it.start, it.end)); ok {
			moved := *it.unit
			moved.start = at
			it.unit = &moved
		}
	}
	m.src, m.hash, m.book = src, read.hash, book
	m.pictures = nil
	m.adopt(rev)
	m.checkInBackground()
	return nil
}

func (m *model) checkInBackground() {
	path, book := m.path, m.book
	m.whenQuiet(book, func() after {
		lint := review.LintUpTo(path, book, mostFindingsShown)
		return func(m *model) cmd {
			if m.book == book && !slices.Equal(m.lint, lint) {
				m.outdateFindings()
				m.lint = lint
				m.outdateFindings()
				m.layout()
			}
			return nil
		}
	})
}

func (m *model) outdateFindings() {
	for _, f := range m.lint {
		m.outdateLines(f.Line, f.Line)
	}
}

func (m *model) outdateComments() {
	if m.rev == nil {
		return
	}
	for _, c := range m.rev.Comments {
		m.outdateLines(c.End, c.End)
	}
}

func (m *model) adopt(rev *review.Review) {
	m.outdateComments()
	m.rev = rev
	m.outdateComments()
	m.readProgress()
	m.compareWithSeen()
	if m.view == viewDiff && len(m.hunks) == 0 {
		m.view = viewRead
	}
	m.layout()
}

type comparison struct{ seen, now string }

func (m *model) compareWithSeen() {
	wanted := comparison{m.rev.Seen, m.hash}
	if wanted == m.compared {
		return
	}
	m.hunks, m.compared = nil, wanted
	if wanted.seen == "" || wanted.seen == wanted.now {
		return
	}
	before, err := m.rev.SeenText()
	if err != nil {
		m.fail(err)
		return
	}
	m.hunks = review.Hunks(mdparse.NewText(before), m.book.Lines)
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
		r.Sync(m.book)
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

func (m *model) refresh() {
	docMod, revMod := review.ModTime(m.path), review.ModTime(review.File(m.path))
	if m.partial || m.isReloading {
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
	if docNew && len(m.src) >= bigfile.Large {
		m.reloadInBackground(docMod)
		return
	}
	before, src := m.rev, m.src
	if err := m.load(); err != nil {
		m.docMod, m.rev.Mod = docMod, revMod
		m.fail(err)
		return
	}
	m.sayWhatChanged(before, src)
}

func (m *model) reloadInBackground(docMod time.Time) {
	path := m.path
	m.isReloading = true
	m.jobs = append(m.jobs, func() after {
		src, err := readSource(path)
		if err != nil {
			return func(m *model) cmd { m.isReloading, m.docMod = false, docMod; m.fail(err); return nil }
		}
		read := &readDocument{mdparse.Open(path, src), review.Hash(src)}
		rev, err := review.Load(path)
		return func(m *model) cmd {
			m.isReloading = false
			if m.path != path || err != nil {
				m.try(err)
				return nil
			}
			before, old := m.rev, m.src
			m.docMod, m.alreadyRead = docMod, read
			m.try(m.take(src, rev))
			m.sayWhatChanged(before, old)
			return nil
		}
	})
}

func (m *model) sayWhatChanged(before *review.Review, src string) {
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

func (m *model) editFile(path string, line int) cmd {
	ed := os.Getenv("VISUAL")
	if ed == "" {
		ed = os.Getenv("EDITOR")
	}
	for _, e := range []string{"nvim", "vim", "vi"} {
		if _, err := exec.LookPath(e); ed == "" && err == nil {
			ed = e
		}
	}
	argv := strings.Fields(ed)
	if len(argv) == 0 {
		m.say("Set EDITOR to edit files from here.")
		return nil
	}
	if slices.Contains([]string{"nvim", "vim", "vi", "nano", "hx", "emacs", "micro"}, filepath.Base(argv[0])) {
		argv = append(argv, fmt.Sprintf("+%d", max(line, 1)))
	}
	m.program = &program{exec.Command(argv[0], append(argv[1:], path)...), func(err error) after {
		return func(m *model) cmd {
			if m.refresh(); err != nil {
				m.fail(err)
			}
			return nil
		}
	}}
	return nil
}
