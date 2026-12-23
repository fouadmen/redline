package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"redline/internal/mdparse"
	"redline/internal/review"
)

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
	keepMemoryLow(len(src))
	m.pendingBaseline = nil
	if rev.Seen == "" {
		first := string(src)
		m.pendingBaseline = func() after {
			_, err := review.Update(path, func(r *review.Review) error {
				if r.Seen == "" {
					r.See(first)
				}
				return nil
			})
			return func(m *model) cmd { m.try(err); return nil }
		}
	}
	m.path, m.view, m.query, m.docMod, m.asked = path, viewRead, "", docMod, false
	m.items, m.units, m.folds, m.compared = nil, nil, nil, comparison{}
	m.cur, m.top, m.from = 0, 0, 0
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
	m.src, m.doc, m.rev = src[:cut], mdparse.ParseFile(rev.Path, src[:cut]), &review.Review{Path: rev.Path}
	m.pictures = nil
	m.hash, m.hunks, m.compared, m.sections = "", nil, comparison{}, sections(m.doc)
	m.partial = true
	path := m.path
	m.readProgress()
	m.layout()
	m.from = float64(m.top)
	m.report()
	whole := m.newRenderer()
	whole.query = ""
	view, plain := m.view, m.t.plain
	m.jobs = append(m.jobs, func() after {
		doc := mdparse.ParseFile(path, src)
		whole.doc = doc
		units := whole.units()
		return func(m *model) cmd {
			if !m.partial || m.path != rev.Path {
				return nil
			}
			m.parsed, m.units = doc, units
			m.measured = measureKey{doc: doc, view: view, room: whole.room, wide: whole.wide, plain: plain}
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
		doc = mdparse.ParseFile(m.path, src)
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
	m.holdsSpareMemory = true
	m.loadPictures()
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
	m.hunks = review.Hunks(mdparse.Lines(before), m.doc.Lines)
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
