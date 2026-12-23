package diagram

import "testing"

func TestStateDocs(t *testing.T) {
	sweep(t, "state.mmd", Mermaid, nil)
	lostFromModel(t, "state.mmd")
}

func TestStateFeatures(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "a comment after a transition", src: "stateDiagram\nA --> B %% another comment", hides: []string{"comment", "%%"}},
		{name: "screen reader text", src: "stateDiagram\naccTitle: Hidden\nA --> B", hides: []string{"Hidden"}},
		{name: "a class on both ends", src: "stateDiagram\n[*] --> A:::calm\nB:::calm --> [*]", shows: []string{"A", "B"}, hides: []string{":"}},
		{name: "concurrent regions are told apart", src: "stateDiagram\nstate On {\nA --> B\n--\nC --> D\n}", shows: []string{"╌", "╎", "On"}},
		{name: "a region outside a state", src: "stateDiagram\nA --> B\n--", refusal: "only works inside"},
		{name: "a description names a composite", src: "stateDiagram\nOuter: A long name\nstate Outer {\n[*] --> in\n}\n[*] --> Outer", shows: []string{"─ A long name ─"}},
		{name: "square bracket choice", src: "stateDiagram\nstate c [[choice]]\nA --> c", shows: []string{"╱"}, hides: []string{"choice"}},
		{name: "a floating note", src: "stateDiagram\nnote \"by itself\" as N1\nA --> B", shows: []string{"by itself"}, hides: []string{"N1"}},
		{name: "a note that never ends", src: "stateDiagram\nA --> B\nnote right of A\nwords", refusal: "end note"},
		{name: "words that are not a state", src: "stateDiagram\nA --> B\nthis is not anything", refusal: "can't read"},
	})
}
