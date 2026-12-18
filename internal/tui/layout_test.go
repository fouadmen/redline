package tui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"redline/internal/mdparse"
	"redline/internal/review"
)

func TestArrange(t *testing.T) {
	m := open(t, sample+"\n| one | two | three | four |\n|--|--|--|--|\n"+strings.Repeat("| some longer words here to wrap ", 4)+"|\n\n"+strings.Repeat("word ", 60))
	for _, notes := range []bool{false, true} {
		if notes {
			press(m, "j", "c", "!!x", "enter")
		}
		for w := 24; w < 260; w++ {
			m.resize(w, 30)
			if m.col < 3 || m.col+m.room > w-2 || m.margin > 0 && m.col+m.room+3+m.margin-2 > w-1 || w > 90 && m.room < minProse {
				t.Fatalf("at %d: text %d-%d, margin %d", w, m.col, m.col+m.room, m.margin)
			}
			if wants := w >= 1+20+3+minProse+12; (m.rail >= 0) != wants {
				t.Fatalf("at %d: outline at %d", w, m.rail)
			}
			if spare := w - m.room - 2*m.col; (spare < 0 || spare > 1) && !(m.rail >= 0 && m.col <= m.page+6) {
				t.Fatalf("off-center at %d: column %d, measure %d", w, m.col, m.room)
			}
			if m.rail >= 0 && (m.rail < 1 || m.rail+m.railW+4 > m.col) {
				t.Fatalf("at %d: outline at %d, text at %d", w, m.rail, m.col)
			}
			for _, it := range m.items {
				if x := m.col + it.x; x < 0 || x+it.w > w-1 {
					t.Fatalf("at %d: an item from %d to %d", w, x, x+it.w)
				}
				if m.rail >= 0 && m.col+it.x-3 < m.rail+m.railW {
					t.Fatalf("at %d the outline overlaps the item at %d", w, m.col+it.x)
				}
			}
		}
	}
}

func TestWideBlocksUseBothGutters(t *testing.T) {
	box := "+" + strings.Repeat("-", 140) + "+"
	src := "# Reader\n\n" + strings.Repeat("ordinary prose ", 18) + "\n\n## Figures\n\n```ascii\n" + box + "\n|" + strings.Repeat(" ", 135) + "RIGHT|\n" + box + "\n```\n\n" +
		"```mermaid\nsequenceDiagram\n"
	for i := 0; i < 8; i++ {
		src += fmt.Sprintf("participant P%d as Service%02d\n", i, i)
	}
	src += "P0->>P7: finished\n```\n\n## Data\n\n| left | right |\n|---|---|\n|" + strings.Repeat("aaa ", 17) + "|" + strings.Repeat("bbb ", 17) + "|\n\n```go\n" + strings.Repeat("x", 138) + "\n```"
	m := open(t, src)
	for _, docked := range []bool{false, true} {
		if docked {
			m.tree = &tree{shown: true}
		}
		m.resize(180, 50)
		if docked {
			m.resize(240, 50)
		}
		drawings, tables, code := 0, 0, 0
		for i, it := range m.items {
			kind := m.doc.Blocks[it.block].Kind
			if kind != mdparse.KTable && kind != mdparse.KCode {
				continue
			}
			if it.w <= m.room || it.x >= 0 || it.w+it.x <= m.room {
				t.Fatalf("block %v has width %d at offset %d with %d prose columns", kind, it.w, it.x, m.room)
			}
			left, right := m.col+it.x-m.page, m.w-(m.col+it.x+it.w)
			off := 2*(m.col+it.x) + it.w - (2*m.col + m.room)
			if left < 3 || right < 3 || (off < -1 || off > 1) && left != 3 && right != 3 {
				t.Fatalf("margins %d and %d, %d off the prose center", left, right, off)
			}
			if it.diagram != "" {
				drawings++
				if it.art {
					m.selectItem(i, true)
					if frame := view(m); !strings.Contains(frame, "RIGHT") || strings.Contains(frame, "wider than the pane") {
						t.Fatalf("cropped drawing:\n%s", frame)
					}
					m.scr.flush()
					m.event(event{mouse: "press", x: m.col + it.x + it.w - 2, y: headRows + it.off - m.top + 1})
					if m.zoom == nil {
						t.Fatal("right edge of diagram did not open it")
					}
					press(m, "esc")
				}
			} else if kind == mdparse.KTable {
				tables++
			} else {
				code++
			}
		}
		if drawings != 2 || tables != 2 || code != 1 {
			t.Fatalf("got %d drawings, %d table rows, %d listings", drawings, tables, code)
		}
	}
	m.resize(60, 24)
	for i, it := range m.items {
		if !it.art {
			continue
		}
		m.selectItem(i, true)
		if !strings.Contains(view(m), "wider than the pane") {
			t.Fatal("missing overflow hint")
		}
		press(m, "enter", "l")
		if m.zoom == nil || m.zoom.x == 0 {
			t.Fatal("cannot pan oversized drawing")
		}
	}
}

func TestReadingWidth(t *testing.T) {
	m := open(t, strings.Repeat(sample, 8))
	m.resize(160, 40)
	press(m, "]", "J")
	start, end := m.selected()
	for _, width := range []int{40, 80, 160} {
		m.resize(width, 40)
		if a, b := m.selected(); a != start || b != end {
			t.Fatalf("resize to %d changed selection from %d-%d to %d-%d", width, start, end, a, b)
		}
	}
	full := m.room
	press(m, "+")
	if m.room >= full || loadLook().Zoom != 1 {
		t.Fatalf("text fallback width %d, saved zoom %d", m.room, loadLook().Zoom)
	}
	if a, b := m.selected(); a != start || b != end {
		t.Fatal("reflow lost the selection")
	}
	press(m, "====")
	if m.look.percent() != 200 {
		t.Fatal("upper zoom limit")
	}
	press(m, "------")
	if m.look.percent() != 75 {
		t.Fatal("lower zoom limit")
	}
	press(m, "0")
	if m.room != full || loadLook().Zoom != 0 {
		t.Fatal("reset")
	}
	press(m, "c", "+-0=")
	if m.edit.value() != "+-0=" || m.look.Zoom != 0 {
		t.Fatal("width keys intercepted typing")
	}
}

func BenchmarkLayout(b *testing.B) {
	b.Setenv("XDG_STATE_HOME", b.TempDir())
	f := filepath.Join(b.TempDir(), "big.md")
	os.WriteFile(f, []byte(strings.Repeat(sample, 250)), 0o600)
	m := newModel(io.Discard, []string{f}, "", 120, 50)
	if err := m.open(f, 0); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		m.layout()
	}
}

func BenchmarkFirst(b *testing.B) {
	src := strings.Repeat(sample, 250)
	m := newModel(io.Discard, nil, "", 170, 60)
	m.doc = mdparse.Parse(src)
	m.rev = &review.Review{}
	for b.Loop() {
		m.cache = newCache()
		m.layout()
	}
}
