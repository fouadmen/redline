package diagram

import (
	"regexp"
	"testing"
)

func architectureTexts(src string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`(?m)^\s*(?:group|service)\b[^\[\n]*\[([^\]]*)\]`).FindAllStringSubmatch(src, -1) {
		out = append(out, m[1])
	}
	return out
}

func TestArchitectureDocs(t *testing.T) {
	sweep(t, "architecture.mmd", Mermaid, architectureTexts)
}

const cloud = "architecture-beta\n group api(cloud)[API]\n service db(database)[Database] in api\n service server(server)[Server] in api\n db:L --> R:server"

func TestArchitectureFeatures(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "sides decide where things go", src: cloud, shows: []string{"Server    │◀───┤ «database»", "API «cloud»"}},
		{name: "a label on an edge", src: "architecture\n service a[A]\n service b[B]\n a:R -[HTTPS]- L:b", shows: []string{"HTTPS"}},
		{name: "a junction joins lines", src: "architecture\n service a[A]\n service b[B]\n service c[C]\n junction j\n a:R -- L:j\n j:R -- L:b\n c:B -- T:j", shows: []string{"┴"}},
		{name: "a text icon", src: "architecture\n service a \"λ\"[Fn]", shows: []string{"«λ»", "Fn"}},
		{name: "an edge between groups", src: "architecture\n group one\n group two\n service a[A] in one\n service b[B] in two\n a{group}:B --> T:b{group}", shows: []string{"▼", "one", "two"}},
		{name: "a side that does not exist", src: "architecture\n service a\n service b\n a:X -- L:b", refusal: "a side is"},
		{name: "an edge to nothing", src: "architecture\n service a\n a:R -- L:z", refusal: "no service"},
		{name: "a group that was not declared", src: "architecture\n service a in g", refusal: "no group"},
		{name: "a name used twice", src: "architecture\n service a\n service a", refusal: "twice"},
		{name: "a group edge outside a group", src: "architecture\n service a\n service b\n a{group}:R -- L:b", refusal: "not in a group"},
		{name: "a line that means nothing", src: "architecture\n service a\n connect a b", refusal: "can't read"},
	})
}

func BenchmarkArchitecture(b *testing.B) {
	benchmark(b, Mermaid, cloud)
}
