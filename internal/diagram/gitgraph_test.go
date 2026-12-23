package diagram

import (
	"regexp"
	"strings"
	"testing"
)

func gitTexts(src string) []string {
	var out []string
	hidden := strings.Contains(src, "showCommitLabel: false")
	for l := range strings.SplitSeq(src, "\n") {
		words := strings.Fields(l)
		if len(words) == 0 || words[0] == "cherry-pick" {
			continue
		}
		if words[0] == "branch" && !strings.Contains(src, "showBranches: false") {
			out = append(out, strings.Trim(words[1], `"`))
		}
		for _, m := range regexp.MustCompile(`(id|tag|msg):\s*"([^"]*)"`).FindAllStringSubmatch(l, -1) {
			if m[1] == "tag" || !hidden {
				out = append(out, m[2])
			}
		}
	}
	return out
}

func TestGitGraphDocs(t *testing.T) {
	sweep(t, "gitgraph.mmd", Mermaid, gitTexts)
}

const release = "gitGraph\ncommit id: \"init\"\nbranch develop\ncommit\ncheckout main\nmerge develop tag: \"v1\""

func TestGitGraphFeatures(t *testing.T) {
	features(t, Mermaid, []feature{
		{name: "left to right by default", src: release, shows: []string{"●───┬───┬───◉", "╰─●─╯", "develop", "[v1]", "init"}},
		{name: "top to bottom", src: strings.Replace(release, "gitGraph", "gitGraph TB:", 1), shows: []string{"●──╮   init", "◉──╯   [v1]"}},
		{name: "bottom to top", src: strings.Replace(release, "gitGraph", "gitGraph BT:", 1), shows: []string{"◉──╮   [v1]", "●──╯   init"}},
		{name: "commit types", src: "gitGraph\ncommit type: REVERSE\ncommit type: HIGHLIGHT", shows: []string{"⊗", "■"}},
		{name: "a message stands in for an id", src: "gitGraph\ncommit \"first\"\ncommit msg: \"second\"", shows: []string{"first", "second"}},
		{name: "a cherry pick names its source", src: "gitGraph\ncommit\nbranch a\ncommit id: \"fix\"\ncheckout main\ncommit\ncherry-pick id: \"fix\"", shows: []string{"◇", "[cherry-pick:fix]"}},
		{name: "two forks from one commit both show", src: "gitGraph TB:\ncommit\nbranch a\nbranch b\ncommit\ncheckout a\ncommit", shows: []string{"●──┬──╮"}},
		{name: "a branch order", src: "gitGraph TB:\ncommit\nbranch late order: 3\nbranch early order: 2", shows: []string{"┆  early\n┆  ┆  late"}},
		{name: "a renamed main branch", src: "%%{init: {'gitGraph': {'mainBranchName': 'trunk'}}}%%\ngitGraph\ncommit", shows: []string{"trunk"}},
		{name: "a title", src: "gitGraph\ntitle Releases\ncommit", shows: []string{"Releases"}},
		{name: "checkout of a branch that does not exist", src: "gitGraph\ncheckout dev", refusal: "no branch"},
		{name: "a branch made twice", src: "gitGraph\nbranch a\nbranch a", refusal: "already exists"},
		{name: "a merge with itself", src: "gitGraph\ncommit\nmerge main", refusal: "itself"},
		{name: "a cherry pick of nothing", src: "gitGraph\ncommit\ncherry-pick id: \"x\"", refusal: "no commit"},
		{name: "a merge cherry pick without a parent", src: "gitGraph\ncommit\nbranch a\ncommit\nbranch b\ncommit\ncheckout a\nmerge b id: \"m\"\ncheckout main\ncherry-pick id: \"m\"", refusal: "needs a parent"},
		{name: "a type that does not exist", src: "gitGraph\ncommit type: BOLD", refusal: "no commit type"},
		{name: "an unknown statement", src: "gitGraph\nrebase main", refusal: "can't read"},
		{name: "an open quote", src: "gitGraph\ncommit id: \"x", refusal: "not closed"},
	})
}

func BenchmarkGitGraph(b *testing.B) {
	benchmark(b, Mermaid, release)
}
