package diagram

import (
	"regexp"
	"strings"
	"testing"
)

func c4Texts(src string) []string {
	var out []string
	for l := range strings.SplitSeq(src, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "Update") {
			continue
		}
		for _, m := range regexp.MustCompile(`(\$\w+=)?"([^"]*)"`).FindAllStringSubmatch(l, -1) {
			if m[1] == "" {
				out = append(out, label(m[2]))
			}
		}
	}
	return out
}

func TestC4Docs(t *testing.T) {
	sweep(t, "c4.mmd", Mermaid, c4Texts)
}

const bank = "C4Context\ntitle Bank\nPerson(u, \"Customer\", \"Uses the bank\")\nEnterprise_Boundary(b, \"Bank\") {\n System(s, \"Core\")\n}\nRel(u, s, \"Pays with\", \"HTTPS\")"

func TestC4Features(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "elements boundaries and relations", src: bank, shows: []string{"Bank", "«person»", "Customer", "─ Bank [enterprise] ─", "Pays with", "[HTTPS]", "▼"}},
		{name: "external databases", src: "C4Context\nSystemDb_Ext(d, \"Ledger\")", shows: []string{"«external system db»", "┄"}},
		{name: "a relation pointing back", src: "C4Context\nSystem(a, \"A\")\nSystem(b, \"B\")\nRel_Back(a, b, \"reads\")", shows: []string{"│     B     │\n└─────┬─────┘\n      │\n    reads\n      ▼\n┌───────────┐\n│ «system»  │\n│     A     │"}},
		{name: "a dynamic diagram numbers its steps", src: "C4Dynamic\nSystem(a, \"A\")\nSystem(b, \"B\")\nRel(a, b, \"first\")\nRel(b, a, \"second\")", shows: []string{"1. first", "2. second"}},
		{name: "a brace on its own line", src: "C4Deployment\nDeployment_Node(n, \"Host\", \"Linux\")\n{\nContainer(c, \"Api\", \"Go\")\n}", shows: []string{"Host [Linux]", "[Go]"}},
		{name: "named arguments", src: "C4Context\nSystem(a, $descr=\"the core\", $label=\"Core\")", shows: []string{"Core", "the core"}},
		{name: "a relation to nothing", src: "C4Context\nSystem(a, \"A\")\nRel(a, z, \"x\")", refusal: "not there"},
		{name: "an unknown statement", src: "C4Context\nSpaceship(a, \"A\")", refusal: "no C4 statement"},
		{name: "a missing bracket", src: "C4Context\nSystem(a, \"A\"", refusal: "closing"},
		{name: "a boundary without a brace", src: "C4Context\nBoundary(a, \"A\")\nSystem(s, \"S\")", refusal: "needs a `{`"},
		{name: "a boundary never closed", src: "C4Context\nBoundary(a, \"A\") {\nSystem(s, \"S\")", refusal: "no closing"},
		{name: "a stray brace", src: "C4Context\n}", refusal: "without a boundary"},
	})
}

func BenchmarkC4(b *testing.B) {
	benchmark(b, Mermaid, bank)
}
