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
	var b bytes.Buffer
	if err := png.Encode(&b, testImage(width, height)); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(filepath.Dir(m.path), name), b.String())
}

func startPicturesIn(m *model, mode pictureMode) {
	m.cellRatio, m.cellWidth = .5, 10
	m.usePictures(mode)
	work(m)
	settlePictures(m)
}

func settlePictures(m *model) {
	view(m)
	work(m)
	view(m)
}

func TestPicturesDrawnByTheTerminal(t *testing.T) {
	m := open(t, "![Hills](hills.png)\n\nAfter\n\n![Second][jpg]\n\n[jpg]: hills.jpg\n\nInline ![small](hills.png)\n\n![Missing](missing.png)\n\n![Remote](https://example.org/a.png)")
	writePNG(t, m, "hills.png", 800, 400)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, testImage(800, 400), nil); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(filepath.Dir(m.path), "hills.jpg"), b.String())
	if !strings.Contains(view(m), "Hills") || len(m.scr.pictures) != 0 {
		t.Fatal("expected alt text before the terminal answers")
	}
	events, _ := parse([]byte("\x1b_Gi=31;OK\x1b\\"))
	if len(events) != 1 || !events[0].graphics {
		t.Fatal(events)
	}
	startPicturesIn(m, picturesByTerminal)
	if len(m.pictures) != 2 {
		t.Fatalf("found %d pictures", len(m.pictures))
	}
	for _, treeOn := range []bool{false, true} {
		if treeOn {
			m.tree = &tree{shown: true}
		}
		for w := 24; w < 200; w += 5 {
			m.resize(w, 24)
			settlePictures(m)
			if len(m.scr.pictures) == 0 || m.items[1].off <= m.items[0].off+int(m.items[0].imageRows) {
				t.Fatalf("missing or overlapping picture at %d", w)
			}
			for _, p := range m.scr.pictures {
				if p.x < m.treeEdge() || p.x+p.cols > w-2 || p.y < headRows || p.y+p.rows > m.h-footRows {
					t.Fatalf("outside page at %d: %+v", w, p)
				}
			}
		}
	}
	frame := string(m.scr.flush())
	if !strings.Contains(frame, "_Ga=t") || !strings.Contains(frame, "_Ga=p") {
		t.Fatal("missing upload or placement")
	}
	m.top = 3
	view(m)
	if m.scr.pictures[0].skip == 0 || strings.Contains(string(m.scr.flush()), "_Ga=t,f=100,i=1,") {
		t.Fatal("expected a crop without a second upload")
	}
	press(m, "?")
	view(m)
	if len(m.scr.pictures) != 0 {
		t.Fatal("help covered by picture")
	}
	press(m, "esc", "v")
	view(m)
	if len(m.scr.pictures) != 0 || !strings.Contains(string(m.scr.flush()), "_Ga=d,d=I") {
		t.Fatal("source view kept pictures")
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
	held := 0
	for _, p := range m.pictures {
		if p.pixels.upload != "" {
			held++
		}
	}
	if held > mostSpareImagesReady+4 {
		t.Fatalf("%d pictures stay in memory", held)
	}
}

func TestLargePhotoIsSentSmall(t *testing.T) {
	m := open(t, "![Big](big.png)")
	writePNG(t, m, "big.png", 3000, 1500)
	startPicturesIn(m, picturesByTerminal)
	if sent := m.scr.pictures[0].pic.pixels.width; sent > m.room*10 {
		t.Fatalf("sent %d pixels across for %d columns", sent, m.room)
	}
}

func TestSVGPicture(t *testing.T) {
	if _, err := exec.LookPath("rsvg-convert"); err != nil {
		t.Skip("rsvg-convert unavailable")
	}
	m := open(t, "![Circle](circle.svg)")
	svg := filepath.Join(filepath.Dir(m.path), "circle.svg")
	writeFile(t, svg, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50"><circle cx="50" cy="25" r="20"/></svg>`)
	startPicturesIn(m, picturesByTerminal)
	if len(m.scr.pictures) != 1 {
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
	if err := m.load(); err != nil {
		t.Fatal(err)
	}
	work(m)
	if !strings.Contains(view(m), "Circle") || len(m.scr.pictures) != 0 {
		t.Fatal("missing fallback")
	}
}
