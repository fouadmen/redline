package diagram

import (
	"strings"
	"testing"
)

func mindmapTexts(src string) []string {
	var out []string
	for i, l := range indentedLines(src) {
		t := strings.TrimSpace(l)
		header := i == 0 && t == "mindmap"
		if !header && !strings.HasPrefix(t, "::") {
			out = append(out, label(mindmapText(t)))
		}
	}
	return out
}

func TestMindmapAndPieDocs(t *testing.T) {
	sweep(t, "mindmap.mmd", Mermaid, mindmapTexts)
	sweep(t, "pie.mmd", Mermaid, nil)
}

func TestMindmapAndPieFeatures(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "front matter is not an item", src: "---\ntitle: Ideas\nconfig:\n  x: 1\n---\nmindmap\n  root\n    a", shows: []string{"Ideas", "root"}, hides: []string{"config", "x: 1"}},
		{name: "bang and cloud shapes", src: "mindmap\n  a))loud((\n    b)soft(", shows: []string{"loud", "soft"}, hides: []string{"))", ")"}},
		{name: "a markdown string over lines", src: "mindmap\n  id[\"`**Bold** start\nand end`\"]", shows: []string{"Bold start and end"}, hides: []string{"`", "id["}},
		{name: "a pie line that is no value", src: "pie\n\"a\" : 1\nbanana", refusal: "can't read"},
		{name: "a title from the front matter", src: "---\ntitle: Release flow\n---\nflowchart LR\nA-->B", shows: []string{"Release flow"}},
	})
}

func TestTooBigIsRefused(t *testing.T) {
	var b strings.Builder
	b.WriteString("mindmap\n")
	for depth := range 1500 {
		b.WriteString(strings.Repeat(" ", depth+1) + "x\n")
	}
	if _, err := Mermaid(b.String(), 100); err == nil || !strings.Contains(err.Error(), "too big") {
		t.Fatalf("got %v", err)
	}
}
