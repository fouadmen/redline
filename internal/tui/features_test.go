package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func screenHas(t *testing.T, m *model, wanted ...string) {
	t.Helper()
	screen := view(m)
	for _, w := range wanted {
		if !strings.Contains(screen, w) {
			t.Fatalf("missing %q on the screen:\n%s", w, screen)
		}
	}
}

func screenLacks(t *testing.T, m *model, unwanted ...string) {
	t.Helper()
	screen := view(m)
	for _, w := range unwanted {
		if strings.Contains(screen, w) {
			t.Fatalf("unexpected %q on the screen:\n%s", w, screen)
		}
	}
}

func TestDetailsOpenAndClose(t *testing.T) {
	m := open(t, "<details>\n<summary>More</summary>\n\nsecret text\n\n</details>\n\nafter\n")
	screenHas(t, m, "▸ More", "after")
	screenLacks(t, m, "secret")
	press(m, "enter")
	screenHas(t, m, "▾ More", "│ secret text")
	press(m, "enter")
	screenLacks(t, m, "secret")
}

func TestSectionsFold(t *testing.T) {
	m := open(t, "# Top\n\nintro\n\n## One\n\nfirst\n\n### Deep\n\ndeeper\n\n## Two\n\nsecond\n")
	press(m, "]", "enter")
	screenLacks(t, m, "first", "deeper")
	screenHas(t, m, "One", "Two", "second")
	press(m, "enter", "Z")
	screenLacks(t, m, "first", "second")
	screenHas(t, m, "intro")
	press(m, "Z")
	screenHas(t, m, "first", "deeper", "second")
}

func TestSearchOpensFolds(t *testing.T) {
	m := open(t, "# A\n\nword\n\n<details>\n<summary>More</summary>\n\nhidden word\n\n</details>\n\n## B\n\nword\n")
	press(m, "/", "word", "enter")
	screenHas(t, m, "/word 1 of 3")
	press(m, "n")
	screenHas(t, m, "hidden word", "/word 2 of 3")
	press(m, "n", "n")
	screenHas(t, m, "/word 1 of 3", "Back around to the first match")
	press(m, "N")
	screenHas(t, m, "/word 3 of 3")
}

func TestFootnotes(t *testing.T) {
	m := open(t, "A claim[^why] and[^more].\n\n"+strings.Repeat("filler\n\n", 40)+"[^why]: Because of *this*.\n\n[^more]: More.\n")
	screenHas(t, m, "claim¹ and²")
	press(m, "p")
	screenHas(t, m, "Note why: Because of this.")
	press(m, "enter")
	screenHas(t, m, "Note why", "Because of this.")
	press(m, "enter")
	if m.text(m.selected()) != "[^why]: Because of *this*." {
		t.Fatalf("at %q", m.text(m.selected()))
	}
	press(m, "esc")
	if m.current().start != 1 {
		t.Fatal("esc should return to the text")
	}
}

func TestPeekShowsAnotherFile(t *testing.T) {
	m := open(t, "See [other](other.md#b).\n")
	press(m, "p")
	screenHas(t, m, "other file")
	if press(m, "esc"); m.glance != nil || filepath.Base(m.path) != "doc.md" {
		t.Fatal("peeking must not leave the page")
	}
	press(m, "p", "enter")
	if filepath.Base(m.path) != "other.md" {
		t.Fatal("enter should go there")
	}
}

func TestWikiLink(t *testing.T) {
	m := open(t, "See [[Other#B]].\n")
	t.Chdir(filepath.Dir(m.path))
	c := m.follow("wiki:Other#B")
	if after := c(); after != nil {
		after(m)
	}
	if filepath.Base(m.path) != "other.md" {
		t.Fatalf("at %s: %s", m.path, m.msg)
	}
	c = m.follow("wiki:Nowhere")
	if after := c(); after != nil {
		after(m)
	}
	if !strings.Contains(m.msg, "no page called Nowhere") {
		t.Fatal(m.msg)
	}
}

func TestListingLooks(t *testing.T) {
	m := open(t, "```js title=\"app.js\" {2} showLineNumbers\none\ntwo\nthree // [!code ++]\n```\n")
	screenHas(t, m, "app.js", "1 one", "▎2 two", "+3 three")
	screenLacks(t, m, "[!code", "```")
	if got := m.selectedForClipboard(); got != "one\ntwo\nthree // [!code ++]" {
		t.Fatalf("copied %q", got)
	}
}

func TestCSVIsATable(t *testing.T) {
	m := open(t, "```csv\nname,role\nAda,\"Engineer, first\"\n```\n")
	screenHas(t, m, "name  role", "Ada   Engineer, first")
	press(m, "j")
	if m.current().start != 3 {
		t.Fatalf("the row is on line %d", m.current().start)
	}
}

func TestComponentsInMDX(t *testing.T) {
	m := open(t, "x")
	path := filepath.Join(filepath.Dir(m.path), "page.mdx")
	writeFile(t, path, "import {Tabs} from 'x'\n\nexport const n = 3\n\n<Tabs>\n  <TabItem label=\"npm\">\n    Use **npm**.\n  </TabItem>\n</Tabs>\n\nThere are {n}. {/* hidden */}\n\n<Chart data={[1]} />\n")
	if err := m.open(path, 0); err != nil {
		t.Fatal(err)
	}
	screenHas(t, m, "▸ 1 import", "▪ npm", "│ Use npm.", "There are 3.", "‹Chart› data={[1]}")
	screenLacks(t, m, "hidden", "TabItem", "from 'x'")
	press(m, "g", "enter")
	screenHas(t, m, "▾ 1 import", "import {Tabs} from 'x'")
}

func TestEveryWidthAndTheme(t *testing.T) {
	src := "<div align=\"center\">\n\n# Title\n\n</div>\n\n> [!TIP]\n> - a\n>   ```sh\n>   " + strings.Repeat("long ", 30) + "\n>   ```\n\nTerm\n: meaning\n\n[^1]: note\n\n```csv\na,b\n1,2\n```\n\n[TOC]\n\n<table><tr><td>x</td><td>" + strings.Repeat("wide ", 30) + "</td></tr></table>\n\nx[^1] <kbd>K</kbd> ==m==\n"
	m := open(t, src)
	for _, theme := range themes {
		m.look.Theme = theme.name
		m.useTheme()
		for w := 24; w < 180; w += 7 {
			m.resize(w, 30)
			check(t, m, theme.name)
			for i := range m.items {
				if drawn, measured := len(m.linesOf(i)), m.items[i].height(); drawn != measured {
					t.Fatalf("%s at %d: line %d draws %d rows but measures %d", theme.name, w, m.items[i].start, drawn, measured)
				}
			}
		}
	}
}

func TestFindInAllFiles(t *testing.T) {
	m := open(t, "# Doc\n\nNothing here\n")
	t.Chdir(filepath.Dir(m.path))
	press(m, "F")
	screenHas(t, m, "Find in all files", "Type to search every file")
	press(m, "Other", "space", "FILE")
	work(m)
	screenHas(t, m, "other file", "other.md:3")
	press(m, "enter")
	if filepath.Base(m.path) != "other.md" || m.current().start != 3 {
		t.Fatalf("at %s:%d", m.path, m.current().start)
	}
	press(m, "esc")
	if filepath.Base(m.path) != "doc.md" {
		t.Fatal("esc should go back")
	}
}

func TestActionsByName(t *testing.T) {
	m := open(t, sample)
	press(m, ":", "outline", "enter")
	if m.pick == nil || m.pick.title != "Outline" {
		t.Fatal("the outline should open")
	}
}

func TestTableOnTheWholeScreen(t *testing.T) {
	m := open(t, "| name | size | note |\n|---|---|---|\n| b | 10 | "+strings.Repeat("long ", 30)+"|\n| a | 9 | x |\n| c | 1,000 | |\n")
	press(m, "j", "enter", "l", "s")
	view(m)
	rowsInOrder := func() string {
		var names []string
		for i := range m.grid.order {
			names = append(names, m.grid.cell(i, 0))
		}
		return strings.Join(names, " ")
	}
	if got := rowsInOrder(); got != "a b c" {
		t.Fatalf("by number: %s", got)
	}
	screenHas(t, m, "size ▲", "row 2 of 3, column 2 of 3")
	if press(m, "s"); rowsInOrder() != "c b a" {
		t.Fatalf("descending: %s", rowsInOrder())
	}
	if press(m, "s"); rowsInOrder() != "b a c" {
		t.Fatalf("as written: %s", rowsInOrder())
	}
	press(m, "l")
	screenHas(t, m, "…", "note  long long")
	for w := 24; w < 200; w += 11 {
		m.resize(w, 16)
		check(t, m, "table")
	}
	if press(m, "esc"); m.grid != nil {
		t.Fatal("esc should close it")
	}
}

func TestPresentation(t *testing.T) {
	m := open(t, "# Talk\n\nhello\n\n---\n\n## Second\n\n- point\n\n---\n\nThe end\n")
	press(m, "P")
	screenHas(t, m, "Talk", "hello", "1 of 3")
	screenLacks(t, m, "Second")
	press(m, "space")
	screenHas(t, m, "Second", "• point", "2 of 3")
	press(m, "G")
	screenHas(t, m, "The end", "3 of 3")
	for w := 24; w < 160; w += 9 {
		m.resize(w, 12)
		check(t, m, "slides")
	}
	if press(m, "esc"); m.slides != nil {
		t.Fatal("esc should leave")
	}
}

func TestPresentationByHeadings(t *testing.T) {
	m := open(t, "---\ntitle: x\n---\n\n# One\n\na\n\n## Two\n\nb\n\n### Part\n\nc\n")
	press(m, "P", "l")
	screenHas(t, m, "Two", "Part", "2 of 2")
}

func TestWhatLinksHere(t *testing.T) {
	m := open(t, "# Doc\n\n[one](other.md) and [[Other]]\n")
	folder := filepath.Dir(m.path)
	t.Chdir(folder)
	if err := m.open(filepath.Join(folder, "other.md"), 0); err != nil {
		t.Fatal(err)
	}
	c := m.findBacklinks()
	c()(m)
	screenHas(t, m, "What links here", "one and Other", "doc.md:3")
	press(m, "enter")
	if filepath.Base(m.path) != "doc.md" || m.current().start != 3 {
		t.Fatalf("at %s:%d", m.path, m.current().start)
	}
}

func TestFormulas(t *testing.T) {
	m := open(t, "Energy is $E = mc^2$ here, but $5 and $10 are prices.\n\n$$\n\\frac{a+b}{2}\n$$\n\n```math\n\\sqrt{x}\n```\n\n$$\n\\unknowncommand{x}\n$$\n")
	screenHas(t, m, "E = mc²", "$5 and $10", "a + b", "─────", "√x", "shown as text", "\\unknowncommand")
	screenLacks(t, m, "\\frac", "\\sqrt")
	press(m, "/", "frac")
	screenHas(t, m, "\\frac{a+b}{2}")
	press(m, "esc")
	for w := 24; w < 120; w += 5 {
		m.resize(w, 40)
		check(t, m, "formulas")
	}
}

func TestTabsInSourceAndCode(t *testing.T) {
	m := open(t, "```go\nfunc f() {\n\treturn\n}\n```\n")
	screenHas(t, m, "    return")
	press(m, "v")
	screenHas(t, m, "3      return")
	screenLacks(t, m, "\ufffd")
	writeFile(t, m.path, "```go\nfunc f() {\n\treturn 1\n}\n```\n")
	m.docMod = m.docMod.Add(-1)
	m.refresh()
	press(m, "v", "D")
	screenLacks(t, m, "\ufffd")
}

func TestLongListingDrawsInParts(t *testing.T) {
	var code strings.Builder
	for i := range 3 * linesInLongListing {
		switch i % 700 {
		case 10:
			code.WriteString("/* a comment that goes on\n")
		case 300:
			code.WriteString("until here */ let x = 1\n")
		case 400:
			code.WriteString("let text = \"" + strings.Repeat("long ", 40) + "\"\n")
		default:
			fmt.Fprintf(&code, "const n%d = %d\n", i, i)
		}
	}
	m := open(t, "> ```js {5} title=\"big.js\"\n> "+strings.ReplaceAll(strings.TrimSpace(code.String()), "\n", "\n> ")+"\n> ```\n")
	for _, theme := range []string{"Lapis", "Terminal"} {
		m.look.Theme = theme
		m.useTheme()
		it := &m.items[0]
		if it.long == nil {
			t.Fatal("expected a long listing")
		}
		whole := m.newRenderer().draw(it.unit)
		if len(whole) != it.rows {
			t.Fatalf("%s draws %d rows but measures %d", theme, len(whole), it.rows)
		}
		press(m, "G")
		view(m)
		work(m)
		lineAt := m.linesAt(0)
		for row, want := range whole {
			if got := lineAt(row); !slices.Equal(got.spans, want.spans) {
				t.Fatalf("%s: row %d is %q, want %q", theme, row, got.String(), want.String())
			}
		}
		if kept := len(it.long.drawnParts); kept > mostPartsKept {
			t.Fatalf("%d parts stay in memory", kept)
		}
	}
}
