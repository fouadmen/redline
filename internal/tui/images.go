package tui

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"redline/internal/mdparse"
	"redline/internal/review"
)

const (
	askGraphics           = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"
	waitForGraphicsAnswer = 300 * time.Millisecond
	largestEnlargement    = 2
)

type pictureMode uint8

const (
	noPictures pictureMode = iota
	picturesOnceTerminalAgrees
	picturesByTerminal
	picturesAsMosaic
)

func terminalMayDrawImages() bool {
	program, term := os.Getenv("TERM_PROGRAM"), os.Getenv("TERM")
	return program == "rex" || program == "ghostty" || term == "xterm-kitty" || term == "xterm-ghostty"
}

func (m *model) preparePictures(t *terminal) {
	m.pictureMode = picturesAsMosaic
	if terminalMayDrawImages() {
		m.pictureMode = picturesOnceTerminalAgrees
	}
	m.measureCells(t)
}

func (m *model) askForGraphics() {
	if m.path == "" || m.pictureMode != picturesOnceTerminalAgrees {
		return
	}
	m.writeControl(askGraphics)
	m.jobs = append(m.jobs, func() after {
		time.Sleep(waitForGraphicsAnswer)
		return func(m *model) cmd {
			if m.pictureMode == picturesOnceTerminalAgrees {
				m.usePictures(picturesAsMosaic)
			}
			return nil
		}
	})
}

func (m *model) usePictures(mode pictureMode) {
	if (mode == picturesAsMosaic) != (m.pictureMode == picturesAsMosaic) {
		m.releaseAllPictures()
	}
	m.pictureMode = mode
	m.reflowSelection()
}

func (m *model) measureCells(t *terminal) {
	size, err := unix.IoctlGetWinsize(int(t.out.Fd()), unix.TIOCGWINSZ)
	var cell image.Point
	if err == nil && size.Col > 0 && size.Row > 0 {
		cell = image.Pt(int(size.Xpixel)/int(size.Col), int(size.Ypixel)/int(size.Row))
	}
	if cell != m.cell {
		m.cell = cell
		m.reflowSelection()
	}
}

type pictureRoom struct {
	cell       image.Point
	cols, rows int
}

func (m *model) pictureRoom() pictureRoom {
	hasDrawer := m.pictureMode != noPictures && (m.pictureMode != picturesAsMosaic || !m.t.plain)
	hasSpace := m.col+m.room <= m.w-2 && m.h > headRows+footRows+1
	hasPixels := m.cell.X > 0 && m.cell.Y > 0
	if m.path == "" || m.view != viewRead || !hasDrawer || !hasSpace || !hasPixels {
		return pictureRoom{}
	}
	return pictureRoom{m.cell, m.room, m.h - headRows - footRows - 1}
}

func (r pictureRoom) fit(natural image.Point, wantedWidth int) (size image.Point) {
	if r.rows == 0 || natural.X == 0 || natural.Y == 0 {
		return size
	}
	rowsPerCol := float64(natural.Y*r.cell.X) / float64(natural.X*r.cell.Y)
	if rowsPerCol > float64(r.rows) {
		return size
	}
	if wantedWidth == 0 {
		wantedWidth = natural.X
	}
	largest := int(math.Ceil(float64(largestEnlargement*wantedWidth) / float64(r.cell.X)))
	cols := max(min(r.cols, int(float64(r.rows)/rowsPerCol), largest), 1)
	return image.Pt(cols, max(int(math.Round(float64(cols)*rowsPerCol)), 1))
}

func pictureIn(b *mdparse.Block, refs *mdparse.Refs, folder string) (pictureSource, bool) {
	sp, ok := onlyImageIn(b, refs)
	if !ok {
		return pictureSource{}, false
	}
	target, local := review.Resolve("", sp.Src)
	if !local || !filepath.IsLocal(target.Path) {
		return pictureSource{}, false
	}
	return pictureSource{folder, target.Path, sp.Width}, true
}

func onlyImageIn(b *mdparse.Block, refs *mdparse.Refs) (mdparse.Span, bool) {
	isText := b.Kind == mdparse.KParagraph || b.Kind == mdparse.KListItem
	if !isText || !strings.Contains(b.Text, "![") && !strings.Contains(b.Text, "<img") {
		return mdparse.Span{}, false
	}
	var only mdparse.Span
	for _, sp := range mdparse.ParseInline(b.Text, refs) {
		isImage := sp.Style&mdparse.SImage != 0
		switch {
		case isImage && only.Src != "", !isImage && strings.TrimSpace(sp.Text) != "":
			return mdparse.Span{}, false
		case isImage:
			only = sp
		}
	}
	return only, only.Src != ""
}

func (p *placer) reservePicture(pg *page, it *item) {
	source, ok := pictureIn(it.block, p.r.book.Refs, p.folder)
	if !ok {
		return
	}
	pg.hasPictures = true
	if p.pictures.rows == 0 {
		return
	}
	it.picture = p.pictureFrom(source)
	it.picture.size = p.pictures.fit(it.picture.natural, source.wantedWidth)
	it.imageCols, it.imageRows = int16(it.picture.size.X), int16(it.picture.size.Y)
}

func (m *model) paintPicture(p *picture, frame, visible image.Rectangle) {
	if m.pictureMode != picturesAsMosaic {
		m.scr.pictures = append(m.scr.pictures, hungPicture{p, frame, visible})
		return
	}
	if p.shown == nil {
		return
	}
	lines := p.shown.mosaicLines(m.t, p.size)
	for y := visible.Min.Y; y < visible.Max.Y; y++ {
		m.scr.put(frame.Min.X, y, lines[y-frame.Min.Y], m.w-2)
	}
}
