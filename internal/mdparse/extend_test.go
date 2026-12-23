package mdparse

import (
	"strings"
	"testing"
)

func outline(d *Doc) string {
	var out []string
	for _, b := range d.Blocks {
		path := ""
		for _, c := range b.Path {
			switch c.Kind {
			case CItem:
				if path += "_"; c.First {
					path = path[:len(path)-1] + c.Marker
				}
			case CQuote:
				path += ">"
			case CPlain:
			default:
				name := map[ContKind]string{CCallout: "callout", CFold: "fold", CFootnote: "note", CDefinition: "def", CBox: "box"}[c.Kind]
				if c.Box != nil {
					name += ":" + c.Box.Name
					if c.Box.Closed {
						name += "-"
					}
				}
				path += "{" + name + "}"
			}
		}
		text := b.Text
		switch {
		case b.Kind == KTable:
			text = strings.Join(b.Header, "|")
			for _, r := range b.Rows {
				text += " / " + strings.Join(r, "|")
			}
		case b.Code != nil:
			text = b.Lang + ":" + strings.Join(b.Code, "\\n")
		}
		if b.Kind == KRefDef {
			text = b.Label + "=" + b.URL
		}
		if b.Center {
			text += " (centered)"
		}
		out = append(out, strings.TrimSpace(strings.TrimSpace(path+" "+b.Kind.String())+" "+strings.ReplaceAll(text, "\n", "\\n")))
	}
	return strings.Join(out, "\n")
}

func TestExtensions(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"github alert", "> [!NOTE]\n> text", "{callout:note} title\n{callout:note} paragraph text"},
		{"obsidian callout", "> [!tip]- Read *me*\n> text\n> > [!bug]\n> > in", "{fold:tip-} title Read *me*\n{fold:tip-} paragraph text\n{fold:tip-}{callout:bug} title\n{fold:tip-}{callout:bug} paragraph in"},
		{"not a callout", "> [!note](x)", "> paragraph [!note](x)"},
		{"docusaurus", ":::tip[My tip]\n\n- a\n- b\n\n:::\n\nafter", "{callout:tip} title My tip\n{callout:tip}- list item a\n{callout:tip}- list item b\n{callout:tip} hidden\nparagraph after"},
		{"nested colons", "::::info\n:::danger Stop\nx\n:::\n::::", "{callout:info} title\n{callout:info}{callout:danger} title Stop\n{callout:info}{callout:danger} paragraph x\n{callout:info}{callout:danger} hidden\n{callout:info} hidden"},
		{"vitepress", "::: details Click me\ncode\n:::", "{fold:details-} title Click me\n{fold:details-} paragraph code\n{fold:details-} hidden"},
		{"quarto", "::: {.callout-warning title=\"Look out\"}\nx\n:::", "{callout:warning} title Look out\n{callout:warning} paragraph x\n{callout:warning} hidden"},
		{"colons in text", "::: \n\n:::\n\na ::: b", "paragraph :::\nparagraph :::\nparagraph a ::: b"},
		{"mkdocs", "!!! warning \"Mind the gap\"\n    text\n\n    more\n\nout\n\n??? note\n    hidden", "{callout:warning} title Mind the gap\n{callout:warning} paragraph text\n{callout:warning} paragraph more\nparagraph out\n{fold:note-} title\n{fold:note-} paragraph hidden"},
		{"shouting", "!!! wow\nnot a box", "paragraph !!! wow\\nnot a box"},
		{"mkdocs tabs", "=== \"C\"\n    ```c\n    x\n    ```\n=== \"Go\"\n    y", "{box:tab} title C\n{box:tab} code c:x\n{box:tab} title Go\n{box:tab} paragraph y"},
		{"footnotes", "a[^1]\n\n[^1]: one\n    two\n\n    three\n\nb", "paragraph a[^1]\n{note:1} paragraph one\\ntwo\n{note:1} paragraph three\nparagraph b"},
		{"footnote with a list", "[^n]: - x\n    - y", "{note:n}- list item x\n{note:n}- list item y"},
		{"definitions", "Term\n: one\n: two\n\nOther\n\n: three\n\n    more", "term Term\n{def} paragraph one\n{def} paragraph two\nterm Other\n{def} paragraph three\n{def} paragraph more"},
		{"colon in text", "a : b\n:c", "paragraph a : b\\n:c"},
		{"math", "$$\nx^2\n$$\n\n$$ y $$\n\n\\[\nz\n\\]\n\n\\begin{align}\na&=b\n\\end{align}", `math math:x^2` + "\n" + `math math: y` + "\n" + `math math:z` + "\n" + `math math:\begin{align}\na&=b\n\end{align}`},
		{"dollars in text", "$$ is money\n\nmore", "paragraph $$ is money\nparagraph more"},
		{"contents", "[TOC]\n\n[[_TOC_]]", "contents\ncontents"},
		{"toml", "+++\ntitle = \"x\"\n+++\ntext", "front matter toml:title = \"x\"\nparagraph text"},
		{"html details", "<details>\n<summary>S <b>b</b></summary>\n\n- x\n\n</details>\n\nafter", "hidden\n{fold:details-} title S <b>b</b>\n{fold:details-}- list item x\nhidden\nparagraph after"},
		{"html details open", "<details open><summary>S</summary>text *x*</details>", "{fold:details} title S\n{fold:details} paragraph text \\*x\\*"},
		{"details around a list", "<details>\n\n- a\n- b\n\n</details>", "hidden\n{fold:details-} title Details\n{fold:details-}- list item a\n{fold:details-}- list item b\nhidden"},
		{"html header", "<div align=\"center\">\n\n# Name\n\n<img src=\"a.png\" width=10>\n\n</div>\n\nafter", "hidden\nheading Name (centered)\nparagraph <img src=\"a.png\" width=10> (centered)\nhidden\nparagraph after"},
		{"html heading", "<h1 align=\"center\">\n  <img src=\"x.svg\"><br>\n  Name\n</h1>", "hidden\nheading <img src=\"x.svg\"><br> Name (centered)\nhidden"},
		{"html list", "<ul>\n<li>one</li>\n<li>two\n<ol start=3><li>in</ol></li>\n</ul>", "hidden\n- list item one\n- list item two\n_3. list item in\nhidden"},
		{"html table", "<table>\n<tr><th>a</th><th align=right>b</th></tr>\n\n<tr><td colspan=2>1 | 2</td></tr>\n<tr><td><ul><li>x</li><li>y</li></ul></td><td>z</td></tr>\n</table>", "table a|b / 1 | 2| / • x<br>• y|z"},
		{"html code", "<pre><code class=\"language-js\">a &lt; b\n  c\n</code></pre>", "code js:a < b\\n  c"},
		{"html comment", "a\n\n<!-- secret\n\nstill -->\n\nb", "paragraph a\nhidden\nparagraph b"},
		{"comment in an item", "- <!-- x -->\n- <!-- y -->\n\n  text", "- list item\n_ hidden\n- list item text"},
		{"abbreviation", "*[HTML]: Hyper Text", "reference HTML=Hyper Text"},
	} {
		if got := outline(Parse(c.src)); got != c.want {
			t.Errorf("%s\n got: %s\nwant: %s", c.name, strings.ReplaceAll(got, "\n", "\n      "), strings.ReplaceAll(c.want, "\n", "\n      "))
		}
	}
}

func TestMDX(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"module", "import A from 'a'\nimport {B} from \"b\"\n\nexport const n = \"seven\"\n\nIt is {n}.", "module jsx:import A from 'a'\\nimport {B} from \"b\"\nmodule jsx:export const n = \"seven\"\nparagraph It is {n}."},
		{"blank line in code", "export function f() {\n\n  return 1\n}\n\nx", "module jsx:export function f() {\\n\\n  return 1\\n}\nparagraph x"},
		{"comment", "{/* note */}\n\n{1 + 1}\n\n{\"text\"}", "hidden\nexpression jsx:{1 + 1}\nparagraph text"},
		{"callout", "<Callout type=\"warning\" title=\"Hey\">\n  Some **bold** text\n\n      not code\n</Callout>", "{callout:warning} title Hey\n{callout:warning} paragraph Some **bold** text\n{callout:warning} paragraph not code\nhidden"},
		{"one line", "<Note>Mind *this*</Note>\n\n<h2 className=\"x\">Title</h2>", "{callout:note} title\n{callout:note} paragraph Mind *this*\nheading Title"},
		{"tabs", "<Tabs items={['npm', 'yarn']}>\n  <Tabs.Tab>\n    ```sh\n    npm i\n    ```\n  </Tabs.Tab>\n  <Tabs.Tab>two</Tabs.Tab>\n</Tabs>", "hidden\n{box:tab} title npm\n{box:tab} code sh:npm i\nhidden\n{box:tab} title yarn\n{box:tab} paragraph two\nhidden"},
		{"tag on several lines", "<TabItem\n  value=\"a\"\n  label=\"Apple\"\n>\n\ntext\n\n</TabItem>", "{box:tab} title Apple\n{box:tab} paragraph text\nhidden"},
		{"alone", "<Chart data={[1, 2]} />", "expression jsx:<Chart data={[1, 2]} />"},
		{"in text", "Press <Kbd>K</Kbd> or 1 < 2 {/* no */}", "paragraph Press <Kbd>K</Kbd> or 1 < 2 {/* no */}"},
		{"accordion", "<Accordion title=\"Q?\">\nA.\n</Accordion>", "{fold:details-} title Q?\n{fold:details-} paragraph A.\nhidden"},
	} {
		if got := outline(ParseFile("x.mdx", c.src)); got != c.want {
			t.Errorf("%s\n got: %s\nwant: %s", c.name, strings.ReplaceAll(got, "\n", "\n      "), strings.ReplaceAll(c.want, "\n", "\n      "))
		}
	}
	d := ParseFile("a.mdx", "---\ntitle: Hi\n---\n\nexport const n = 3\n\n# {frontmatter.title} {n} {'x'} {a.b}")
	if got := PlainText(d.Blocks[len(d.Blocks)-1].Text, d.Refs); got != "Hi 3 x {a.b}" {
		t.Errorf("got %q", got)
	}
}
