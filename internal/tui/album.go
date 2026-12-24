package tui

import (
	"cmp"
	"image"
	"os"
	"slices"

	"golang.org/x/sys/unix"
)

const (
	mostPictureBytesInTerminal  = 64 << 20
	mostMosaicBytes             = 4 << 20
	mostPicturesReadAtOnce      = 4
	mostPicturesMeasuredAtOnce  = 32
	mostPicturesKnownOffScreen  = 256
	mostTimesTerminalMayLoseOne = 3
	screensReadAhead            = 3
	firstPictureID              = 100
)

type pictureSource struct {
	folder, name string
	wantedWidth  int
}

type fileState struct{ modified, size int64 }

type picture struct {
	source         pictureSource
	file, changing fileState
	natural, size  image.Point
	isMeasured     bool
	isReading      bool
	asked          version
	shown          *drawing
	arriving       *drawing
	losses         int
	lastNeeded     int
	isVisible      bool
}

type version struct {
	size, cell image.Point
	file       fileState
}

type album struct {
	pictures   map[pictureSource]*picture
	unmeasured []*picture
	drawn      []*picture
	near       []nearPicture
	queue      []queuedStrip
	isSending  bool
	reading    int
	frame      int
	lastID     int
	budget     int
}

type nearPicture struct {
	*picture
	top, bottom int
	distance    int
}

type queuedStrip struct {
	picture  *picture
	drawing  *drawing
	strip    *strip
	distance int
}

func (s pictureSource) open() (*os.File, fileState, error) {
	root, err := os.OpenRoot(s.folder)
	if err != nil {
		return nil, fileState{}, err
	}
	defer func() { _ = root.Close() }()
	f, err := root.OpenFile(s.name, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, fileState{}, err
	}
	info, err := f.Stat()
	if err == nil && (!info.Mode().IsRegular() || info.Size() > largestImageFile) {
		err = os.ErrInvalid
	}
	if err != nil {
		_ = f.Close()
		return nil, fileState{}, err
	}
	return f, fileState{info.ModTime().UnixNano(), info.Size()}, nil
}

func (s pictureSource) fileState() fileState {
	f, state, err := s.open()
	if err == nil {
		_ = f.Close()
	}
	return state
}

func (s pictureSource) measure() (fileState, image.Point) {
	f, state, err := s.open()
	if err != nil {
		return state, image.Point{}
	}
	defer func() { _ = f.Close() }()
	return state, readPictureSize(f, isSVG(s.name))
}

func (p *picture) measure() {
	p.file, p.natural = p.source.measure()
	p.changing, p.isMeasured, p.losses = p.file, true, 0
}

func (m *model) pictureFinder() func(pictureSource) *picture {
	measuredNow := 0
	return func(source pictureSource) *picture {
		p := m.album.pictures[source]
		if p == nil {
			p = &picture{source: source}
			if m.album.pictures == nil {
				m.album.pictures = map[pictureSource]*picture{}
			}
			m.album.pictures[source] = p
			if measuredNow++; measuredNow <= mostPicturesMeasuredAtOnce {
				p.measure()
			} else {
				m.album.unmeasured = append(m.album.unmeasured, p)
			}
		}
		return p
	}
}

func pictureFinderInBackground() func(pictureSource) *picture {
	known := map[pictureSource]*picture{}
	return func(source pictureSource) *picture {
		if known[source] == nil {
			known[source] = &picture{source: source}
			known[source].measure()
		}
		return known[source]
	}
}

func (m *model) measureOtherPictures() {
	todo := m.album.unmeasured
	if m.album.unmeasured = nil; len(todo) == 0 {
		return
	}
	m.jobs = append(m.jobs, func() after {
		measured := make([]picture, len(todo))
		for i, p := range todo {
			measured[i].source = p.source
			measured[i].measure()
		}
		return func(m *model) cmd {
			for i, p := range todo {
				p.file, p.changing, p.natural, p.isMeasured = measured[i].file, measured[i].file, measured[i].natural, true
			}
			m.reflowSelection()
			return nil
		}
	})
}

func (m *model) forgetDistantPictures() {
	if len(m.album.pictures) <= mostPicturesKnownOffScreen {
		return
	}
	isPlaced := map[*picture]bool{}
	for i := range m.items {
		isPlaced[m.items[i].picture] = true
	}
	for source, p := range m.album.pictures {
		if !isPlaced[p] && !p.isReading && p.isMeasured && p.shown == nil && p.arriving == nil {
			delete(m.album.pictures, source)
		}
	}
}

func distanceFromView(top, bottom, height int) int {
	switch {
	case bottom <= 0:
		return 1 - bottom
	case top >= height:
		return 1 + top - height
	}
	return 0
}

func (m *model) tendPictures(top, height int) {
	a := &m.album
	a.near, a.queue = a.near[:0], a.queue[:0]
	if len(a.pictures) == 0 {
		return
	}
	a.frame++
	m.findNearPictures(top, height)
	left := m.pictureBudget()
	for _, n := range a.near {
		if n.size.X == 0 {
			continue
		}
		if n.lastNeeded != a.frame {
			n.isVisible = false
			left -= m.bytesNeededFor(n.picture)
		}
		isVisible := n.distance == 0
		if left < 0 && !isVisible {
			continue
		}
		n.lastNeeded, n.isVisible = a.frame, n.isVisible || isVisible
		m.readPicture(n.picture)
		a.queueStrips(n, height)
	}
	m.releaseUnneededPictures()
}

func (m *model) findNearPictures(top, height int) {
	start, _ := slices.BinarySearch(m.lowestThroughItem, int32(top-screensReadAhead*height-m.items[0].off))
	for i := start; i < len(m.items); i++ {
		it := &m.items[i]
		if it.off >= top+(1+screensReadAhead)*height && it.comment == nil {
			break
		}
		if it.picture == nil {
			continue
		}
		first := it.off - top
		last := first + max(int(it.imageRows), 1)
		m.album.near = append(m.album.near, nearPicture{it.picture, first, last, distanceFromView(first, last, height)})
	}
	slices.SortStableFunc(m.album.near, func(a, b nearPicture) int { return cmp.Compare(a.distance, b.distance) })
}

func (m *model) pictureBudget() int {
	switch {
	case m.pictureMode == picturesAsMosaic:
		return mostMosaicBytes
	case m.album.budget > 0:
		return m.album.budget
	}
	return mostPictureBytesInTerminal
}

func (m *model) bytesNeededFor(p *picture) int {
	if m.pictureMode == picturesAsMosaic {
		return p.size.X * p.size.Y * mosaicBytesPerCell
	}
	return p.size.X * p.size.Y * m.cell.X * m.cell.Y * bytesPerPixel
}

func (a *album) queueStrips(n nearPicture, height int) {
	for _, d := range []*drawing{n.shown, n.arriving} {
		if d == nil {
			continue
		}
		d.isIncomplete = false
		if d.unsent == 0 {
			continue
		}
		rows := n.bottom - n.top
		for i := range d.strips {
			s := &d.strips[i]
			if s.isSent {
				continue
			}
			top, bottom := n.top+s.row*rows/d.made.size.Y, n.top+(s.row+s.rows)*rows/d.made.size.Y
			a.queue = append(a.queue, queuedStrip{n.picture, d, s, distanceFromView(top, bottom, height)})
		}
	}
}

func (m *model) readPicture(p *picture) {
	wanted := version{p.size, m.cell, p.file}
	if p.isReading || p.asked == wanted || m.album.reading >= mostPicturesReadAtOnce {
		return
	}
	p.asked, p.isReading = wanted, true
	m.album.reading++
	request := pixelRequest{source: p.source, natural: p.natural, version: wanted, forMosaic: m.pictureMode == picturesAsMosaic}
	m.jobs = append(m.jobs, func() after {
		d := request.read()
		return func(m *model) cmd {
			m.receiveDrawing(p, d, request.forMosaic)
			return nil
		}
	})
}

func (m *model) receiveDrawing(p *picture, d *drawing, forMosaic bool) {
	m.album.reading--
	p.isReading = false
	switch {
	case forMosaic != (m.pictureMode == picturesAsMosaic):
		p.asked = version{}
	case d == nil && p.shown == nil:
		m.showAsWords(p)
	case d == nil:
	case forMosaic:
		p.shown = d
		m.album.addDrawn(p)
	default:
		for i := range d.strips {
			m.album.lastID++
			d.strips[i].id = firstPictureID + m.album.lastID
		}
		m.scr.discard(p.arriving)
		p.arriving = d
		m.album.addDrawn(p)
	}
}

func (a *album) addDrawn(p *picture) {
	if !slices.Contains(a.drawn, p) {
		a.drawn = append(a.drawn, p)
	}
}

func (m *model) showAsWords(p *picture) {
	p.natural = image.Point{}
	m.reflowSelection()
}

func (m *model) sendPictures() error {
	a := &m.album
	a.isSending = false
	if m.pictureMode != picturesByTerminal {
		return nil
	}
	slices.SortStableFunc(a.queue, func(a, b queuedStrip) int { return cmp.Compare(a.distance, b.distance) })
	sent := 0
	for _, q := range a.queue {
		if q.strip.isSent {
			continue
		}
		if sent >= mostBytesSentPerFrame {
			a.isSending = true
			q.drawing.isIncomplete = q.drawing.isIncomplete || q.distance == 0 || !q.picture.isVisible
			continue
		}
		sent += len(q.strip.data)
		if err := q.strip.send(m.out); err != nil {
			return err
		}
		q.drawing.unsent--
	}
	for _, n := range a.near {
		if n.arriving != nil && !n.arriving.isIncomplete && n.lastNeeded == a.frame {
			m.scr.discard(n.shown)
			n.shown, n.arriving = n.arriving, nil
		}
	}
	return nil
}

func (p *picture) bytes() int {
	total := 0
	for _, d := range []*drawing{p.shown, p.arriving} {
		if d != nil {
			total += d.bytes
		}
	}
	return total
}

func (a *album) bytes() int {
	total := 0
	for _, p := range a.drawn {
		total += p.bytes()
	}
	return total
}

func (m *model) releaseUnneededPictures() {
	a := &m.album
	for held := a.bytes(); held > m.pictureBudget(); {
		oldest := slices.MinFunc(a.drawn, func(a, b *picture) int { return cmp.Compare(a.lastNeeded, b.lastNeeded) })
		if oldest.lastNeeded == a.frame {
			return
		}
		held -= oldest.bytes()
		m.releasePicture(oldest)
	}
}

func (m *model) releasePicture(p *picture) {
	m.scr.discard(p.shown)
	m.scr.discard(p.arriving)
	p.forgetDrawings()
	m.album.drawn = slices.DeleteFunc(m.album.drawn, func(o *picture) bool { return o == p })
}

func (p *picture) forgetDrawings() { p.shown, p.arriving, p.asked = nil, nil, version{} }

func (m *model) releaseAllPictures() {
	for len(m.album.drawn) > 0 {
		m.releasePicture(m.album.drawn[0])
	}
}

func (m *model) terminalForgotPictures() {
	for _, p := range m.album.drawn {
		p.forgetDrawings()
	}
	m.album.drawn = nil
	m.scr.placed, m.scr.discarded = nil, nil
}

func (m *model) terminalLost(id int) {
	for _, p := range m.album.drawn {
		if !p.shown.has(id) {
			continue
		}
		m.album.budget = max(m.album.bytes()*3/4, 1)
		m.releasePicture(p)
		if p.losses++; p.losses >= mostTimesTerminalMayLoseOne {
			m.showAsWords(p)
		}
		return
	}
}

func (m *model) refreshPictures() {
	needsLayout := false
	for _, n := range m.album.near {
		p := n.picture
		now := p.source.fileState()
		switch {
		case !p.isMeasured || now == p.file:
			p.changing = p.file
		case now != p.changing:
			p.changing = now
		default:
			before := p.natural
			p.measure()
			needsLayout = needsLayout || p.natural != before
		}
	}
	if needsLayout {
		m.reflowSelection()
	}
}
