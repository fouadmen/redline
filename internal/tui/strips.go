package tui

import (
	"encoding/base64"
	"fmt"
	"image"
	"io"
	"slices"
	"strconv"
)

const (
	mostBytesSentPerFrame = 64 << 10
	bytesPerStrip         = 64 << 10
	rawBytesPerChunk      = 3072
)

type strip struct {
	id        int
	row, rows int
	pixels    image.Point
	hasAlpha  bool
	data      []byte
	isSent    bool
}

type drawing struct {
	made         version
	strips       []strip
	unsent       int
	bytes        int
	isIncomplete bool
	mosaic       *image.RGBA
	lines        []line
	linesFor     *theme
	linesSize    image.Point
}

func (d *drawing) has(id int) bool {
	return d != nil && slices.ContainsFunc(d.strips, func(s strip) bool { return s.id == id })
}

func (s *strip) send(out io.Writer) error {
	format := 24
	if s.hasAlpha {
		format = 32
	}
	command := fmt.Appendf(nil, "\x1b_Ga=t,f=%d,o=z,s=%d,v=%d,i=%d,q=2,", format, s.pixels.X, s.pixels.Y, s.id)
	for rest := s.data; ; {
		chunk := rest[:min(rawBytesPerChunk, len(rest))]
		if rest = rest[len(chunk):]; len(rest) == 0 {
			command = base64.StdEncoding.AppendEncode(append(command, "m=0;"...), chunk)
			command = append(command, "\x1b\\"...)
			break
		}
		command = base64.StdEncoding.AppendEncode(append(command, "m=1;"...), chunk)
		command = append(command, "\x1b\\\x1b_Gq=2,"...)
	}
	s.isSent, s.data = true, nil
	_, err := out.Write(command)
	return err
}

type hungPicture struct {
	*picture
	frame, visible image.Rectangle
}

type placement struct {
	id, number int
	cells      image.Rectangle
	source     image.Rectangle
}

func (s *screen) cover(x0, y0, x1, y1 int) {
	s.covers = append(s.covers, image.Rect(x0, y0, x1, y1))
}

func (s *screen) discard(d *drawing) {
	if d == nil {
		return
	}
	for i := range d.strips {
		if d.strips[i].isSent {
			s.discarded = append(s.discarded, d.strips[i].id)
		}
	}
}

func outside(area image.Rectangle, covers []image.Rectangle) []image.Rectangle {
	pieces := []image.Rectangle{area}
	for _, cover := range covers {
		var rest []image.Rectangle
		for _, piece := range pieces {
			rest = appendAround(rest, piece, piece.Intersect(cover))
		}
		pieces = rest
	}
	return pieces
}

func appendAround(pieces []image.Rectangle, all, hole image.Rectangle) []image.Rectangle {
	if hole.Empty() {
		return append(pieces, all)
	}
	above, below, left, right := all, all, hole, hole
	above.Max.Y, below.Min.Y = hole.Min.Y, hole.Max.Y
	left.Min.X, left.Max.X = all.Min.X, hole.Min.X
	right.Min.X, right.Max.X = hole.Max.X, all.Max.X
	for _, piece := range []image.Rectangle{above, below, left, right} {
		if !piece.Empty() {
			pieces = append(pieces, piece)
		}
	}
	return pieces
}

func (s *screen) placePictures() {
	s.placing = s.placing[:0]
	for _, h := range s.pictures {
		if h.shown == nil {
			continue
		}
		for _, area := range outside(h.visible, s.covers) {
			for i := range h.shown.strips {
				s.placeStrip(&h.shown.strips[i], h.shown.made.size, h.frame, area)
			}
		}
	}
}

func (s *screen) placeStrip(strip *strip, made image.Point, frame, area image.Rectangle) {
	rowOnScreen := func(row int) int { return frame.Min.Y + row*frame.Dy()/made.Y }
	whole := image.Rect(frame.Min.X, rowOnScreen(strip.row), frame.Max.X, rowOnScreen(strip.row+strip.rows))
	cells := whole.Intersect(area)
	if cells.Empty() || !strip.isSent {
		return
	}
	pixel := func(cell image.Point) image.Point {
		at := cell.Sub(whole.Min)
		return image.Pt(at.X*strip.pixels.X/whole.Dx(), at.Y*strip.pixels.Y/whole.Dy())
	}
	number := 1
	for _, other := range s.placing {
		if other.id == strip.id {
			number++
		}
	}
	s.placing = append(s.placing, placement{strip.id, number, cells, image.Rectangle{Min: pixel(cells.Min), Max: pixel(cells.Max)}})
}

func (s *screen) flushPictures(b []byte, fresh bool) []byte {
	s.placePictures()
	for _, p := range s.placing {
		if fresh || !slices.Contains(s.placed, p) {
			b = p.appendTo(b)
		}
	}
	for _, old := range s.placed {
		isStillPlaced := slices.ContainsFunc(s.placing, func(p placement) bool { return p.id == old.id && p.number == old.number })
		if !isStillPlaced {
			b = fmt.Appendf(b, "\x1b_Ga=d,d=i,i=%d,p=%d,q=2\x1b\\", old.id, old.number)
		}
	}
	for _, id := range s.discarded {
		b = append(strconv.AppendInt(append(b, "\x1b_Ga=d,d=I,q=2,i="...), int64(id), 10), "\x1b\\"...)
	}
	s.discarded = s.discarded[:0]
	s.placed, s.placing = s.placing, s.placed
	return b
}

func (p placement) appendTo(b []byte) []byte {
	return fmt.Appendf(b, "\x1b[%d;%dH\x1b_Ga=p,i=%d,p=%d,c=%d,r=%d,x=%d,y=%d,w=%d,h=%d,C=1,z=1,q=1\x1b\\",
		p.cells.Min.Y+1, p.cells.Min.X+1, p.id, p.number, p.cells.Dx(), p.cells.Dy(),
		p.source.Min.X, p.source.Min.Y, max(p.source.Dx(), 1), max(p.source.Dy(), 1))
}
