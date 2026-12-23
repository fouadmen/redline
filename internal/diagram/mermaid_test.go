package diagram

import (
	"strings"
	"testing"
	"unicode"
)

func TestDrawings(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"a choice", "graph TD\nA[Start] --> B{Ok?}\nB -->|yes| C(Done)\nB -- no --> A", `
┌───────┐
│ Start │
└───┬───┘
    │ ▲
    │ ╰───╮
    │    no
    │ ╭───╯
    ▼ │
╱─────┴─╲
│  Ok?  │
╲───┬───╱
    │
   yes
    ▼
╭───────╮
│ Done  │
╰───────╯`},
		{"across", "flowchart LR; A-->B; B-.->C[(db)]", `
                  ╭─────╮
┌───┐    ┌───┐    ├─────┤
│ A ├───▶│ B ├┄┄┄▶│ db  │
└───┘    └───┘    │     │
                  ╰─────╯`},
		{"tables", "erDiagram\nA ||--o{ B : has\nA {\nint id PK\n}", `
┌─────────────┐
│      A      │
├─────────────┤
│ int  id  PK │
└──────┬──────┘
       │
       1
      has
     0..n
       │
     ┌─┴─┐
     │ B │
     └───┘`},
		{"activation and alternatives", "sequenceDiagram\nactivate A\nalt ok\nA<<->>B: ask\nelse no\nB--xA: fail\nend\ndeactivate A", `
    ┌───┐   ┌───┐
    │ A │   │ B │
    └─┬─┘   └─┬─┘
      ┆       ┆
  ╭─ alt  ok ───────╮
  │   ┃       ┆     │
  │   ┃  ask  ┆     │
  │   ├◀─────▶┆     │
  ├╌ no ╌╌╌╌╌╌╌╌╌╌╌╌┤
  │   ┃       ┆     │
  │   ┃ fail  ┆     │
  │   ┃✕┄┄┄┄┄┄┤     │
  ╰─────────────────╯
      ┆       ┆
    ┌─┴─┐   ┌─┴─┐
    │ A │   │ B │
    └───┘   └───┘`},
		{"cycle through a titled group", "graph TD\nsubgraph cluster[Wide group title]\nA-->B\nA-->C\nend\nB-->D\nC-->D\nD-->A", `
╭─ Wide group title ─╮
│                    │
│           ┌───┐    │
│           │ A │    │
│           └┬──┘    │
│            │ ▲     │
│      ╭─────┤ ╰────────╮
│      ▼     ▼       │  │
│   ┌───┐   ┌───┐    │  │
│   │ B │   │ C │    │  │
│   └─┬─┘   └─┬─┘    │  │
│     │       │      │  │
╰─────│───────│──────╯  │
      ╰─────╮ │ ╭───────╯
            ▼ ▼ │
           ┌────┴┐
           │  D  │
           └─────┘`},
		{"a conversation", "sequenceDiagram\nA->>B: hi\nB-->>A: yo", `
┌───┐  ┌───┐
│ A │  │ B │
└─┬─┘  └─┬─┘
  ┆      ┆
  ┆  hi  ┆
  ├─────▶┆
  ┆      ┆
  ┆  yo  ┆
  ┆◀┄┄┄┄┄┤
  ┆      ┆
┌─┴─┐  ┌─┴─┐
│ A │  │ B │
└───┘  └───┘`},
		{"a line that changes sides of a group", "graph TD\nA-->B\nA-->C\nsubgraph g\nB-->D\nend\nC-->D\nA-->E\nD-->E", `
               ┌───┐
               │ A │
               └─┬─┘
                 │
        ╭────────┼─────╮
╭─ g ───│───╮    │     │
│       ▼   │    ▼     │
│    ┌───┐  │  ┌───┐   │
│    │ B │  │  │ C │   │
│    └┬──┘  │  └─┬─┘   │
│     │     │    │     │
│     │ ╭────────╯     │
│     ▼ ▼   │          │
│  ┌─────┐  │          │
│  │  D  │  │          │
│  └──┬──┘  │          │
│     │     │          │
╰─────│─────╯          │
      │ ╭──────────────╯
      ▼ ▼
   ┌─────┐
   │  E  │
   └─────┘`},
	} {
		got, err := Mermaid(c.src, 100)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if out := strings.TrimSpace(got.String()); out != strings.TrimSpace(c.want) {
			t.Errorf("%s:\n%s\nwant:%s", c.name, got, c.want)
		}
	}
}

func missing(src string, c *Canvas) string {
	lines := statements(src)
	if len(lines) == 0 {
		return ""
	}
	var g *graph
	switch kind := strings.Fields(lines[0])[0]; {
	case strings.HasPrefix(kind, "graph"), strings.HasPrefix(kind, "flowchart"):
		g, _ = parseFlow(lines)
	case strings.HasPrefix(kind, "state"):
		g, _ = parseState(lines[1:])
	case strings.HasPrefix(kind, "er"):
		g, _ = parseER(lines[1:])
	case strings.HasPrefix(kind, "class"):
		g, _ = parseClass(lines[1:])
	}
	if g == nil {
		return ""
	}
	have := map[rune]int{}
	for _, r := range c.String() {
		have[r]++
	}
	out := ""
	need := func(s string) {
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				if have[r]--; have[r] == -1 {
					out += string(r)
				}
			}
		}
	}
	groups := map[string]bool{}
	for _, c := range g.clusters {
		groups[c.id] = true
	}
	for _, n := range g.nodes {
		standIn := groups[n.id] && n.label == n.id
		if n.shape != start && n.shape != end && !standIn {
			need(n.label)
		}
		for _, r := range n.rows {
			need(r.lead + r.text + r.tail)
		}
	}
	for _, e := range g.edges {
		if !e.hidden && e.from != e.to {
			need(e.label + e.fromText + e.toText)
		}
	}
	for _, c := range g.clusters {
		need(c.title)
	}
	return out
}

func FuzzMermaid(f *testing.F) {
	for _, s := range []string{
		"graph TD\nA-->B & C\nsubgraph x[One]\nB-->D\nend\nD-->A",
		"flowchart LR\nsubgraph a\nsubgraph b\nX\nend\nY\nend\nX-->Z-->Y-->X", "graph TD\nA-->A\nA---oB\nA<-->C\nC~~~D",
		"sequenceDiagram\nloop x\nA->>A: self\nalt y\nA-xB: no\nelse\nB->>C: z\nend\nend\nNote over A,C: hm",
		"erDiagram\nA ||--o{ B : x\nB }|..|{ C : y\nA {\nint a PK \"why\"\n}", "stateDiagram-v2\n[*] --> A\nstate A {\n[*] --> b\nb --> [*]\n}\nA --> [*]",
		"classDiagram\nA <|-- B\nA : +x()\nclass C{\n+y int\n}", "pie title x\n\"a\" : 3", "mindmap\n root((x))\n  a\n   b\n  c",
	} {
		f.Add(s, 60)
	}
	for _, s := range graphSeeds {
		f.Add(s, 60)
	}
	f.Fuzz(func(t *testing.T, s string, w int) {
		if len(s) > 2000 || w < 1 || w > 300 {
			return
		}
		c, err := Mermaid(s, w)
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

func TestGroupedEdgeLabels(t *testing.T) {
	for _, direction := range []string{"TD", "LR"} {
		c, err := Mermaid("graph "+direction+"\nsubgraph group\nA-->B-->C\nend\nA-->|even|C", 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, label := range []string{"group", "A", "B", "C", "even"} {
			if strings.Count(c.String(), label) != 1 {
				t.Errorf("%s lost or repeated %q\n%s", direction, label, c)
			}
		}
	}
}
