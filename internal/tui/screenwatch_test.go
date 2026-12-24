package tui

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"image"
	imagecolor "image/color"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type sentPicture struct {
	size  image.Point
	bytes []byte
	depth int
}

type shownPiece struct{ cells, source image.Rectangle }

type pieceKey struct{ picture, number int }

type watchedTerminal struct {
	t              *testing.T
	cursor         image.Point
	unfinished     []byte
	chunks         strings.Builder
	receiving      image.Point
	receivingID    int
	receivingDepth int
	pictures       map[int]sentPicture
	pieces         map[pieceKey]shownPiece
	uploads, wipes int
	written        int
	nextUnnamed    int
	answers        []string
	refuses        bool
	mayScale       bool
}

func watch(t *testing.T, m *model) *watchedTerminal {
	w := &watchedTerminal{t: t, pictures: map[int]sentPicture{}, pieces: map[pieceKey]shownPiece{}, nextUnnamed: 1 << 20}
	m.out = w
	return w
}

var escapeSequence = regexp.MustCompile(`(?s)^\x1b(?:\[([0-9;?<> ]*)([@-~])|_G([^;\x1b]*)(?:;([^\x1b]*))?\x1b\\|\][^\x1b\x07]*(?:\x1b\\|\x07))`)

func (w *watchedTerminal) Write(p []byte) (int, error) {
	w.written += len(p)
	data := append(w.unfinished, p...)
	for {
		at := bytes.IndexByte(data, 0x1b)
		if at < 0 {
			w.unfinished = nil
			return len(p), nil
		}
		data = data[at:]
		m := escapeSequence.FindSubmatch(data)
		if m == nil {
			w.unfinished = bytes.Clone(data)
			return len(p), nil
		}
		data = data[len(m[0]):]
		switch {
		case string(m[2]) == "H":
			row, col, _ := strings.Cut(string(m[1]), ";")
			w.cursor.Y, _ = strconv.Atoi(row)
			w.cursor.X, _ = strconv.Atoi(col)
			w.cursor = w.cursor.Sub(image.Pt(1, 1))
		case string(m[2]) == "J":
			w.wipes++
			clear(w.pictures)
			clear(w.pieces)
		case m[3] != nil:
			w.graphics(string(m[3]), string(m[4]))
		}
	}
}

func (w *watchedTerminal) graphics(control, payload string) {
	keys := map[string]string{}
	for pair := range strings.SplitSeq(control, ",") {
		k, v, _ := strings.Cut(pair, "=")
		keys[k] = v
	}
	number := func(k string) int { n, _ := strconv.Atoi(keys[k]); return n }
	id := number("i")
	switch keys["a"] {
	case "q":
	case "t", "":
		if keys["a"] == "t" {
			w.receivingID, w.receiving, w.receivingDepth = id, image.Pt(number("s"), number("v")), number("f")/8
			w.chunks.Reset()
		}
		w.chunks.WriteString(payload)
		if keys["m"] != "1" {
			w.receive()
		}
	case "p":
		sent, known := w.pictures[id]
		if !known {
			w.answers = append(w.answers, "\x1b_Gi="+keys["i"]+",p="+keys["p"]+";ENOENT:image not found\x1b\\")
			if !w.refuses {
				w.t.Errorf("placed picture %d, which the terminal does not have", id)
			}
			return
		}
		source := image.Rect(number("x"), number("y"), sent.size.X, number("y")+number("h"))
		if keys["w"] != "" {
			source.Max.X = number("x") + number("w")
		}
		at := number("p")
		if at == 0 {
			w.nextUnnamed++
			at = w.nextUnnamed
		}
		w.pieces[pieceKey{id, at}] = shownPiece{image.Rectangle{Min: w.cursor, Max: w.cursor.Add(image.Pt(number("c"), number("r")))}, source}
	case "d":
		for key := range w.pieces {
			if key.picture == id && (number("p") == 0 || number("p") == key.number) {
				delete(w.pieces, key)
			}
		}
		if keys["d"] == "I" {
			delete(w.pictures, id)
		}
	}
}

func (w *watchedTerminal) receive() {
	packed, err := zlib.NewReader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(w.chunks.String())))
	if err != nil {
		w.t.Fatal(err)
	}
	pixels, err := io.ReadAll(packed)
	if err != nil {
		w.t.Fatal(err)
	}
	if want := w.receiving.X * w.receiving.Y * w.receivingDepth; len(pixels) != want {
		w.t.Fatalf("got %d bytes of pixels, not %d", len(pixels), want)
	}
	w.uploads++
	if !w.refuses {
		w.pictures[w.receivingID] = sentPicture{w.receiving, pixels, w.receivingDepth}
	}
}

func (w *watchedTerminal) pixelAt(cell image.Point, cellSize image.Point) (pixel [4]byte, ok bool) {
	for key, piece := range w.pieces {
		if !cell.In(piece.cells) {
			continue
		}
		sent, at := w.pictures[key.picture], cell.Sub(piece.cells.Min)
		x := piece.source.Min.X + (2*at.X+1)*piece.source.Dx()/(2*piece.cells.Dx())
		y := piece.source.Min.Y + at.Y*piece.source.Dy()/piece.cells.Dy()
		isExact := piece.source.Dy() == piece.cells.Dy()*cellSize.Y && piece.source.Dx() == piece.cells.Dx()*cellSize.X
		if !isExact && !w.mayScale {
			w.t.Errorf("the terminal has to scale %v into %v cells", piece.source, piece.cells.Size())
		}
		pixel[3] = 255
		copy(pixel[:], sent.bytes[(y*sent.size.X+x)*sent.depth:][:sent.depth])
		return pixel, true
	}
	return pixel, false
}

func (w *watchedTerminal) shows(cell image.Point) bool {
	for _, piece := range w.pieces {
		if cell.In(piece.cells) {
			return true
		}
	}
	return false
}

type reservedPicture struct {
	*picture
	frame image.Rectangle
}

func bodyOf(m *model) image.Rectangle { return image.Rect(0, headRows, m.w, headRows+m.bodyHeight()) }

func reservedPictures(m *model) (pictures []reservedPicture) {
	for i := range m.items {
		it := &m.items[i]
		if it.imageRows == 0 {
			continue
		}
		at := image.Pt(m.col+it.x+(m.room-int(it.imageCols))/2, headRows+it.off-m.shownTop())
		frame := image.Rectangle{Min: at, Max: at.Add(image.Pt(int(it.imageCols), int(it.imageRows)))}
		if !frame.Intersect(bodyOf(m)).Empty() {
			pictures = append(pictures, reservedPicture{it.picture, frame})
		}
	}
	return pictures
}

func (w *watchedTerminal) checkPictures(m *model, when string) (visible int) {
	w.t.Helper()
	inFrames := map[image.Point]bool{}
	for _, p := range reservedPictures(m) {
		visible++
		seen := p.frame.Intersect(bodyOf(m))
		for y := seen.Min.Y; y < seen.Max.Y; y++ {
			for x := seen.Min.X; x < seen.Max.X; x++ {
				cell := image.Pt(x, y)
				if inFrames[cell] = true; x%columnsPerCheck > 0 && x+1 < seen.Max.X && x > seen.Min.X {
					continue
				}
				isUnderPanel := false
				for _, cover := range m.scr.covers {
					isUnderPanel = isUnderPanel || cell.In(cover)
				}
				pixel, ok := w.pixelAt(cell, m.cell)
				if ok == isUnderPanel {
					w.t.Fatalf("%s: picture at %v, cell %v: shown %v, under a panel %v", when, p.frame, cell, ok, isUnderPanel)
				}
				if isMargin := pixel[3] == 0; ok && !isMargin {
					w.checkPart(p, y-p.frame.Min.Y, pixel, when)
				}
			}
		}
	}
	for key, piece := range w.pieces {
		for y := piece.cells.Min.Y; y < piece.cells.Max.Y; y++ {
			if !inFrames[image.Pt(piece.cells.Min.X, y)] {
				w.t.Fatalf("%s: a piece of picture %d is left at %v", when, key.picture, piece.cells)
			}
		}
	}
	return visible
}

func (w *watchedTerminal) checkPart(p reservedPicture, row int, pixel [4]byte, when string) {
	w.t.Helper()
	var number int
	if _, err := fmt.Sscanf(p.source.name, "p%d.png", &number); err != nil {
		w.t.Fatal(err)
	}
	if pixel[0] != redOf(number) {
		w.t.Fatalf("%s: %s shows another picture", when, p.source.name)
	}
	rows := p.frame.Dy()
	if off := int(pixel[1]) - row*mostGreen/rows; off < -mostGreen/rows-1 || off > mostGreen/rows+1 {
		w.t.Fatalf("%s: row %d of %s shows green %d, so the wrong part of it", when, row, p.source.name, pixel[1])
	}
}

const (
	mostGreen       = 250
	columnsPerCheck = 4
)

func redOf(number int) uint8 { return uint8(number*20 + 5) }

func numberedImage(number, width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetRGBA(x, y, imagecolor.RGBA{redOf(number), uint8(y * mostGreen / height), uint8(x ^ y), 255})
		}
	}
	return img
}
