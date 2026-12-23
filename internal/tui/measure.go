package tui

import (
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"unsafe"

	"redline/internal/mdparse"
)

type unit struct {
	start, end int
	block      *mdparse.Block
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

const moduleBody = 1

func (r *renderer) unitsOf(reused []unit, blocks []mdparse.Block, startsDocument bool) []unit {
	quiet := *r
	quiet.links = nil
	units := slices.Grow(reused[:0], len(blocks))
	var initial *mdparse.Block
	if startsDocument {
		initial = r.blockWithInitial(blocks)
	}
	for i := range blocks {
		units = quiet.measure(units, &blocks[i], &blocks[i] == initial)
	}
	return units
}

func inParallel(jobs int, do func(int)) { inParallelWith(runtime.GOMAXPROCS(0), jobs, do) }

func inParallelWith(workers, jobs int, do func(int)) {
	workers = min(workers, jobs)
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

func (r *renderer) measure(units []unit, b *mdparse.Block, capital bool) []unit {
	u := unit{start: b.Start, end: b.End, block: b, capital: capital}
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
	case capital:
		u.rows, u.w = len(r.drawBlock(b, capital)), r.room
	case b.Kind == mdparse.KContents:
		u.rows, u.w = max(r.headingCount(), 1), r.room
	case b.Kind == mdparse.KRule:
		u.rows, u.w = 1, r.room
	case look == lookText:
		u.rows, u.w = r.countTextRows(b.Text, room.prose), r.room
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

func (r *renderer) blockWithInitial(blocks []mdparse.Block) *mdparse.Block {
	const linesOfText = 2.5
	if r.t.plain || r.room < 50 {
		return nil
	}
	for i := range blocks {
		b := &blocks[i]
		if b.Kind != mdparse.KParagraph || len(b.Path) > 0 || float64(len(b.Text)) < float64(r.room)*linesOfText {
			continue
		}
		if letter(b.Text[0]) && !b.Center {
			return b
		}
		return nil
	}
	return nil
}

type textScratch struct {
	spans []mdparse.Span
	text  []byte
}

var textScratches = sync.Pool{New: func() any { return &textScratch{} }}

func (r *renderer) countTextRows(source string, room int) int {
	scratch := textScratches.Get().(*textScratch)
	defer func() {
		clear(scratch.spans[:cap(scratch.spans)])
		textScratches.Put(scratch)
	}()
	scratch.spans, scratch.text = mdparse.AppendInline(scratch.spans[:0], source, r.book.Refs), scratch.text[:0]
	hasText := hasVisibleSpan(scratch.spans)
	for _, sp := range scratch.spans {
		if !isDecoration(sp) || !hasText {
			scratch.text = append(scratch.text, clean(r.inlineSpan(sp, style{}).text)...)
		}
	}
	return countRows(unsafe.String(unsafe.SliceData(scratch.text), len(scratch.text)), fixed(room))
}
