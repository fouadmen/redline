package diagram

import "testing"

func TestERDocs(t *testing.T) {
	sweep(t, "er.mmd", Mermaid, nil)
	lostFromModel(t, "er.mmd")
}

func TestERFeatures(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "cardinality in words", src: "erDiagram\nCAR 1 to zero or more DRIVER : allows", shows: []string{"1", "allows", "0..n"}},
		{name: "no spaces around the relation", src: "erDiagram\nid1||--||id2 : label", shows: []string{"id1", "id2", "label"}},
		{name: "a name ending in o", src: "erDiagram\nPhoto|o--o{Video : has", shows: []string{"Photo", "Video", "0..1", "0..n"}},
		{name: "cardinality reads from the left across", src: "erDiagram\ndirection LR\nA ||--o{ B : has", shows: []string{"1 has 0..n"}},
		{name: "cardinality follows a right to left graph", src: "erDiagram\ndirection RL\nA ||--o{ B : has", shows: []string{"0..n has 1"}},
		{name: "a subgraph", src: "erDiagram\nsubgraph sales [Sales side]\nORDER\nend\nsales ||--|| CAR : ships", shows: []string{"Sales side", "ORDER", "ships"}},
		{name: "classes on relation ends", src: "erDiagram\nA o{--|| B:::hot : has\nclassDef hot fill:#f00", shows: []string{"A", "B"}, hides: []string{":::", "hot"}},
		{name: "a block on one line", src: "erDiagram\nCAR { string make PK, FK \"why\" int year }", shows: []string{"make", "PK,FK why", "year"}},
		{name: "a relation with itself", src: "erDiagram\nBOSS ||--o{ BOSS : manages", shows: []string{"↻ 1 manages 0..n"}},
		{name: "a block that never closes", src: "erDiagram\nCAR {\nstring make", refusal: "closing"},
		{name: "words that are not a relation", src: "erDiagram\nCAR drives fast", refusal: "can't read"},
	})
}
