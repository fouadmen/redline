package tui

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"redline/internal/review"
)

const everyFeature = "---\ntitle: x\n---\n\n<div align=\"center\">\n\n# All\n\n</div>\n\n[TOC]\n\nText[^1] $x^2$ <kbd>K</kbd> [[other]] ==m==\n\n" +
	"> [!TIP]- Fold\n> - a\n>\n>   ```js {1} showLineNumbers\n>   x\n>   ```\n\n<details><summary>More</summary>\n\n## Inside\n\ntext\n\n</details>\n\n" +
	"Term\n: meaning\n\n$$\n\\frac{a}{b}\n$$\n\n<table><tr><th>a</th></tr><tr><td>1<br>2</td></tr></table>\n\n```csv\na,b\n1,2\n```\n\n" +
	"```mermaid\npie\n\"a\" : 1\n```\n\n---\n\n:::note\n!!! tip\n    deep\n:::\n\n[^1]: A [link](other.md#b).\n"

func TestMonkey(t *testing.T) { pressRandomKeys(t, sample, 0) }

func TestMonkeyOnEveryFeature(t *testing.T) { pressRandomKeys(t, everyFeature, 1000) }

func pressRandomKeys(t *testing.T, src string, firstSeed uint64) {
	t.Helper()
	keys := strings.Split("j k J K ] [ } { ) ( g G n N / space u o t v D h w L c s x e d C a R m y Y f S ? T z left right F : Z p P B shift+enter enter enter enter esc esc tab backspace ctrl+s ctrl+d ctrl+u up down y !!words b", " ")
	for seed := firstSeed; seed < firstSeed+40; seed++ {
		rnd := rand.New(rand.NewPCG(seed, 1))
		m := open(t, src)
		m.resize(24+rnd.IntN(200), 8+rnd.IntN(40))
		var log []string
		for range 300 {
			k := keys[rnd.IntN(len(keys))]
			log = append(log, k)
			if rnd.IntN(40) == 0 {
				lines := strings.Split(m.src, "\n")
				at := rnd.IntN(len(lines))
				lines[at] = []string{"", "# New", "changed text here", "```"}[rnd.IntN(4)]
				if rnd.IntN(5) == 0 {
					lines = nil
				}
				writeFile(t, m.path, strings.Join(lines, "\n"))
				m.docMod = m.docMod.Add(-1)
				m.refresh()
				work(m)
				work(m)
				log = append(log, "EDIT")
			}
			press(m, k)
			check(t, m, fmt.Sprintf("seed %d after %s", seed, strings.Join(log[max(len(log)-12, 0):], " ")))
		}
	}
}

func TestReviewFlow(t *testing.T) {
	m := open(t, sample)
	m.resize(90, 60)
	press(m, "]", "j", "c", "! not clear", "enter")
	if n := len(m.rev.Comments); n != 1 || m.current().comment == nil {
		t.Fatalf("%d comments, cursor on %+v", n, m.current())
	}
	c := m.rev.Comments[0]
	if c.Severity != "issue" || c.Body != "not clear" || c.Quote != "text one" || c.Heading != "A" {
		t.Errorf("%+v", c)
	}
	press(m, "enter", "more", "enter", "e", " really", "enter")
	if c = m.rev.Comments[0]; len(c.Replies) != 1 || c.Body != "not clear really" {
		t.Errorf("%+v", c)
	}

	press(m, "c", "draft", "esc")
	if m.edit == nil {
		t.Fatal("the first esc closed the editor")
	}
	if press(m, "esc"); m.edit != nil || len(m.rev.Comments[0].Replies) != 1 {
		t.Error("the second esc should cancel")
	}

	press(m, "/", "two words", "enter", "s", "!", "ctrl+s")
	s := m.rev.Comments[1]
	if s.Quote != "| 1 | two words |" || s.Suggest == nil || *s.Suggest != "| 1 | two words |!" {
		t.Errorf("%+v", s)
	}

	src := "new\n\n" + strings.Replace(sample, s.Quote, *s.Suggest, 1)
	writeFile(t, m.path, src)
	if _, err := review.Update(m.path, func(r *review.Review) error {
		c, _ := r.Get("c1")
		c.Reply("agent", "done")
		c.Resolved = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m.docMod = m.docMod.Add(-1)
	m.blurred = true
	m.refresh()
	work(m)
	if it := m.current(); it.comment == nil || it.comment.ID != "c2" || !m.unseen {
		t.Errorf("the cursor left the comment: %+v", it)
	}
	if out := view(m); !strings.Contains(out, "The suggestion is in the file now") || !strings.Contains(out, "c1 resolved") || !strings.Contains(out, "2 changes") {
		t.Errorf("screen:\n%s", out)
	}
	press(m, "D")
	if out := view(m); !strings.Contains(out, "Changes") || !strings.Contains(out, "new") {
		t.Errorf("screen:\n%s", out)
	}
	if press(m, "m"); len(m.hunks) != 0 || m.view != viewRead {
		t.Error("m should clear the changes")
	}

	press(m, "}", "d", "n")
	if len(m.rev.Comments) != 2 {
		t.Error("deleted without a yes")
	}
	if press(m, "d", "y"); len(m.rev.Comments) != 1 {
		t.Error("not deleted")
	}
}
