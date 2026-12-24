package tui

import (
	"bytes"
	"compress/zlib"
	ctxpkg "context"
	"image"
	imagecolor "image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"
)

const (
	largestImageFile   = 8 << 20
	mostPixels         = 40_000_000
	longestConversion  = 3 * time.Second
	mostSamples        = 8
	mosaicDetail       = 6
	bytesPerPixel      = 4
	mosaicBytesPerCell = int(unsafe.Sizeof(span{})) + 2*bytesPerPixel
)

type pixelRequest struct {
	version
	source    pictureSource
	natural   image.Point
	forMosaic bool
}

func isSVG(name string) bool { return strings.EqualFold(filepath.Ext(name), ".svg") }

func readPictureSize(f io.Reader, isVector bool) image.Point {
	if isVector {
		return readSVGSize(f)
	}
	config, _, err := image.DecodeConfig(f)
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > mostPixels/config.Height {
		return image.Point{}
	}
	return image.Pt(config.Width, config.Height)
}

var (
	svgTag     = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`(?s)<svg\b[^>]*>`) })
	svgWidth   = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`\swidth\s*=\s*["']([\d.]+)(?:px)?["']`) })
	svgHeight  = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`\sheight\s*=\s*["']([\d.]+)(?:px)?["']`) })
	svgViewBox = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`\sviewBox\s*=\s*["'][-\d.]+[ ,]+[-\d.]+[ ,]+([\d.]+)[ ,]+([\d.]+)["']`)
	})
	canConvertSVG = sync.OnceValue(func() bool {
		_, err := exec.LookPath("rsvg-convert")
		return err == nil
	})
)

func readSVGSize(f io.Reader) (size image.Point) {
	const headLength = 8 << 10
	head, err := io.ReadAll(io.LimitReader(f, headLength))
	if err != nil || !canConvertSVG() {
		return size
	}
	tag := svgTag().FindString(string(head))
	number := func(m []string, group int) int {
		if m == nil {
			return 0
		}
		n, _ := strconv.ParseFloat(m[group], 64)
		return int(n + 0.5)
	}
	size = image.Pt(number(svgWidth().FindStringSubmatch(tag), 1), number(svgHeight().FindStringSubmatch(tag), 1))
	if box := svgViewBox().FindStringSubmatch(tag); size.X == 0 || size.Y == 0 {
		size = image.Pt(number(box, 1), number(box, 2))
	}
	if size.X <= 0 || size.Y <= 0 {
		return image.Point{}
	}
	return size
}

type canvas struct {
	pixels image.Point
	inside image.Rectangle
}

func (q pixelRequest) canvas() canvas {
	detail := q.cell
	if q.forMosaic {
		detail = image.Pt(1, 2)
	}
	room := image.Pt(q.size.X*q.cell.X, q.size.Y*q.cell.Y)
	scale := min(float64(room.X)/float64(q.natural.X), float64(room.Y)/float64(q.natural.Y))
	pixels := image.Pt(q.size.X*detail.X, q.size.Y*detail.Y)
	part := func(natural, room, pixels int) int {
		return min(max(int(math.Round(float64(natural)*scale*float64(pixels)/float64(room))), 1), pixels)
	}
	size := image.Pt(part(q.natural.X, room.X, pixels.X), part(q.natural.Y, room.Y, pixels.Y))
	corner := pixels.Sub(size).Div(2)
	return canvas{pixels, image.Rectangle{Min: corner, Max: corner.Add(size)}}
}

var oneInMemory sync.Mutex

func (q pixelRequest) read() *drawing {
	f, _, err := q.source.open()
	if err != nil {
		return nil
	}
	data, err := io.ReadAll(f)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return nil
	}
	canvas := q.canvas()
	if isSVG(q.source.name) {
		if data, err = q.convertSVG(data, canvas.inside.Size()); err != nil {
			return nil
		}
	}
	oneInMemory.Lock()
	defer oneInMemory.Unlock()
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	sampled := newSampler(decoded, canvas)
	if q.forMosaic {
		return &drawing{made: q.version, mosaic: sampled.whole(), bytes: q.size.X * q.size.Y * mosaicBytesPerCell}
	}
	d := &drawing{made: q.version, bytes: canvas.pixels.X * canvas.pixels.Y * bytesPerPixel}
	d.cutIntoStrips(sampled, q.cell.Y)
	return d
}

func (q pixelRequest) convertSVG(source []byte, size image.Point) ([]byte, error) {
	ctx, cancel := ctxpkg.WithTimeout(ctxpkg.Background(), longestConversion)
	defer cancel()
	if q.forMosaic {
		size = size.Mul(mosaicDetail)
	}
	convert := exec.CommandContext(ctx, "rsvg-convert", "-w", strconv.Itoa(size.X), "-h", strconv.Itoa(size.Y))
	convert.Stdin = bytes.NewReader(source)
	return convert.Output()
}

func (d *drawing) cutIntoStrips(from *sampler, pixelsPerRow int) {
	width, rows := from.pixels.X, from.pixels.Y/pixelsPerRow
	channels := 3
	if from.hasAlpha {
		channels = 4
	}
	scanline := make([]byte, width*channels)
	var packed bytes.Buffer
	packer, _ := zlib.NewWriterLevel(&packed, zlib.BestSpeed)
	first := 0
	for row := range rows {
		for y := row * pixelsPerRow; y < (row+1)*pixelsPerRow; y++ {
			for x := range width {
				c := from.at(x, y)
				at := scanline[x*channels:]
				at[0], at[1], at[2] = c.R, c.G, c.B
				if from.hasAlpha {
					at[3] = c.A
				}
			}
			_, _ = packer.Write(scanline)
		}
		_ = packer.Flush()
		if packed.Len() < bytesPerStrip && row+1 < rows {
			continue
		}
		_ = packer.Close()
		d.strips = append(d.strips, strip{
			row: first, rows: row + 1 - first, hasAlpha: from.hasAlpha,
			pixels: image.Pt(width, (row+1-first)*pixelsPerRow), data: bytes.Clone(packed.Bytes()),
		})
		first = row + 1
		packed.Reset()
		packer.Reset(&packed)
	}
	d.unsent = len(d.strips)
}

type tap struct {
	at     int
	weight uint64
}

type sampler struct {
	canvas
	source   image.RGBA64Image
	corner   image.Point
	across   [][]tap
	down     [][]tap
	hasAlpha bool
}

func newSampler(source image.Image, c canvas) *sampler {
	direct, ok := source.(image.RGBA64Image)
	if !ok {
		copied := image.NewRGBA(source.Bounds())
		draw.Draw(copied, copied.Bounds(), source, source.Bounds().Min, draw.Src)
		direct = copied
	}
	solid, canTell := source.(interface{ Opaque() bool })
	fillsCanvas := c.inside.Size() == c.pixels
	size := source.Bounds().Size()
	return &sampler{
		canvas: c, source: direct, corner: source.Bounds().Min,
		across: tapsFor(size.X, c.inside.Dx()), down: tapsFor(size.Y, c.inside.Dy()),
		hasAlpha: !fillsCanvas || !canTell || !solid.Opaque(),
	}
}

const fullWeight = 1 << 12

func tapsFor(from, to int) [][]tap {
	all := make([][]tap, to)
	for i := range all {
		if from > to {
			samples := min((from+to-1)/to, mostSamples)
			for k := range samples {
				share := uint64(fullWeight*(k+1)/samples - fullWeight*k/samples)
				all[i] = append(all[i], tap{(i*samples + k) * from / (to * samples), share})
			}
			continue
		}
		center := max((float64(i)+0.5)*float64(from)/float64(to)-0.5, 0)
		first := min(int(center), from-1)
		next := uint64((center - float64(first)) * fullWeight)
		all[i] = append(all[i], tap{first, fullWeight - next})
		if next > 0 {
			all[i] = append(all[i], tap{min(first+1, from-1), next})
		}
	}
	return all
}

func (s *sampler) blend(x, y int) (r, g, b, a uint64) {
	at := image.Pt(x, y)
	if !at.In(s.inside) {
		return 0, 0, 0, 0
	}
	at = at.Sub(s.inside.Min)
	for _, down := range s.down[at.Y] {
		for _, across := range s.across[at.X] {
			c := s.source.RGBA64At(s.corner.X+across.at, s.corner.Y+down.at)
			weight := down.weight * across.weight
			r, g, b, a = r+uint64(c.R)*weight, g+uint64(c.G)*weight, b+uint64(c.B)*weight, a+uint64(c.A)*weight
		}
	}
	const whole = fullWeight * fullWeight
	return r / whole, g / whole, b / whole, a / whole
}

func (s *sampler) at(x, y int) imagecolor.NRGBA {
	r, g, b, a := s.blend(x, y)
	if a == 0 {
		return imagecolor.NRGBA{}
	}
	const opaque = 0xffff
	if a < opaque {
		r, g, b = min(r*opaque/a, opaque), min(g*opaque/a, opaque), min(b*opaque/a, opaque)
	}
	return imagecolor.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

func (s *sampler) whole() *image.RGBA {
	out := image.NewRGBA(image.Rectangle{Max: s.pixels})
	for y := range s.pixels.Y {
		for x := range s.pixels.X {
			r, g, b, a := s.blend(x, y)
			out.SetRGBA(x, y, imagecolor.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)})
		}
	}
	return out
}

func (d *drawing) mosaicLines(t *theme, size image.Point) []line {
	if d.lines != nil && d.linesFor == t && d.linesSize == size {
		return d.lines
	}
	d.linesFor, d.linesSize, d.lines = t, size, make([]line, size.Y)
	pixels := d.mosaic.Bounds().Size()
	half := func(col, halfRow int) color {
		return t.overGround(d.mosaic.RGBAAt(col*pixels.X/size.X, halfRow*pixels.Y/(size.Y*2)))
	}
	for row := range d.lines {
		for col := range size.X {
			d.lines[row].add("▀", style{fg: half(col, row*2), bg: half(col, row*2+1)})
		}
	}
	return d.lines
}

func (t *theme) overGround(c imagecolor.RGBA) color {
	blended := func(channel uint8, shift int) int32 {
		ground := int32(t.ground) >> shift & 0xff
		return min(int32(channel)+ground*int32(255-c.A)/255, 255)
	}
	return rgb(blended(c.R, 16)<<16 | blended(c.G, 8)<<8 | blended(c.B, 0))
}
