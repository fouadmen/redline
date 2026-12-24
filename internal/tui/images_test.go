package tui

import (
	"bytes"
	"image"
	imagecolor "image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func testImage(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetRGBA(x, y, imagecolor.RGBA{200, 30, 30, 255})
		}
	}
	return img
}

func writePNG(t *testing.T, m *model, name string, width, height int) {
	t.Helper()
	writeImage(t, m, name, testImage(width, height))
}

func writeImage(t *testing.T, m *model, name string, img image.Image) {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(filepath.Dir(m.path), name), b.String())
}

func startPicturesIn(m *model, mode pictureMode) {
	m.album = album{}
	m.cell = image.Pt(10, 20)
	m.usePictures(mode)
	settlePictures(m)
}

func settlePictures(m *model) {
	m.from = float64(m.top)
	m.try(m.draw())
	for len(m.jobs) > 0 || m.album.isSending {
		work(m)
		m.try(m.draw())
	}
}

func TestPicturesDrawnByTheTerminal(t *testing.T) {
	m := open(t, "![Hills](hills.png)\n\nAfter\n\n![Second][jpg]\n\n[jpg]: hills.jpg\n\nInline ![small](hills.png)\n\n![Missing](missing.png)\n\n![Remote](https://example.org/a.png)")
	writePNG(t, m, "hills.png", 800, 400)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, testImage(800, 400), nil); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(filepath.Dir(m.path), "hills.jpg"), b.String())
	w := watch(t, m)
	if !strings.Contains(view(m), "Hills") || len(m.scr.pictures) != 0 {
		t.Fatal("expected alt text before the terminal answers")
	}
	events, _ := parse([]byte("\x1b_Gi=31;OK\x1b\\"))
	if len(events) != 1 || !events[0].graphics {
		t.Fatal(events)
	}
	startPicturesIn(m, picturesByTerminal)
	if w.uploads == 0 || len(m.album.drawn) != 2 {
		t.Fatalf("sent %d pictures", len(m.album.drawn))
	}
	for _, treeOn := range []bool{false, true} {
		if treeOn {
			m.tree = &tree{shown: true}
		}
		for width := 24; width < 200; width += 5 {
			m.resize(width, 24)
			settlePictures(m)
			if len(w.pieces) == 0 || m.items[1].off <= m.items[0].off+int(m.items[0].imageRows) {
				t.Fatalf("missing or overlapping picture at %d", width)
			}
			page := image.Rect(m.treeEdge(), headRows, width-2, m.h-footRows)
			for _, piece := range w.pieces {
				if !piece.cells.In(page) {
					t.Fatalf("outside page at %d: %v", width, piece.cells)
				}
			}
		}
	}
	press(m, "v")
	settlePictures(m)
	if len(w.pieces) != 0 {
		t.Fatal("source view shows pictures")
	}
}

func TestPicturesAsMosaic(t *testing.T) {
	m := open(t, "<p align=\"center\"><img src=\"red.png\" alt=\"Red\"></p>\n\n- ![In a list](red.png)\n")
	writePNG(t, m, "red.png", 100, 50)
	startPicturesIn(m, picturesAsMosaic)
	screenHas(t, m, strings.Repeat("▀", 20), "Red", "In a list")
	reds := 0
	for _, c := range m.scr.cells {
		if c.st.fg == rgb(0xc81e1e) && c.st.bg == rgb(0xc81e1e) {
			reds++
		}
	}
	if want := 2 * 20 * 5; reds != want {
		t.Fatalf("%d red cells, want %d", reds, want)
	}
	m.look.Theme = "Terminal"
	m.useTheme()
	screenLacks(t, m, "▀▀▀")
}

func TestPicturesKeepLittleInMemory(t *testing.T) {
	var src strings.Builder
	for range 30 {
		src.WriteString("![Red](red.png)\n\ntext\n\n")
	}
	m := open(t, src.String())
	writePNG(t, m, "red.png", 400, 200)
	startPicturesIn(m, picturesByTerminal)
	for m.top < m.total-m.bodyHeight() {
		m.scroll(5)
		settlePictures(m)
	}
	for _, p := range m.album.drawn {
		for _, s := range p.shown.strips {
			if len(s.data) > 0 {
				t.Fatal("kept pixels that the terminal already has")
			}
		}
	}
}

func TestLargePhotoIsSentSmall(t *testing.T) {
	m := open(t, "![Big](big.png)")
	writePNG(t, m, "big.png", 3000, 1500)
	w := watch(t, m)
	startPicturesIn(m, picturesByTerminal)
	for _, sent := range w.pictures {
		if sent.size.X > m.room*10 {
			t.Fatalf("sent %d pixels across for %d columns", sent.size.X, m.room)
		}
	}
	if len(w.pictures) == 0 {
		t.Fatal("sent nothing")
	}
}

func TestSVGPicture(t *testing.T) {
	if _, err := exec.LookPath("rsvg-convert"); err != nil {
		t.Skip("rsvg-convert unavailable")
	}
	m := open(t, "![Circle](circle.svg)")
	svg := filepath.Join(filepath.Dir(m.path), "circle.svg")
	writeFile(t, svg, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50"><circle cx="50" cy="25" r="20"/></svg>`)
	w := watch(t, m)
	startPicturesIn(m, picturesByTerminal)
	if len(w.pieces) == 0 {
		t.Fatal("missing SVG")
	}
	for _, theme := range themes {
		m.t = theme
		m.layout()
		settlePictures(m)
		if len(m.scr.pictures) != 1 {
			t.Fatal("missing image after theme change")
		}
	}
	m.view = viewDiff
	m.layout()
	view(m)
	if len(m.scr.pictures) != 0 {
		t.Fatal("diff kept images")
	}
	m.view = viewRead
	if err := os.Remove(svg); err != nil {
		t.Fatal(err)
	}
	m.layout()
	settlePictures(m)
	if len(w.pieces) == 0 {
		t.Fatal("back in reading view without the picture")
	}
	for range 2 {
		m.refreshPictures()
	}
	settlePictures(m)
	if !strings.Contains(view(m), "Circle") || len(w.pieces) != 0 {
		t.Fatal("missing fallback")
	}
}
