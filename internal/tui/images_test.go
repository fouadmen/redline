package tui

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPictures(t *testing.T) {
	m := open(t, "![Hills](hills.png)\n\nAfter\n\n![Second][jpg]\n\n[jpg]: hills.jpg\n\nInline ![small](hills.png)\n\n![Missing](missing.png)\n\n![Remote](https://example.org/a.png)")
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 80, 40))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(m.path)
	writeFile(t, filepath.Join(dir, "hills.png"), buf.String())
	buf.Reset()
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "hills.jpg"), buf.String())
	if !strings.Contains(view(m), "Hills") || len(m.scr.pictures) != 0 {
		t.Fatal("expected alt text")
	}
	events, _ := parse([]byte("\x1b_Gi=31;OK\x1b\\"))
	if len(events) != 1 || !events[0].graphics {
		t.Fatal(events)
	}
	m.graphics, m.cellRatio = true, .5
	m.loadPictures()
	work(m)
	if len(m.pictures) != 2 {
		t.Fatalf("loaded %d pictures", len(m.pictures))
	}
	for _, treeOn := range []bool{false, true} {
		if treeOn {
			m.tree = &tree{shown: true}
		}
		for w := 24; w < 200; w++ {
			m.resize(w, 24)
			view(m)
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
		t.Fatal("expected cached crop")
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

func TestSVGPicture(t *testing.T) {
	if _, err := exec.LookPath("rsvg-convert"); err != nil {
		t.Skip("rsvg-convert unavailable")
	}
	m := open(t, "![Circle](circle.svg)")
	writeFile(t, filepath.Join(filepath.Dir(m.path), "circle.svg"), `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="50"><circle cx="50" cy="25" r="20"/></svg>`)
	m.graphics, m.cellRatio = true, .5
	m.loadPictures()
	work(m)
	view(m)
	if len(m.scr.pictures) != 1 {
		t.Fatal("missing SVG")
	}
	for _, theme := range themes {
		m.t = theme
		m.layout()
		view(m)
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
	if err := os.Remove(filepath.Join(filepath.Dir(m.path), "circle.svg")); err != nil {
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
