package tui

import (
	"bytes"
	ctxpkg "context"
	"encoding/base64"
	"fmt"
	"image"
	imagecolor "image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

const (
	largestImageFile   = 8 << 20
	mostPixels         = 40_000_000
	longestConversion  = 3 * time.Second
	uploadChunk        = 4096
	samplesPerSide     = 4
	mosaicDetail       = 6
	shrinkWhenLargerBy = 1.25
)

type pictureData struct {
	width, height int
	upload        string
	image         *image.RGBA
}

type pixelRequest struct {
	path          string
	id            int
	width, height int
	forMosaic     bool
}

func isSVG(name string) bool { return strings.EqualFold(filepath.Ext(name), ".svg") }

func readPictureSize(root *os.Root, name string) (width, height int, ok bool) {
	f, err := root.OpenFile(name, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return 0, 0, false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > largestImageFile {
		return 0, 0, false
	}
	if isSVG(name) {
		return readSVGSize(f)
	}
	config, _, err := image.DecodeConfig(f)
	fits := err == nil && config.Width > 0 && config.Height > 0 && config.Width <= mostPixels/config.Height
	return config.Width, config.Height, fits
}

var (
	svgTag     = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`(?s)<svg\b[^>]*>`) })
	svgWidth   = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`\swidth\s*=\s*["']([\d.]+)(?:px)?["']`) })
	svgHeight  = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`\sheight\s*=\s*["']([\d.]+)(?:px)?["']`) })
	svgViewBox = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`\sviewBox\s*=\s*["'][-\d.]+[ ,]+[-\d.]+[ ,]+([\d.]+)[ ,]+([\d.]+)["']`)
	})
)

func readSVGSize(f io.Reader) (width, height int, ok bool) {
	const headLength = 8 << 10
	head, err := io.ReadAll(io.LimitReader(f, headLength))
	if err != nil || !canConvertSVG() {
		return 0, 0, false
	}
	tag := svgTag().FindString(string(head))
	number := func(m []string, group int) int {
		if m == nil {
			return 0
		}
		n, _ := strconv.ParseFloat(m[group], 64)
		return int(n + 0.5)
	}
	width, height = number(svgWidth().FindStringSubmatch(tag), 1), number(svgHeight().FindStringSubmatch(tag), 1)
	if box := svgViewBox().FindStringSubmatch(tag); width == 0 || height == 0 {
		width, height = number(box, 1), number(box, 2)
	}
	return width, height, width > 0 && height > 0
}

func (q pixelRequest) read() (pictureData, bool) {
	data, err := os.ReadFile(q.path)
	if err != nil {
		return pictureData{}, false
	}
	if isSVG(q.path) {
		if data, err = q.convertSVG(data); err != nil {
			return pictureData{}, false
		}
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return pictureData{}, false
	}
	muchLarger := float64(config.Width) > float64(q.width)*shrinkWhenLargerBy
	if !q.forMosaic && format == "png" && !muchLarger {
		return pictureData{width: config.Width, height: config.Height, upload: uploadCommand(q.id, data)}, true
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return pictureData{}, false
	}
	if q.forMosaic {
		return pictureData{image: shrink(source, q.width, q.height)}, true
	}
	if muchLarger {
		source = shrink(source, q.width, q.height)
	}
	var encoded bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if encoder.Encode(&encoded, source) != nil {
		return pictureData{}, false
	}
	size := source.Bounds().Size()
	return pictureData{width: size.X, height: size.Y, upload: uploadCommand(q.id, encoded.Bytes())}, true
}

func (q pixelRequest) convertSVG(source []byte) ([]byte, error) {
	ctx, cancel := ctxpkg.WithTimeout(ctxpkg.Background(), longestConversion)
	defer cancel()
	scale := 1
	if q.forMosaic {
		scale = mosaicDetail
	}
	width, height := strconv.Itoa(max(q.width, 1)*scale), strconv.Itoa(max(q.height, 1)*scale)
	convert := exec.CommandContext(ctx, "rsvg-convert", "-a", "-w", width, "-h", height)
	convert.Stdin = bytes.NewReader(source)
	return convert.Output()
}

func uploadCommand(id int, data []byte) string {
	var out strings.Builder
	encoded := base64.StdEncoding.EncodeToString(data)
	out.Grow(len(encoded) + len(encoded)/uploadChunk*16 + 64)
	fmt.Fprintf(&out, "\x1b_Ga=t,f=100,i=%d,", id)
	for len(encoded) > uploadChunk {
		out.WriteString("q=2,m=1;" + encoded[:uploadChunk] + "\x1b\\\x1b_G")
		encoded = encoded[uploadChunk:]
	}
	out.WriteString("q=2,m=0;" + encoded + "\x1b\\")
	return out.String()
}

func shrink(source image.Image, width, height int) *image.RGBA {
	width, height = max(width, 1), max(height, 1)
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	from := source.Bounds()
	for y := range height {
		for x := range width {
			var sum [4]uint32
			for i := range samplesPerSide * samplesPerSide {
				sampleX := from.Min.X + (x*samplesPerSide+i%samplesPerSide)*from.Dx()/(width*samplesPerSide)
				sampleY := from.Min.Y + (y*samplesPerSide+i/samplesPerSide)*from.Dy()/(height*samplesPerSide)
				r, g, b, a := source.At(sampleX, sampleY).RGBA()
				sum[0], sum[1], sum[2], sum[3] = sum[0]+r>>8, sum[1]+g>>8, sum[2]+b>>8, sum[3]+a>>8
			}
			const samples = samplesPerSide * samplesPerSide
			out.SetRGBA(x, y, imagecolor.RGBA{uint8(sum[0] / samples), uint8(sum[1] / samples), uint8(sum[2] / samples), uint8(sum[3] / samples)})
		}
	}
	return out
}

func (p *picture) mosaicLines(t *theme) []line {
	if p.mosaic != nil && p.mosaicTheme == t {
		return p.mosaic
	}
	p.mosaicTheme, p.mosaic = t, make([]line, p.rows)
	for row := range p.mosaic {
		for col := range p.cols {
			upper, lower := t.overGround(p.pixels.image.RGBAAt(col, row*2)), t.overGround(p.pixels.image.RGBAAt(col, row*2+1))
			p.mosaic[row].add("▀", style{fg: upper, bg: lower})
		}
	}
	return p.mosaic
}

func (t *theme) overGround(c imagecolor.RGBA) color {
	blended := func(channel uint8, shift int) int32 {
		ground := int32(t.ground) >> shift & 0xff
		return min(int32(channel)+ground*int32(255-c.A)/255, 255)
	}
	return rgb(blended(c.R, 16)<<16 | blended(c.G, 8)<<8 | blended(c.B, 0))
}
