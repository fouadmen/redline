package diagram

import (
	"regexp"
	"testing"
)

func quotedTexts(src string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`"([^"\n]*)"`).FindAllStringSubmatch(src, -1) {
		out = append(out, label(m[1]))
	}
	return out
}

func TestBlockDocs(t *testing.T) {
	sweep(t, "block.mmd", Mermaid, quotedTexts)
}

const system = "block\n columns 3\n Frontend arrow<[\" \"]>(right) Backend\n space:2 down<[\" \"]>(down)\n Disk left<[\" \"]>(left) Database[(\"Database\")]"

func TestBlockFeatures(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "blocks in columns", src: "block\n columns 2\n a b c", shows: []string{"│ a │ │ b │\n└───┘ └───┘\n┌───┐\n│ c │"}},
		{name: "a composite keeps its blocks", src: "block\n block:g[\"Group\"]:2\n columns 1\n a b\n end\n c", shows: []string{"Group", "│ a │", "│ b │", "│ c │"}},
		{name: "an edge with a label", src: "block\n a space:2 b\n a-- \"sends\" -->b", shows: []string{"sends", "▶"}},
		{name: "block arrows", src: system, shows: []string{"━━▶", "◀━━", "┃"}},
		{name: "a header edge leaves the composite", src: "block\n block:one --> two\n a\n end", shows: []string{"▶", "two"}},
		{name: "one dash is not an edge", src: "block\n A - B", refusal: "can't read"},
		{name: "a composite without an end", src: "block\n block\n a", refusal: "no `end`"},
		{name: "an end without a composite", src: "block\n a\n end", refusal: "without a block"},
		{name: "an arrow that points nowhere", src: "block\n a<[\"x\"]>(north)", refusal: "can't point"},
		{name: "a huge width", src: "block\n a:100000", refusal: "width"},
		{name: "a block left open", src: "block\n a[\"x\"", refusal: "not closed"},
	})
}

func BenchmarkBlock(b *testing.B) {
	benchmark(b, Mermaid, "block\n columns 3\n a[\"Start here\"] space b\n c d e\n a --> e\n b -- \"back\" --> a\n d --> c\n e --> b")
}
