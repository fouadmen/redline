package diagram

import (
	"regexp"
	"testing"
)

func kanbanTexts(src string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`\[([^\]]*)\]|(?:ticket|assigned|priority):\s*'?([^,}'\n]*)`).FindAllStringSubmatch(src, -1) {
		out = append(out, m[1]+m[2])
	}
	return out
}

func TestKanbanDocs(t *testing.T) {
	sweep(t, "kanban.mmd", Mermaid, kanbanTexts)
}

const board = "kanban\n  todo[To do]\n    a[Write it]@{ ticket: T-1, assigned: 'ana', priority: 'Very Low' }\n  Done\n    [Ship it]"

func TestKanbanFeatures(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "columns side by side", src: board, shows: []string{"│            Done            │", "T-1", "ana", "▼▼ Very Low"}},
		{name: "data over several lines", src: "kanban\n a\n  b[card]@{\n   ticket: X-9\n  }", shows: []string{"X-9"}},
		{name: "a label in the data replaces the text", src: "kanban\n a\n  b[old]@{ label: \"new\" }", shows: []string{"new"}, hides: []string{"old"}},
		{name: "an icon line is not a card", src: "kanban\n a\n  b\n  ::icon(fa fa-book)", hides: []string{"icon", "book"}},
		{name: "an unknown field", src: "kanban\n a\n  b@{ due: today }", refusal: "no field"},
		{name: "an item left of the first column", src: "kanban\n   a\n b", refusal: "indented less"},
		{name: "a broken card", src: "kanban\n a\n  [never closed", refusal: "can't read"},
	})
}

func BenchmarkKanban(b *testing.B) {
	benchmark(b, Mermaid, board)
}
