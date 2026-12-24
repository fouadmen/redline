package tui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"
)

func openWithPictures(t *testing.T, count, width, height int) (*model, *watchedTerminal) {
	t.Helper()
	var src strings.Builder
	for i := range count {
		fmt.Fprintf(&src, "Text %d\n\n![Picture %d](p%d.png)\n\n", i, i, i)
	}
	m := open(t, src.String())
	for i := range count {
		writeImage(t, m, fmt.Sprintf("p%d.png", i), numberedImage(i, width, height))
	}
	w := watch(t, m)
	startPicturesIn(m, picturesByTerminal)
	return m, w
}

func (w *watchedTerminal) nextFrame(m *model, when string) int {
	w.t.Helper()
	m.from = float64(m.top)
	if err := m.draw(); err != nil {
		w.t.Fatal(err)
	}
	return w.checkPictures(m, when)
}

func TestScrollingKeepsPicturesOnScreen(t *testing.T) {
	m, w := openWithPictures(t, 5, 640, 330)
	visible := 0
	for _, step := range []int{1, -3, 7, -1} {
		for {
			before := m.top
			m.scroll(step)
			if m.top == before {
				break
			}
			visible += w.nextFrame(m, fmt.Sprintf("at %d by %d", m.top, step))
			settlePictures(m)
		}
	}
	if visible == 0 {
		t.Fatal("no picture came by")
	}
	if strips := len(w.pictures); w.uploads != strips {
		t.Fatalf("sent %d strips to show %d", w.uploads, strips)
	}
}

func TestManyPicturesOnScreenAreReadOnce(t *testing.T) {
	for _, mode := range []pictureMode{picturesByTerminal, picturesAsMosaic} {
		var src strings.Builder
		for i := range 9 {
			fmt.Fprintf(&src, "![Picture %d](p%d.png)\n\n", i, i)
		}
		m := open(t, src.String())
		for i := range 9 {
			writeImage(t, m, fmt.Sprintf("p%d.png", i), numberedImage(i, 40, 20))
		}
		w := watch(t, m)
		m.resize(80, 60)
		startPicturesIn(m, mode)
		if len(m.album.drawn) != 9 {
			t.Fatalf("mode %d: %d of 9 pictures are ready", mode, len(m.album.drawn))
		}
		for range 5 {
			m.from = float64(m.top)
			if err := m.draw(); err != nil {
				t.Fatal(err)
			}
			if len(m.jobs) > 0 {
				t.Fatalf("mode %d: reads a picture that is on screen again", mode)
			}
		}
		if mode == picturesByTerminal && w.checkPictures(m, "nine at once") != 9 {
			t.Fatal("not all nine are on screen")
		}
	}
}

func TestReloadKeepsPicturesOnScreen(t *testing.T) {
	m, w := openWithPictures(t, 6, 400, 200)
	m.scroll(25)
	settlePictures(m)
	uploads, first := w.uploads, reservedPictures(m)[0]
	writeFile(t, m.path, m.src+"\n\nThe agent wrote more.\n")
	if err := m.load(); err != nil {
		t.Fatal(err)
	}
	if w.nextFrame(m, "right after the reload") == 0 {
		t.Fatal("no pictures on screen")
	}
	if now := reservedPictures(m)[0]; now.frame != first.frame {
		t.Fatalf("the picture jumped from %v to %v", first.frame, now.frame)
	}
	settlePictures(m)
	if w.uploads != uploads {
		t.Fatal("sent pictures again after a reload")
	}
}

func TestResizeShowsTheOldSizeUntilTheNewOneIsReady(t *testing.T) {
	m, w := openWithPictures(t, 3, 900, 300)
	for _, size := range [][2]int{{70, 24}, {120, 40}, {60, 18}, {60, 30}} {
		m.resize(size[0], size[1])
		m.from = float64(m.top)
		if err := m.draw(); err != nil {
			t.Fatal(err)
		}
		for _, p := range reservedPictures(m) {
			seen := p.frame.Intersect(bodyOf(m))
			for y := seen.Min.Y; y < seen.Max.Y; y++ {
				if !w.shows(image.Pt(seen.Min.X, y)) {
					t.Fatalf("%v: blank while the new size is made", size)
				}
			}
		}
		settlePictures(m)
		w.checkPictures(m, fmt.Sprint(size))
	}
}

func TestPanelsCutPicturesInsteadOfHidingThem(t *testing.T) {
	for _, width := range []int{50, 80, 140} {
		m, w := openWithPictures(t, 5, 900, 500)
		m.resize(width, 40)
		settlePictures(m)
		treeChangesWidth := width == 140
		uploads := w.uploads
		w.mayScale = treeChangesWidth
		for _, open := range []string{"?", "o", "t", "T", "f"} {
			press(m, open)
			w.nextFrame(m, fmt.Sprintf("%s open at %d", open, width))
			if len(m.scr.covers) == 0 {
				t.Fatalf("%s covers nothing", open)
			}
			press(m, "esc")
			if m.tree != nil {
				m.tree.focus, m.tree.shown = false, false
				m.layout()
			}
			w.nextFrame(m, fmt.Sprintf("%s closed at %d", open, width))
			settlePictures(m)
		}
		if !treeChangesWidth && w.uploads != uploads {
			t.Fatalf("at %d: sent pictures again after a panel closed", width)
		}
	}
}

func TestPicturesOfOtherViewsAndFilesComeBackAtOnce(t *testing.T) {
	m, w := openWithPictures(t, 4, 600, 200)
	uploads := w.uploads
	press(m, "v")
	w.nextFrame(m, "source view")
	press(m, "v")
	if w.nextFrame(m, "back from the source view") == 0 {
		t.Fatal("no pictures")
	}
	press(m, "tab")
	w.nextFrame(m, "other file")
	press(m, "tab")
	if w.nextFrame(m, "back from the other file") == 0 {
		t.Fatal("no pictures")
	}
	if w.uploads != uploads {
		t.Fatal("sent pictures again")
	}
}

func TestSamePictureTwiceIsSentOnce(t *testing.T) {
	m := open(t, "![One](p0.png)\n\n![Two](p0.png)\n\n![Three](p0.png)\n")
	writeImage(t, m, "p0.png", numberedImage(0, 100, 50))
	w := watch(t, m)
	startPicturesIn(m, picturesByTerminal)
	if visible := w.checkPictures(m, "three times"); visible != 3 || w.uploads != 1 {
		t.Fatalf("%d on screen after %d uploads", visible, w.uploads)
	}
}

func TestChangedPictureIsReplacedWithoutABlank(t *testing.T) {
	m, w := openWithPictures(t, 1, 600, 200)
	writeImage(t, m, "p0.png", numberedImage(0, 500, 200))
	w.mayScale = true
	for range 3 {
		m.refreshPictures()
		if w.nextFrame(m, "while the new file is read") != 1 {
			t.Fatal("picture gone")
		}
	}
	uploads := w.uploads
	settlePictures(m)
	w.mayScale = false
	if w.checkPictures(m, "new file"); w.uploads == uploads {
		t.Fatal("still shows the old file")
	}
	if len(w.pictures) != len(m.album.drawn[0].shown.strips) {
		t.Fatal("the terminal keeps the old file")
	}
}

func TestHalfWrittenPictureKeepsTheOldOne(t *testing.T) {
	m, w := openWithPictures(t, 1, 600, 200)
	writeFile(t, filepath.Join(filepath.Dir(m.path), "p0.png"), "\x89PNG")
	m.refreshPictures()
	settlePictures(m)
	writeImage(t, m, "p0.png", numberedImage(0, 600, 200))
	for range 3 {
		m.refreshPictures()
		if w.nextFrame(m, "while a program writes the file") != 1 {
			t.Fatal("picture gone")
		}
		settlePictures(m)
	}
}

func TestPictureThatAppearsLater(t *testing.T) {
	m := open(t, "![Later](p0.png)\n")
	w := watch(t, m)
	startPicturesIn(m, picturesByTerminal)
	writeImage(t, m, "p0.png", numberedImage(0, 600, 200))
	for range 2 {
		m.refreshPictures()
	}
	settlePictures(m)
	if w.checkPictures(m, "written later") != 1 {
		t.Fatal("still shows words")
	}
}

func TestBrokenPictureShowsItsWords(t *testing.T) {
	m := open(t, "![Broken words](p0.png)\n\nAfter")
	var whole bytes.Buffer
	if err := png.Encode(&whole, numberedImage(0, 600, 200)); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(filepath.Dir(m.path), "p0.png"), whole.String()[:whole.Len()/2])
	watch(t, m)
	startPicturesIn(m, picturesByTerminal)
	if m.items[0].imageRows != 0 {
		t.Fatal("leaves a hole for a picture that cannot be read")
	}
	screenHas(t, m, "Broken words")
}

func TestTerminalThatForgetsPictures(t *testing.T) {
	m, w := openWithPictures(t, 2, 600, 200)
	lost := m.album.near[0].shown.strips[0].id
	delete(w.pictures, lost)
	answer := fmt.Sprintf("\x1b_Gi=%d,p=1;ENOENT: image not found\x1b\\", lost)
	events, _ := parse([]byte(answer))
	if len(events) != 1 || events[0].lostPicture != lost {
		t.Fatalf("%+v", events)
	}
	m.terminalLost(lost)
	settlePictures(m)
	w.checkPictures(m, "sent again")

	w.refuses = true
	m.releaseAllPictures()
	for range 10 {
		settlePictures(m)
		for _, answer := range w.answers {
			events, _ := parse([]byte(answer))
			m.terminalLost(events[0].lostPicture)
		}
		w.answers = nil
	}
	if m.items[1].imageRows != 0 {
		t.Fatal("keeps sending pictures to a terminal that refuses them")
	}
}

func TestTerminalMemoryHasALimit(t *testing.T) {
	m, w := openWithPictures(t, 30, 640, 330)
	m.album.budget = 6 * m.bytesNeededFor(m.album.near[0].picture)
	for m.top < m.total-m.bodyHeight() {
		m.scroll(4)
		w.nextFrame(m, fmt.Sprint("at ", m.top))
		settlePictures(m)
		held := 0
		for _, sent := range w.pictures {
			held += sent.size.X * sent.size.Y * bytesPerPixel
		}
		if held > m.album.budget {
			t.Fatalf("the terminal holds %d bytes, the limit is %d", held, m.album.budget)
		}
	}
}

func TestRoomForPicturesIsThereFromTheFirstFrame(t *testing.T) {
	m := open(t, "Before\n\n![A](p0.png)\n\nAfter\n")
	writeImage(t, m, "p0.png", numberedImage(0, 600, 200))
	watch(t, m)
	m.pictureMode, m.cell = picturesOnceTerminalAgrees, image.Pt(10, 20)
	if err := m.open(m.path, 0); err != nil {
		t.Fatal(err)
	}
	after := m.items[2].off
	if m.items[1].imageRows == 0 {
		t.Fatal("no room for the picture")
	}
	m.usePictures(picturesByTerminal)
	settlePictures(m)
	if m.items[2].off != after {
		t.Fatalf("the text jumped from row %d to %d", after, m.items[2].off)
	}
}

func TestPicturesInAPagedDocument(t *testing.T) {
	var src strings.Builder
	for i := range 400 {
		fmt.Fprintf(&src, "Text %d\n\nmore\n\n![Picture](p%d.png)\n\n", i, i%3)
	}
	m := open(t, src.String())
	for i := range 3 {
		writeImage(t, m, fmt.Sprintf("p%d.png", i), numberedImage(i, 400, 200))
	}
	w := watch(t, m)
	startPicturesIn(m, picturesByTerminal)
	rows := 0
	for i := range m.heights.rows {
		if !m.heights.exact[i] || !m.heights.hasPictures[i] {
			t.Fatalf("page %d is not measured with its pictures", i)
		}
		rows += int(m.heights.rows[i])
	}
	total := m.total
	for m.top < m.total-m.bodyHeight() {
		m.scroll(m.bodyHeight() - 1)
		w.nextFrame(m, fmt.Sprint("at ", m.top))
		settlePictures(m)
	}
	if m.total != total {
		t.Fatalf("the document grew from %d to %d rows while reading", total, m.total)
	}
	m.resize(80, 14)
	settlePictures(m)
	if m.total >= total {
		t.Fatal("pictures of other pages kept the height of the old window")
	}
}

func TestLargePhotoIsSentInSmallSteps(t *testing.T) {
	m := open(t, "![Noise](noise.png)\n\nAfter")
	noise := image.NewRGBA(image.Rect(0, 0, 1200, 800))
	random := rand.New(rand.NewPCG(1, 2))
	for i := range noise.Pix {
		noise.Pix[i] = uint8(random.Uint32()) | uint8(255*(i%4/3))
	}
	writeImage(t, m, "noise.png", noise)
	w := watch(t, m)
	m.resize(120, 45)
	m.cell = image.Pt(10, 20)
	m.usePictures(picturesByTerminal)
	view(m)
	work(m)
	frames, largest := 0, 0
	for m.album.isSending || frames == 0 {
		w.written = 0
		if err := m.draw(); err != nil {
			t.Fatal(err)
		}
		if m.album.isSending && len(w.pieces) > 0 {
			t.Fatal("shows a picture that has not fully arrived")
		}
		largest = max(largest, w.written)
		frames++
	}
	if len(w.pieces) == 0 || frames < 5 || largest > 4*mostBytesSentPerFrame {
		t.Fatalf("%d frames, the largest of %d bytes", frames, largest)
	}
}

func TestFontZoomSharpensPictures(t *testing.T) {
	m, w := openWithPictures(t, 1, 900, 300)
	size := reservedPictures(m)[0].size
	m.cell = image.Pt(20, 40)
	m.reflowSelection()
	settlePictures(m)
	if now := reservedPictures(m)[0]; now.size != size {
		t.Fatalf("the test needs the same rows and columns: %v, %v", size, now.size)
	}
	w.checkPictures(m, "after the font grew")
}

func BenchmarkScrollFrameWithPictures(b *testing.B) {
	folder := b.TempDir()
	b.Setenv("XDG_STATE_HOME", b.TempDir())
	var src strings.Builder
	for i := range 6 {
		fmt.Fprintf(&src, "Text %d\n\n![Picture %d](p%d.png)\n\n", i, i, i)
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, numberedImage(i, 640, 330)); err != nil {
			b.Fatal(err)
		}
		writeFile(b, filepath.Join(folder, fmt.Sprintf("p%d.png", i)), encoded.String())
	}
	path := filepath.Join(folder, "doc.md")
	writeFile(b, path, src.String())
	m := newModel(io.Discard, []string{path}, "", 120, 50)
	if err := m.open(path, 0); err != nil {
		b.Fatal(err)
	}
	startPicturesIn(m, picturesByTerminal)
	step := 1
	for b.Loop() {
		before := m.top
		if m.scroll(step); m.top == before {
			step = -step
		}
		m.from = float64(m.top)
		if err := m.draw(); err != nil {
			b.Fatal(err)
		}
		m.jobs = nil
	}
}
