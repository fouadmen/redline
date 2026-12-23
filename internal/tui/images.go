package tui

import (
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"redline/internal/mdparse"
	"redline/internal/review"
)

const (
	askGraphics           = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"
	waitForGraphicsAnswer = 300 * time.Millisecond
	mostSpareImagesReady  = 4
	largestEnlargement    = 2
)

type pictureMode uint8

const (
	noPictures pictureMode = iota
	picturesAsMosaic
	picturesByTerminal
)

type pictureState uint8

const (
	unread pictureState = iota
	reading
	ready
	unreadable
)

type picture struct {
	id            int
	path          string
	width, height int
	wantedWidth   int
	cols, rows    int
	state         pictureState
	pixels        pictureData
	mosaic        []line
	mosaicTheme   *theme
}

type placement struct {
	pic                            *picture
	x, y, cols, rows, skip, height int
}

func terminalMayDrawImages() bool {
	program, term := os.Getenv("TERM_PROGRAM"), os.Getenv("TERM")
	return program == "rex" || program == "ghostty" || term == "xterm-kitty" || term == "xterm-ghostty"
}

func (m *model) startPictures(t *terminal) {
	m.measureCells(t)
	if !terminalMayDrawImages() {
		m.usePictures(picturesAsMosaic)
		return
	}
	m.writeControl(askGraphics)
	m.jobs = append(m.jobs, func() after {
		time.Sleep(waitForGraphicsAnswer)
		return func(m *model) cmd {
			if m.pictureMode == noPictures {
				m.usePictures(picturesAsMosaic)
			}
			return nil
		}
	})
}

func (m *model) usePictures(mode pictureMode) {
	m.pictureMode = mode
	m.pictures, m.readyPictures = nil, nil
	m.reflowSelection()
}

func (m *model) measureCells(t *terminal) {
	size, err := unix.IoctlGetWinsize(int(t.out.Fd()), unix.TIOCGWINSZ)
	cellWidth, ratio := 0.0, 0.0
	if err == nil && size.Xpixel > 0 && size.Ypixel > 0 && size.Col > 0 && size.Row > 0 {
		cellWidth = float64(size.Xpixel) / float64(size.Col)
		ratio = cellWidth / (float64(size.Ypixel) / float64(size.Row))
	}
	if ratio != m.cellRatio || cellWidth != m.cellWidth {
		m.cellRatio, m.cellWidth = ratio, cellWidth
		m.reflowSelection()
	}
}

func (m *model) findPicturesInPages() {
	mayHaveImages := strings.Contains(m.src, "![") || strings.Contains(m.src, "<img")
	if m.pictureMode == noPictures || m.path == "" || m.view != viewRead || !mayHaveImages {
		return
	}
	if m.pictures == nil {
		m.pictures, m.picturesSearched = map[int]*picture{}, map[int]bool{}
	}
	for _, pg := range m.pages {
		if !m.picturesSearched[pg.index] {
			m.picturesSearched[pg.index] = true
			m.findPicturesIn(pg)
		}
	}
}

func (m *model) findPicturesIn(pg *page) {
	book, folder, blocks := m.book, filepath.Dir(m.path), pg.blocks
	m.jobs = append(m.jobs, func() after {
		found := findPictures(blocks, book.Refs, folder)
		return func(m *model) cmd {
			if m.book == book && len(found) > 0 {
				maps.Copy(m.pictures, found)
				m.reflowSelection()
			}
			return nil
		}
	})
}

func findPictures(blocks []mdparse.Block, refs *mdparse.Refs, folder string) map[int]*picture {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()
	pictures := map[int]*picture{}
	for i := range blocks {
		image, ok := onlyImageIn(&blocks[i], refs)
		if !ok {
			continue
		}
		target, local := review.Resolve("", image.Src)
		if !local || !filepath.IsLocal(target.Path) {
			continue
		}
		if width, height, ok := readPictureSize(root, target.Path); ok {
			line := blocks[i].Start
			pictures[line] = &picture{id: line, path: filepath.Join(folder, target.Path), width: width, height: height, wantedWidth: image.Width}
		}
	}
	return pictures
}

func onlyImageIn(b *mdparse.Block, refs *mdparse.Refs) (mdparse.Span, bool) {
	isText := b.Kind == mdparse.KParagraph || b.Kind == mdparse.KListItem
	if !isText || !strings.Contains(b.Text, "![") && !strings.Contains(b.Text, "<img") {
		return mdparse.Span{}, false
	}
	var image mdparse.Span
	for _, sp := range mdparse.ParseInline(b.Text, refs) {
		isImage := sp.Style&mdparse.SImage != 0
		switch {
		case isImage && image.Src != "", !isImage && strings.TrimSpace(sp.Text) != "":
			return mdparse.Span{}, false
		case isImage:
			image = sp
		}
	}
	return image, image.Src != ""
}

func (m *model) pictureOf(b *mdparse.Block) *picture {
	p := m.pictures[b.Start]
	hasRoom := m.cellRatio > 0 && m.col+m.room <= m.w-2 && m.bodyHeight() > 1
	canShow := m.pictureMode == picturesByTerminal || !m.t.plain
	if p == nil || !hasRoom || !canShow {
		return nil
	}
	return p
}

func (m *model) reservePicture(b *mdparse.Block, it *item) {
	p := m.pictureOf(b)
	if p == nil {
		return
	}
	aspect := m.cellRatio * float64(p.height) / float64(p.width)
	highest := float64(m.bodyHeight() - 1)
	if aspect > highest {
		return
	}
	natural := p.width
	if p.wantedWidth > 0 {
		natural = p.wantedWidth
	}
	cols := min(m.room, int(highest/aspect), int(math.Ceil(largestEnlargement*float64(natural)/m.cellWidth)))
	cols = max(cols, 1)
	rows := max(int(math.Round(float64(cols)*aspect)), 1)
	if p.cols != cols || p.rows != rows {
		p.cols, p.rows = cols, rows
		p.forget()
	}
	it.imageCols, it.imageRows = int16(cols), int16(rows)
}

func (p *picture) forget() {
	if p.state == ready {
		p.state = unread
	}
	p.pixels, p.mosaic = pictureData{}, nil
}

func (m *model) paintPicture(p *picture, x, y, from, to int) {
	switch p.state {
	case unread:
		m.readPixels(p)
		return
	case reading, unreadable:
		return
	}
	m.keepReady(p)
	if m.pictureMode == picturesAsMosaic {
		lines := p.mosaicLines(m.t)
		for row := from; row < to; row++ {
			m.scr.put(x, row, lines[row-y], m.w-2)
		}
		return
	}
	skip := (from - y) * p.pixels.height / p.rows
	height := max(1, (to-y)*p.pixels.height/p.rows-skip)
	m.scr.pictures = append(m.scr.pictures, placement{p, x, from, p.cols, to - from, skip, height})
}

func (m *model) readPixels(p *picture) {
	p.state = reading
	request := pixelRequest{path: p.path, id: p.id, width: int(float64(p.cols) * m.cellWidth), height: int(float64(p.rows) * m.cellWidth / m.cellRatio)}
	if m.pictureMode == picturesAsMosaic {
		request.width, request.height, request.forMosaic = p.cols, p.rows*2, true
	}
	cols, rows := p.cols, p.rows
	m.jobs = append(m.jobs, func() after {
		data, ok := request.read()
		return func(m *model) cmd {
			switch {
			case p.cols != cols || p.rows != rows:
				p.state = unread
			case !ok:
				p.state = unreadable
			default:
				p.state, p.pixels = ready, data
			}
			return nil
		}
	})
}

func (m *model) keepReady(p *picture) {
	m.readyPictures = append(slices.DeleteFunc(m.readyPictures, func(o *picture) bool { return o == p }), p)
	for len(m.readyPictures) > mostSpareImagesReady+len(m.scr.pictures)+1 {
		m.readyPictures[0].forget()
		m.readyPictures = m.readyPictures[1:]
	}
}

func (s *screen) flushPictures(b []byte, fresh bool) []byte {
	if !fresh && slices.Equal(s.pictures, s.previous) {
		return b
	}
	shows := func(all []placement, p *picture) bool {
		return slices.ContainsFunc(all, func(o placement) bool { return o.pic == p })
	}
	for _, old := range s.previous {
		action := "I"
		if shows(s.pictures, old.pic) {
			action = "i"
		}
		b = fmt.Appendf(b, "\x1b_Ga=d,d=%s,i=%d,q=2\x1b\\", action, old.pic.id)
	}
	for _, p := range s.pictures {
		if fresh || !shows(s.previous, p.pic) {
			b = append(b, p.pic.pixels.upload...)
		}
		b = fmt.Appendf(b, "\x1b[%d;%dH\x1b_Ga=p,i=%d,c=%d,r=%d,y=%d,h=%d,C=1,z=1,q=2\x1b\\", p.y+1, p.x+1, p.pic.id, p.cols, p.rows, p.skip, p.height)
	}
	s.previous = append(s.previous[:0], s.pictures...)
	return b
}

func canConvertSVG() bool {
	_, err := exec.LookPath("rsvg-convert")
	return err == nil
}
