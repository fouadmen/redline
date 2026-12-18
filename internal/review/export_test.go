package review

import (
	"strings"
	"testing"

	"redline/internal/mdparse"
)

func TestExport(t *testing.T) {
	d := mdparse.Parse(doc)
	r := &Review{Path: "/tmp/it's.md"}
	sug := "```\nx\n```"
	r.Add(d, 7, 7, You, "!! too vague", &sug)
	r.Add(d, 14, 15, You, "+ nice", nil).Reply("agent", "thanks")
	out := r.Export(doc, " overall fine ", r.Open())
	for _, want := range []string{
		"# Review: changes requested", "2 comments (1 blocker, 1 praise)", "\noverall fine\n",
		"## c1 · blocker · line 7", "Section: Plan › Storage", "> We keep one file", "````markdown\n```\nx\n```\n````",
		`redline resolve '/tmp/it'\''s.md' ID`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	r.Approved = Hash(doc)
	if v := r.Verdict(doc); v != "approved, with comments" {
		t.Error(v)
	}
	if v := r.Verdict(doc + "x"); v != "changes requested" {
		t.Error("an edit must void the approval, got", v)
	}
}
