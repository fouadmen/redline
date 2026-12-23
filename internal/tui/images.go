package tui

import (
	"bytes"
	ctxpkg "context"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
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

const askGraphics = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"

type picture struct {
	id, width, height int
	upload            string
}

type placement struct {
	pic                            *picture
	x, y, cols, rows, skip, height int
}

func (m *model) measureCells(t *terminal) {
	size, err := unix.IoctlGetWinsize(int(t.out.Fd()), unix.TIOCGWINSZ)
	ratio := 0.0
	if err == nil && size.Xpixel > 0 && size.Ypixel > 0 && size.Col > 0 && size.Row > 0 {
		ratio = float64(size.Xpixel) * float64(size.Row) / (float64(size.Ypixel) * float64(size.Col))
	}
	if ratio != m.cellRatio {
		m.cellRatio = ratio
		m.reflowSelection()
	}
}

func (m *model) loadPictures() {
	if m.cancelPictures != nil {
		m.cancelPictures()
		m.cancelPictures = nil
	}
	m.pictures = nil
	if !m.graphics || m.path == "" || !strings.Contains(m.src, "![") {
		return
	}
	ctx, cancel := ctxpkg.WithCancel(ctxpkg.Background())
	m.cancelPictures = cancel
	doc, dir := m.doc, filepath.Dir(m.path)
	m.jobs = append(m.jobs, func() after {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil
		}
		defer func() { _ = root.Close() }()
		pics := map[int]*picture{}
		budget := 32 << 20
		for i, b := range doc.Blocks {
			if ctx.Err() != nil {
				return nil
			}
			if b.Kind != mdparse.KParagraph || len(b.Path) > 0 || !strings.HasPrefix(b.Text, "![") {
				continue
			}
			spans := mdparse.ParseInline(b.Text, doc.Refs)
			if len(spans) != 1 || spans[0].Style&mdparse.SImage == 0 {
				continue
			}
			target, ok := review.Resolve("", spans[0].URL)
			if !ok || !filepath.IsLocal(target.Path) {
				continue
			}
			p := readPicture(ctx, root, target.Path, i+1)
			if p == nil {
				continue
			}
			budget -= len(p.upload)
			if budget < 0 {
				break
			}
			pics[i] = p
		}
		return func(m *model) cmd {
			if m.doc == doc && len(pics) > 0 {
				m.pictures = pics
				m.reflowSelection()
			}
			return nil
		}
	})
}

func readPicture(ctx ctxpkg.Context, root *os.Root, name string, id int) *picture {
	f, err := root.OpenFile(name, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	const limit = 8 << 20
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil
	}
	src := io.LimitReader(f, limit)
	if strings.ToLower(filepath.Ext(name)) == ".svg" {
		ctx, cancel := ctxpkg.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "rsvg-convert", "-a", "-w", "1600", "-h", "1600")
		cmd.Stdin = src
		data, err := cmd.Output()
		if err != nil {
			return nil
		}
		src = bytes.NewReader(data)
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16_000_000/cfg.Height {
		return nil
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	if format != "png" {
		var buf bytes.Buffer
		if png.Encode(&buf, img) != nil || buf.Len() > limit {
			return nil
		}
		data = buf.Bytes()
	}
	var out strings.Builder
	fmt.Fprintf(&out, "\x1b_Ga=t,f=100,i=%d,", id)
	encoded := base64.StdEncoding.EncodeToString(data)
	for len(encoded) > 4096 {
		out.WriteString("q=2,m=1;" + encoded[:4096] + "\x1b\\\x1b_G")
		encoded = encoded[4096:]
	}
	out.WriteString("q=2,m=0;" + encoded + "\x1b\\")
	return &picture{id, cfg.Width, cfg.Height, out.String()}
}

func (m *model) showsPicture(block int) bool {
	return m.pictures[block] != nil && m.view == viewRead && m.cellRatio > 0 && m.col+m.room <= m.w-2 && m.bodyHeight() > 1
}

func (m *model) reservePicture(it *item, p *picture) {
	aspect := m.cellRatio * float64(p.height) / float64(p.width)
	if aspect > float64(m.bodyHeight()-1) {
		return
	}
	cols := min(m.room, max(1, int(float64(m.bodyHeight()-1)/aspect)))
	rows := max(1, int(math.Round(float64(cols)*aspect)))
	it.imageCols, it.imageRows = int16(cols), int16(rows)
}

func (s *screen) flushPictures(b []byte, fresh bool) []byte {
	if !fresh && slices.Equal(s.pictures, s.previous) {
		return b
	}
	for _, old := range s.previous {
		action := "I"
		if slices.ContainsFunc(s.pictures, func(p placement) bool { return p.pic == old.pic }) {
			action = "i"
		}
		b = fmt.Appendf(b, "\x1b_Ga=d,d=%s,i=%d,q=2\x1b\\", action, old.pic.id)
	}
	for _, p := range s.pictures {
		if fresh || !slices.ContainsFunc(s.previous, func(old placement) bool { return p.pic == old.pic }) {
			b = append(b, p.pic.upload...)
		}
		b = fmt.Appendf(b, "\x1b[%d;%dH\x1b_Ga=p,i=%d,c=%d,r=%d,y=%d,h=%d,C=1,z=1,q=2\x1b\\", p.y+1, p.x+1, p.pic.id, p.cols, p.rows, p.skip, p.height)
	}
	s.previous = append(s.previous[:0], s.pictures...)
	return b
}
