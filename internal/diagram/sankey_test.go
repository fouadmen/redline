package diagram

import "testing"

func TestSankey(t *testing.T) {
	checkDrawing(t, "sankey\nCoal,Power,60\nGas,Power,30\nPower,Homes,50\nPower,Loss,40", 60, `
Coal ────▶ Power  ███████████████████████████████████████ 60

Gas ─────▶ Power  ███████████████████▌                    30

Power ─┬─▶ Homes  ████████████████████████████████▌       50
90     ╰─▶ Loss   ██████████████████████████              40`)
}

func TestSankeyOrderFollowsTheFlow(t *testing.T) {
	s, err := parseSankey("sankey\nB,C,1\nA,B,1\nD,E,1\nE,D,1")
	if err != nil {
		t.Fatal(err)
	}
	order := ""
	for _, i := range s.sourcesInFlowOrder() {
		order += s.nodes[i].name
	}
	if order != "ABDE" {
		t.Errorf("got %s", order)
	}
}

func TestSankeyRefused(t *testing.T) {
	checkRefused(t, map[string]string{
		"no flows":            "sankey",
		"two columns":         "sankey\na,b",
		"four columns":        "sankey\na,b,1,2",
		"not a number":        "sankey\na,b,lots",
		"negative":            "sankey\na,b,-1",
		"open quote":          "sankey\n\"a,b,1",
		"a quote in the name": "sankey\na \"b\",c,1",
		"no source":           "sankey\n,b,1",
	})
}

func TestSankeyTotalsFitNarrowPanes(t *testing.T) {
	const name = "a fairly long descriptive name that keeps going"
	checkAtEveryWidth(t, "totals", "sankey\n"+name+",out,123456789.123\n"+name+",b,1", name, "123456789.123")
}

func BenchmarkSankey(b *testing.B) { benchmarkExample(b, "sankey/comment.mmd") }

func TestSankeyExamples(t *testing.T) {
	checkExamplesAtEveryWidth(t, "sankey", func(t *testing.T, src string) []string {
		s, err := parseSankey(src)
		if err != nil {
			t.Fatal(err)
		}
		texts := []string{s.title}
		for _, n := range s.nodes {
			texts = append(texts, n.name)
		}
		for _, l := range s.links {
			if s.values {
				texts = append(texts, l.text)
			}
		}
		return texts
	})
}
