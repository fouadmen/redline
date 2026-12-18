package review

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"redline/internal/mdparse"
)

func TestLint(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "other file.md"), []byte("# There\n<a id=\"spot\"></a>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := strings.Join([]string{
		"# One",
		"### Jump",
		"[ok](other%20file.md#there) [ok](other%20file.md#spot) [ok](#one) [ok](https://x.y/z)",
		"[a](gone.md) [b](other%20file.md#nope) [c](#nope)",
		"",
		"# Two",
		"TODO write this, not `TODO` in code, by <date> or <br> <file, line>",
		"",
		"![](x.png)",
		"",
		"| a | b |",
		"|---|---|",
		"| `x|y` | z |",
		"",
		"```",
		"TODO",
	}, "\n")
	got := ""
	for _, f := range Lint(filepath.Join(dir, "a.md"), mdparse.Parse(src)) {
		got += fmt.Sprintf("%d %s\n", f.Line, f.Msg)
	}
	want := `2 heading jumps from level 1 to 3
4 link to a missing file: gone.md
4 link to a missing heading: other%20file.md#nope
4 link to a missing heading: #nope
6 second top-level heading, the first is on line 1
7 TODO left in the text
7 GitHub hides <date>, it looks like an HTML tag
9 image without alt text
9 link to a missing file: x.png
13 row has 3 cells, the header has 2. Write a literal pipe as \|
15 code fence is never closed
`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
