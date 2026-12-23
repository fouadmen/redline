package tui

import (
	"slices"

	"redline/internal/mdparse"
)

const (
	linesInLongListing         = 1024
	linesPerPart               = 128
	mostPartsKept              = 8
	mostPartsReadWhilePainting = 16
)

type longListing struct {
	listing
	card       card
	partStarts []int
	partStates []highlightState
	drawnParts map[int][]line
	drawnTheme *theme
	drawnQuery string
	readingAll bool
}

func (r *renderer) newLongListing(b *mdparse.Block, room innerRoom) *longListing {
	l := &longListing{listing: readListing(b)}
	l.card = r.sizeOfEach(&l.listing, room, func(index, row int) {
		if index%linesPerPart == 0 {
			l.partStarts = append(l.partStarts, row)
		}
	})
	l.partStates = []highlightState{highlightStart(l.lines, l.lang)}
	return l
}

func (l *longListing) linesOfPart(part int) []string {
	return l.lines[part*linesPerPart : min((part+1)*linesPerPart, len(l.lines))]
}

func (l *longListing) readStatesUpTo(part int, t *theme) {
	for len(l.partStates) <= part {
		state := l.partStates[len(l.partStates)-1]
		state.lines(l.linesOfPart(len(l.partStates)-1), t)
		l.partStates = append(l.partStates, state)
	}
}

func (m *model) lineOfListing(it *item, row int) line {
	b := &m.doc.Blocks[it.block]
	r := m.newRenderer()
	return behind(r.prefix(b, row == 0), r.prefix(b, false), []line{m.rowOfCard(it.long, r, row)})[0]
}

func (m *model) rowOfCard(l *longListing, r *renderer, row int) line {
	top := r.cardTop(&l.listing, l.card.w)
	if row < len(top) {
		return top[row]
	}
	row -= len(top)
	part, startsPart := slices.BinarySearch(l.partStarts, row)
	if !startsPart {
		part--
	}
	lines := m.drawnPart(l, r, part)
	if inPart := row - l.partStarts[part]; inPart < len(lines) {
		return lines[inPart]
	}
	return r.cardBottom(l.card.w)[0]
}

func (m *model) drawnPart(l *longListing, r *renderer, part int) []line {
	if l.drawnTheme != r.t || l.drawnQuery != r.query || len(l.drawnParts) >= mostPartsKept {
		l.drawnParts, l.drawnTheme, l.drawnQuery = map[int][]line{}, r.t, r.query
	}
	if lines, ok := l.drawnParts[part]; ok {
		return lines
	}
	code := l.linesOfPart(part)
	state := highlightStart(code, l.lang)
	if part-len(l.partStates) < mostPartsReadWhilePainting {
		l.readStatesUpTo(part, r.t)
		state = l.partStates[part]
	} else {
		m.readAllStates(l)
	}
	lines := r.drawCodeLines(&l.listing, l.card, state.lines(code, r.t), part*linesPerPart)
	l.drawnParts[part] = lines
	return lines
}

func (m *model) readAllStates(l *longListing) {
	if l.readingAll {
		return
	}
	l.readingAll = true
	background := &longListing{listing: l.listing, partStates: slices.Clone(l.partStates)}
	theme, lastPart := m.t, len(l.partStarts)-1
	m.jobs = append(m.jobs, func() after {
		background.readStatesUpTo(lastPart, theme)
		return func(*model) cmd {
			l.partStates, l.drawnParts = background.partStates, nil
			l.drawnTheme = nil
			return nil
		}
	})
}
