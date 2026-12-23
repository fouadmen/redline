package tui

import (
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"redline/internal/mdparse"
)

type unit struct {
	start, end int
	block      int
	row        int
	rows       int
	w          int
	capital    bool
	drawing    bool
	art        bool
	centered   bool
	table      *tableShape
	long       *longListing
	prepared   *preparedLines
}

type preparedLines struct {
	lines []line
	words string
}

const (
	noBlock    = -1
	moduleBody = 1
)

type measureKey struct {
	doc           *mdparse.Doc
	view          viewMode
	room, wide    int
	plain         bool
	opensModules  bool
	asTextInstead map[int]bool
}

func (k measureKey) equal(o measureKey) bool {
	return k.doc == o.doc && k.view == o.view && k.room == o.room && k.wide == o.wide && k.plain == o.plain &&
		k.opensModules == o.opensModules && maps.Equal(k.asTextInstead, o.asTextInstead)
}

const blocksPerChunk = 256

func (r *renderer) units() []unit {
	quiet := *r
	quiet.links, quiet.query = nil, ""
	blocks := len(r.doc.Blocks)
	chunks := make([][]unit, (blocks+blocksPerChunk-1)/blocksPerChunk)
	capital := r.capital()
	measureChunk := func(chunk int) {
		from, to := chunk*blocksPerChunk, min((chunk+1)*blocksPerChunk, blocks)
		units := make([]unit, 0, to-from)
		for i := from; i < to; i++ {
			units = quiet.measure(units, i, i == capital)
		}
		chunks[chunk] = units
	}
	inParallel(len(chunks), measureChunk)
	return slices.Concat(chunks...)
}

func inParallel(jobs int, do func(int)) {
	workers := min(runtime.GOMAXPROCS(0), jobs)
	if workers < 2 {
		for i := range jobs {
			do(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < jobs; i = int(next.Add(1)) - 1 {
				do(i)
			}
		})
	}
	wg.Wait()
}

func (r *renderer) measure(units []unit, index int, capital bool) []unit {
	b := &r.doc.Blocks[index]
	u := unit{start: b.Start, end: b.End, block: index, capital: capital}
	if b.Kind == mdparse.KHidden {
		return units
	}
	if table := r.tableOf(b); table != nil {
		return r.measureTable(units, u, table)
	}
	room := r.roomInside(b)
	if b.Kind == mdparse.KModule {
		body := u
		u.rows, u.w = 1, r.room
		card := r.cardSize(b, room)
		body.row, body.rows, body.w = moduleBody, card.rows, card.w+room.indent
		return append(units, u, body)
	}
	switch look := r.lookOf(b); {
	case look == lookDrawing:
		lines, drawing := r.drawDrawing(b, room.wide)
		u.rows, u.w = len(lines), widest(lines)+room.indent
		u.drawing, u.art = drawing, drawing && !isMermaid(b)
		u.centered = drawing && room.indent == 0 && !u.art && hasBoxes(lines)
	case look == lookFormula:
		lines := r.drawFormula(b, room)
		u.rows, u.w = len(lines), max(widest(lines), room.prose)+room.indent
	case look == lookCode && len(b.Code) > linesInLongListing:
		u.long = r.newLongListing(b, room)
		u.rows, u.w = u.long.card.rows, u.long.card.w+room.indent
	case look == lookCode:
		card := r.cardSize(b, room)
		u.rows, u.w = card.rows, card.w+room.indent
	case capital || b.Kind == mdparse.KContents:
		u.rows, u.w = len(r.drawBlock(b, capital)), r.room
	case b.Kind == mdparse.KRule:
		u.rows, u.w = 1, r.room
	default:
		text, _ := joinSpans(r.flowingSpans(b))
		u.rows, u.w = countRows(text, fixed(room.prose)), r.room
		if hasRuleBelow(b) {
			u.rows++
		}
	}
	return append(units, u)
}

func widest(lines []line) int {
	w := 0
	for _, l := range lines {
		w = max(w, l.w)
	}
	return w
}

func (r *renderer) capital() int {
	const linesOfText = 2.5
	if r.t.plain || r.room < 50 {
		return noBlock
	}
	for i := range r.doc.Blocks {
		b := &r.doc.Blocks[i]
		if b.Kind != mdparse.KParagraph || len(b.Path) > 0 || float64(len(b.Text)) < float64(r.room)*linesOfText {
			continue
		}
		if letter(b.Text[0]) && !b.Center {
			return i
		}
		return noBlock
	}
	return noBlock
}

func (r *renderer) drawingsWithQuery() map[int]bool {
	if r.query == "" {
		return nil
	}
	var found map[int]bool
	for i := range r.doc.Blocks {
		if b := &r.doc.Blocks[i]; (isDrawing(b) || isFormula(b)) && strings.Contains(strings.ToLower(strings.Join(b.Code, "\n")), r.query) {
			if found == nil {
				found = map[int]bool{}
			}
			found[i] = true
		}
	}
	return found
}
