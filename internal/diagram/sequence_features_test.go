package diagram

import (
	"strings"
	"testing"
)

func sequenceTexts(src string) []string {
	var out []string
	for l := range strings.SplitSeq(src, "\n") {
		l = strings.TrimSpace(l)
		head, text, ok := strings.Cut(l, ":")
		word, rest, _ := strings.Cut(l, " ")
		at, _ := findArrow(head)
		switch {
		case ok && (at > 0 || strings.EqualFold(word, "note")):
			out = append(out, label(text))
		case word == "participant" || word == "actor":
			if _, alias, ok := strings.Cut(rest, " as "); ok {
				out = append(out, label(alias))
			}
		case word == "loop" || word == "alt" || word == "opt" || word == "par" || word == "critical" || word == "break" || word == "else" || word == "and" || word == "option":
			out = append(out, label(rest))
		}
	}
	return out
}

func TestSequenceDocs(t *testing.T) {
	sweep(t, "sequence.mmd", Mermaid, sequenceTexts)
}

func TestSequenceFeatures(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "a title", src: "sequenceDiagram\ntitle Signing in\nA->>B: hi", shows: []string{"Signing in"}},
		{name: "a type and an alias in the data", src: "sequenceDiagram\nparticipant D@{ \"type\": \"database\", \"alias\": \"Users\" }\nD->>D: scan", shows: []string{"Users", "«database»"}},
		{name: "a box with a colour and a name", src: "sequenceDiagram\nbox Aqua Back office\nparticipant A\nend\nA->>B: hi", shows: []string{"Back office"}},
		{name: "a created participant starts later", src: "sequenceDiagram\nA->>B: one\ncreate participant C\nB->>C: two", shows: []string{"two", "▶┤ C"}},
		{name: "a destroyed participant ends", src: "sequenceDiagram\nA->>B: one\ndestroy B\nA-xB: bye", shows: []string{"✕"}},
		{name: "create without a message", src: "sequenceDiagram\ncreate participant C", refusal: "need a message"},
		{name: "create with a message to someone else", src: "sequenceDiagram\ncreate participant C\nA->>B: x", refusal: "must go to it"},
		{name: "a half arrow", src: "sequenceDiagram\nA-|\\B: up\nB-|/A: down", shows: []string{"⇀", "↽"}},
		{name: "a half arrow drawn at its source", src: "sequenceDiagram\nA/|-B: back", shows: []string{"├↼"}},
		{name: "a central connection", src: "sequenceDiagram\nA->>()B: in", shows: []string{"○"}, hides: []string{"()"}},
		{name: "numbering from a start by a step", src: "sequenceDiagram\nautonumber 10 5\nA->>B: x\nB->>A: y", shows: []string{"10. x", "15. y"}},
		{name: "a long frame title", src: "sequenceDiagram\ncritical Establish a connection to the database\nA->>B: c\nend", shows: []string{"Establish", "database"}, hides: []string{"…"}},
		{name: "statements on one line", src: "sequenceDiagram\nA->>B: I #9829; you; B->>A: ok", shows: []string{"I ♥ you", "ok"}},
		{name: "a wrap hint is not text", src: "sequenceDiagram\nA->>B:wrap: words", shows: []string{"words"}, hides: []string{"wrap"}},
		{name: "an else outside a block", src: "sequenceDiagram\nA->>B: x\nelse later", refusal: "outside a block"},
		{name: "a loop that never ends", src: "sequenceDiagram\nloop daily\nA->>B: x", refusal: "no `end`"},
		{name: "an unknown line", src: "sequenceDiagram\nA->>B: x\nsomething else entirely", refusal: "can't read"},
	})
}
