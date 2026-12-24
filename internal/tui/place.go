package tui

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"

	"redline/internal/mdparse"
	"redline/internal/review"
)

type item struct {
	*unit
	above                *mdparse.Block
	comment              *review.Comment
	picture              *picture
	off                  int
	x                    int
	unitIndex            int32
	page                 int32
	imageCols, imageRows int16
	warningRows          int16
	gap                  int8
	changed              bool
	side                 bool
}

func (it *item) height() int { return it.rows + int(it.imageRows) + int(it.warningRows) }
func (it *item) bottom() int { return it.off + it.height() }

type geometry struct {
	w, bodyHeight, page, col, room, margin int
}

type placer struct {
	geometry
	r           *renderer
	view        viewMode
	folds       folds
	comments    []*review.Comment
	findings    []review.Finding
	hunks       []review.Hunk
	folder      string
	pictures    pictureRoom
	pictureFrom func(pictureSource) *picture
	lastPage    int
	lineCount   int
}

func (m *model) newPlacer() *placer {
	p := &placer{
		geometry: geometry{m.w, m.bodyHeight(), m.page, m.col, m.room, m.margin},
		r:        m.newRenderer(), view: m.view, folds: m.folds,
		folder: filepath.Dir(m.path), pictures: m.pictureRoom(), pictureFrom: m.pictureFinder(),
		lastPage: m.book.PageCount() - 1, lineCount: m.book.Lines.Len(),
	}
	for _, c := range m.rev.Comments {
		if !c.Resolved || !m.hideResolved {
			p.comments = append(p.comments, c)
		}
	}
	slices.SortStableFunc(p.comments, func(a, b *review.Comment) int { return cmp.Compare(a.End, b.End) })
	if !m.hideLint {
		p.findings = m.lint
	}
	if m.view != viewDiff {
		p.hunks = m.hunks
	}
	return p
}

func (p *placer) forBackground() *placer {
	quiet := *p.r
	quiet.links = nil
	copied := *p
	copied.r = &quiet
	copied.folds.changed = maps.Clone(p.folds.changed)
	quiet.folds = copied.folds
	copied.pictureFrom = pictureFinderInBackground()
	return &copied
}

func linesWithin[T any](all []T, first, last int, lineOf func(T) int) []T {
	from, _ := slices.BinarySearchFunc(all, first, func(v T, line int) int { return cmp.Compare(lineOf(v), line) })
	to, _ := slices.BinarySearchFunc(all, last+1, func(v T, line int) int { return cmp.Compare(lineOf(v), line) })
	return all[from:to]
}

func (p *placer) linesOwned(pg *page) (first, last int) {
	first, last = pg.first, pg.last
	const beyondEveryLine = 1 << 40
	if pg.index == 0 {
		first = 0
	}
	if pg.index == p.lastPage || p.view == viewDiff {
		last = beyondEveryLine
	}
	return first, last
}

func (p *placer) place(pg *page) {
	pg.items = slices.Grow(pg.items[:0], len(pg.units))
	visible := p.visibleUnits(pg)
	lastVisible := func(line int) int {
		i, _ := slices.BinarySearchFunc(pg.units, line+1, func(u unit, n int) int { return u.start - n })
		for i--; i > 0 && !visible[i]; {
			i--
		}
		return max(i, 0)
	}
	first, last := p.linesOwned(pg)
	comments := map[int][]*review.Comment{}
	for _, c := range linesWithin(p.comments, first, last, func(c *review.Comment) int { return c.End }) {
		at := lastVisible(c.End)
		comments[at] = append(comments[at], c)
	}
	pg.warnings, pg.hasPictures = nil, false
	for _, f := range linesWithin(p.findings, first, last, func(f review.Finding) int { return f.Line }) {
		if pg.warnings == nil {
			pg.warnings = map[int][]line{}
		}
		at := lastVisible(f.Line)
		warning := []span{{"⚠ " + f.Msg, style{fg: p.r.t.amber, attr: italic}}}
		pg.warnings[at] = append(pg.warnings[at], p.r.wrap(warning, p.room)...)
	}

	row, noteRow := 0, 0
	above := p.r.book.BlockAbove(pg.index)
	startsDocument := pg.index == 0
	for i := range pg.units {
		u := &pg.units[i]
		if !visible[i] {
			for _, c := range comments[i] {
				row, noteRow = p.placeComment(pg, c, &item{unit: u, unitIndex: int32(i), page: int32(pg.index), off: row}, row, noteRow)
			}
			continue
		}
		startsPage := len(pg.items) == 0
		pg.items = append(pg.items, item{unit: u, unitIndex: int32(i), page: int32(pg.index), above: above, warningRows: int16(len(pg.warnings[i]))})
		it := &pg.items[len(pg.items)-1]
		switch {
		case u.isUnchangedMark():
			it.gap = 1
		case u.block != nil && above != nil && above != u.block:
			it.gap = int8(gapBetween(above, u.block))
		}
		if above = u.block; startsDocument && startsPage {
			it.gap = 0
		}
		if u.block != nil && p.view == viewRead {
			p.reservePicture(pg, it)
		}
		if u.w > p.room || u.centered {
			it.x = (p.room - u.w) / 2
		}
		if u.w > p.room {
			it.x = max(min(it.x, p.w-3-u.w-p.col), p.page+3-p.col)
			row = max(row, noteRow-int(it.gap))
		}
		it.changed = p.isChanged(u)
		row += int(it.gap)
		it.off = row
		row += it.height()
		for _, c := range comments[i] {
			row, noteRow = p.placeComment(pg, c, it, row, noteRow)
		}
	}
	if pg.index != p.lastPage {
		noteRow++
	}
	pg.rows = max(row, noteRow-1)
}

func (u *unit) isUnchangedMark() bool {
	return u.block == nil && u.prepared != nil && u.prepared.words == "" && u.start > 1
}

func (p *placer) isChanged(u *unit) bool {
	at, _ := slices.BinarySearchFunc(p.hunks, u.start, func(h review.Hunk, line int) int { return cmp.Compare(max(h.Start, h.End), line) })
	return at < len(p.hunks) && p.hunks[at].Touches(u.start, u.end)
}

func (p *placer) placeComment(pg *page, c *review.Comment, beside *item, row, noteRow int) (nextRow, nextNoteRow int) {
	n := item{comment: c, unitIndex: beside.unitIndex, page: beside.page, unit: &unit{start: c.Start, end: c.End}}
	var lines []line
	if n.side = p.margin > 0 && beside.x+beside.w <= p.room; n.side {
		n.x, n.off = p.room+3, max(beside.off, noteRow)
		lines = p.r.drawComment(c, p.margin-2)
		noteRow = n.off + len(lines) + 1
	} else {
		n.x, n.off = 2, row
		lines = p.r.drawComment(c, min(p.room, 74)-4)
		row += len(lines)
	}
	n.rows, n.w, n.prepared = len(lines), widest(lines), &preparedLines{lines: lines}
	pg.items = append(pg.items, n)
	return row, noteRow
}

func (p *placer) visibleUnits(pg *page) []bool {
	visible := make([]bool, len(pg.units))
	foldedUnder := int8(0)
	if p.view == viewRead {
		foldedUnder = p.foldedLevelAt(pg.first)
	}
	for i := range pg.units {
		u := &pg.units[i]
		if u.block == nil {
			visible[i] = true
			continue
		}
		b := u.block
		isHeading := isSectionHeading(b)
		if isHeading && b.Level <= foldedUnder {
			foldedUnder = 0
		}
		visible[i] = foldedUnder == 0 && !p.isFolded(u, b)
		if isHeading && foldedUnder == 0 && p.folds.isHeadingClosed(b.Slug, b.Level) {
			foldedUnder = b.Level
		}
	}
	return visible
}

func isSectionHeading(b *mdparse.Block) bool { return b.Kind == mdparse.KHeading && len(b.Path) == 0 }

func (p *placer) foldedLevelAt(firstLine int) int8 {
	if !p.folds.anyHeadings() {
		return 0
	}
	folded, level := int8(0), int8(7)
	for i := p.r.book.SectionAt(firstLine - 1); i >= 0 && level > 1; i-- {
		s := &p.r.book.Sections[i]
		if s.IsIntro || s.Level >= level {
			continue
		}
		level = s.Level
		if p.folds.isHeadingClosed(p.r.book.SlugOf(i), level) {
			folded = level
		}
	}
	return folded
}

func (p *placer) isFolded(u *unit, b *mdparse.Block) bool {
	for i, c := range b.Path {
		isOwnTitle := b.Kind == mdparse.KOpen && i == len(b.Path)-1
		if c.Kind == mdparse.CFold && !isOwnTitle && p.folds.isClosed(c.Box.Slug, c.Box.Closed) {
			return true
		}
	}
	return b.Kind == mdparse.KModule && u.row == moduleBody && p.folds.isClosed(b.Slug, true)
}
