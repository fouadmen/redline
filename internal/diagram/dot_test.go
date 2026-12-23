package diagram

import (
	"strings"
	"testing"
)

func TestDotDocs(t *testing.T) {
	sweep(t, "dot.dot", Dot, nil)
}

const pipeline = `digraph pipeline {
  rankdir=LR
  node [shape=box]
  // stages
  fetch -> build -> {test lint} -> ship [color="#ff0000"]
  subgraph cluster_ci { label="CI"; build; test; lint }
}`

func TestDotFeatures(t *testing.T) {
	features(t, Dot, []feature{
		{name: "a chain into a set", src: pipeline, shows: []string{"fetch", "build", "test", "lint", "ship", "─ CI ─"}},
		{name: "an undirected graph has no arrows", src: "graph { a -- b -- c }", shows: []string{"a", "b", "c"}, hides: []string{"▼", "▶"}},
		{name: "a strict graph joins double edges", src: "strict graph { a -- b\na -- b [label=once]\nb -- a }", shows: []string{"once"}},
		{name: "default attributes", src: "digraph { node [shape=box]; a; node [shape=circle]; b }", shows: []string{"┌───┐", "( b )"}},
		{name: "comments of every kind", src: "# top\ndigraph { /* a\nblock */ a -> b // end\n}", hides: []string{"top", "block", "end"}},
		{name: "quoted names joined with plus", src: "digraph { \"long \" + \"name\" -> \"a \\\"q\\\"\" }", shows: []string{"long name", `a "q"`}},
		{name: "label escapes", src: `digraph G { n [label="\N in \G\nsecond"] }`, shows: []string{"n in G", "second"}},
		{name: "a graph label is the title", src: `digraph { label="The plan"; a }`, shows: []string{"The plan"}},
		{name: "edge end labels", src: `digraph { a -> b [taillabel="1" headlabel="many" label="has"] }`, shows: []string{"1", "has", "many"}},
		{name: "a record with ports", src: `digraph { node [shape=record]; a [label="<l> left|<r> right"]; a:l -> b; a:r -> c }`, shows: []string{"│ left  │ right │", "╰───┬───┴───┬───╯"}},
		{name: "an edge to itself", src: "digraph { a -> a [label=again] }", shows: []string{"↻ again"}},
		{name: "a record edge to itself", src: `digraph { a [shape=record,label="x|y"]; a -> a [label=again] }`, shows: []string{"↻ again"}},
		{name: "an invisible node takes its room", src: "digraph { a -> b [style=invis]; b [style=invis] }", shows: []string{"a"}, hides: []string{"b"}},
		{name: "back arrows", src: "digraph { a -> b [dir=back] }", shows: []string{"▲"}},
		{name: "several graphs", src: "digraph { a }\ngraph { b }", shows: []string{"a", "b"}},
		{name: "an arrow in an undirected graph", src: "graph { a -> b }", refusal: "joins nodes with --"},
		{name: "a line in a digraph", src: "digraph { a -- b }", refusal: "joins nodes with ->"},
		{name: "an open quote", src: "digraph { \"a }", refusal: "quote is not closed"},
		{name: "an open comment", src: "digraph { /* a }", refusal: "comment is not closed"},
		{name: "an open brace", src: "digraph { a", refusal: "expected `}`"},
		{name: "not a graph", src: "flowchart LR", refusal: "starts with"},
		{name: "nothing", src: "   ", refusal: "empty"},
		{name: "an empty graph", src: "digraph {}", refusal: "empty"},
		{name: "a rankdir that does not exist", src: "digraph { rankdir=XY; a }", refusal: "no rankdir"},
		{name: "an open record", src: `digraph { a [shape=record,label="{x"] }`, refusal: "not closed"},
		{name: "too many nodes", src: "digraph {" + strings.Repeat(" a", 1) + manyNodes(maxDotNodes+1) + "}", refusal: "too big"},
	})
}

func manyNodes(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(" n")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteByte(byte('a' + i%26))
		b.WriteByte(byte('a' + i/26%26))
		b.WriteByte(byte('a' + i/676))
	}
	return b.String()
}

func TestDotColors(t *testing.T) {
	for name, want := range map[string]uint32{
		"red": 0xff0000, "green": 0x00ff00, "gray50": 0x7f7f7f, "#102030": 0x102030, "#10203040": 0x102030,
		"0.0 1.0 1.0": 0xff0000, "0.33333333,1.0,1.0": 0x00ff00, "red:blue": 0xff0000, "/x11/forestgreen": 0x228b22,
	} {
		if got := dotColor(name); got != want|RGBFlag {
			t.Errorf("%q is %06x, want %06x", name, got&0xffffff, want)
		}
	}
	for _, unknown := range []string{"", "transparent", "invis", "no such color"} {
		if got := dotColor(unknown); got != 0 {
			t.Errorf("%q gave a color %06x", unknown, got)
		}
	}
}

func TestDotSetsCellColors(t *testing.T) {
	c, err := Dot(`digraph { a [style=filled fillcolor="#112233" color="#445566"] }`, 80)
	if err != nil {
		t.Fatal(err)
	}
	corner, inside := c.at(0, 0), c.at(1, 1)
	if corner.Bg != 0x445566|RGBFlag || inside.Bg != 0x112233|RGBFlag || inside.Tint <= NoTint {
		t.Fatalf("border %x, inside %x tint %d", corner.Bg, inside.Bg, inside.Tint)
	}
}

func FuzzDot(f *testing.F) {
	f.Add(pipeline, 60)
	f.Add("strict graph g { a -- b -- {c d}\n c:e:n -- a }", 40)
	f.Add(`digraph { node [shape=record]; a [label="<p> x|{y|<q> z}"]; a:p -> a:q [minlen=3 dir=both] }`, 80)
	f.Add(`digraph { a [shape=none label=<<table><tr><td port="p">x<br/>y</td></tr></table>>]; a:p -> a }`, 80)
	f.Add("digraph { subgraph cluster_a { subgraph cluster_b { x } style=filled } x -> y [style=invis] rankdir=BT }", 20)
	f.Fuzz(func(t *testing.T, s string, w int) {
		if len(s) > 2000 || w < 1 || w > 300 {
			return
		}
		c, err := Dot(s, w)
		if err != nil {
			if strings.Contains(err.Error(), "too unusual") {
				t.Fatal(err)
			}
			return
		}
		if len(c.Cells) != c.W*c.H {
			t.Fatal("broken grid")
		}
	})
}

func BenchmarkDot(b *testing.B) {
	benchmark(b, Dot, pipeline)
}
