package tui

import (
	"strings"
	"testing"
)

func TestGraphvizIsDrawn(t *testing.T) {
	for _, lang := range []string{"dot", "graphviz", "DOT", "gv"} {
		m := open(t, "```"+lang+"\ndigraph { parse -> layout -> draw }\n```\n")
		frame := view(m)
		if strings.Contains(frame, "digraph") || !strings.Contains(frame, "layout") {
			t.Fatalf("%s:\n%s", lang, frame)
		}
	}
	m := open(t, "```dot\na -> b\n```\n")
	if frame := view(m); !strings.Contains(frame, "a -> b") || !strings.Contains(frame, "shown as text") {
		t.Fatalf("a broken graph should show its source:\n%s", frame)
	}
}

func TestTurningADrawing(t *testing.T) {
	m := open(t, "```dot\ndigraph { parse -> layout -> draw }\n```\n")
	press(m, "enter")
	if frame := view(m); !strings.Contains(frame, "turn") || m.zoom.c.H < m.zoom.c.W {
		t.Fatalf("%d×%d:\n%s", m.zoom.c.W, m.zoom.c.H, frame)
	}
	tall := m.zoom.c.H
	press(m, "r")
	if m.zoom.c.H >= tall {
		t.Fatalf("still %d rows after turning", m.zoom.c.H)
	}
	press(m, "r")
	if m.zoom.c.H != tall {
		t.Fatal("turning twice should give the first drawing back")
	}
	m = open(t, "```mermaid\npie\n\"a\" : 1\n\"b\" : 2\n```\n")
	press(m, "enter", "r")
	if frame := view(m); m.zoom == nil || m.zoom.turned || strings.Contains(frame, "turn") {
		t.Fatalf("a pie chart has no direction to turn:\n%s", frame)
	}
}
