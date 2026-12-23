package diagram

import (
	"strings"
	"testing"
)

func requirementTexts(src string) []string {
	var out []string
	for l := range strings.SplitSeq(src, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(l), ":")
		switch strings.ToLower(key) {
		case "id", "text", "risk", "type", "docref":
			if ok {
				out = append(out, requirementValue(value))
			}
		}
	}
	return out
}

func TestRequirementDocs(t *testing.T) {
	sweep(t, "requirement.mmd", Mermaid, requirementTexts)
}

const spec = "requirementDiagram\nrequirement login {\nid: 1\ntext: a user can sign in\nrisk: high\nverifymethod: test\n}\nelement form {\ntype: page\n}\nform - satisfies -> login"

func TestRequirementFeatures(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "a requirement and what satisfies it", src: spec, shows: []string{"«requirement»", "login", "verify  test", "«element»", "«satisfies»", "▼"}},
		{name: "a relation written backwards", src: "requirementDiagram\nelement a {\n}\nelement b {\n}\na <- traces - b\ndirection LR", shows: []string{"b     ├┄┄┄╴«traces»╶┄┄▶│     a"}},
		{name: "containment", src: "requirementDiagram\nrequirement a {\n}\nrequirement b {\n}\na - contains -> b", shows: []string{"⊕", "«contains»"}},
		{name: "classes on a definition", src: "requirementDiagram\nrequirement a:::hot {\nid: 1\n}\nclassDef hot fill:#f00", hides: []string{":::", "hot"}},
		{name: "a long text wraps", src: "requirementDiagram\nrequirement a {\ntext: " + strings.Repeat("long ", 30) + "\n}", shows: []string{"text  long long"}},
		{name: "a name nobody defined", src: "requirementDiagram\nrequirement a {\n}\na - traces -> b", refusal: "nothing called"},
		{name: "a risk that is not one", src: "requirementDiagram\nrequirement a {\nrisk: huge\n}", refusal: "a risk can't be"},
		{name: "a field that does not belong", src: "requirementDiagram\nelement a {\nrisk: low\n}", refusal: "can't read"},
		{name: "a relation that does not exist", src: "requirementDiagram\nelement a {\n}\na - likes -> a", refusal: "can't read"},
		{name: "a block that never closes", src: "requirementDiagram\nrequirement a {\nid: 1", refusal: "closing"},
		{name: "a name defined twice", src: "requirementDiagram\nelement a {\n}\nelement a {\n}", refusal: "twice"},
	})
}

func BenchmarkRequirement(b *testing.B) {
	benchmark(b, Mermaid, spec)
}
