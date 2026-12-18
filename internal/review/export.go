package review

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func (r *Review) Decided(text string) bool {
	h := Hash(text)
	return r.Approved == h || r.Rejected == h
}

func (r *Review) Verdict(text string) string {
	open := r.Open()
	if r.Approved == Hash(text) {
		if len(open) > 0 {
			return "approved, with comments"
		}
		return "approved"
	}
	if r.Rejected == Hash(text) {
		return "changes requested"
	}
	for _, c := range open {
		if c.Severity == "blocker" || c.Severity == "issue" || c.Suggest != nil {
			return "changes requested"
		}
	}
	if len(open) > 0 {
		return "commented"
	}
	return "no open comments"
}

func Count(cs []*Comment) string {
	if len(cs) == 0 {
		return "no comments"
	}
	var kinds []string
	for _, s := range Severities {
		n := 0
		for _, c := range cs {
			if c.Severity == s.Name {
				n++
			}
		}
		if n > 0 {
			kinds = append(kinds, plural(n, s.Name))
		}
	}
	return fmt.Sprintf("%s (%s)", plural(len(cs), "comment"), strings.Join(kinds, ", "))
}

func plural(n int, word string) string {
	if n != 1 && word != "praise" {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}

func (r *Review) Save(text string) (string, error) {
	base := strings.TrimSuffix(r.Path, filepath.Ext(r.Path)) + ".review"
	for n := 1; ; n++ {
		name := base + ".md"
		if n > 1 {
			name = fmt.Sprintf("%s-%d.md", base, n)
		}
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.WriteString(r.Export(text, "", r.Open()))
		return name, errors.Join(err, f.Close())
	}
}

const maxQuote = 8

func (r *Review) Export(text, note string, cs []*Comment) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Review: %s\n\nFile: %s\n%s\n", r.Verdict(text), r.Path, Count(cs))
	if note = strings.TrimSpace(note); note != "" {
		fmt.Fprintf(&b, "\n%s\n", note)
	}
	actionable := false
	for _, c := range cs {
		actionable = actionable || c.Severity != "praise"
		where := fmt.Sprintf("line %d", c.Start)
		if c.End > c.Start {
			where = fmt.Sprintf("lines %d-%d", c.Start, c.End)
		}
		if c.Lost {
			where = "text no longer in the file"
		}
		fmt.Fprintf(&b, "\n## %s · %s · %s\n\n", c.ID, c.Severity, where)
		if c.Heading != "" {
			fmt.Fprintf(&b, "Section: %s\n\n", c.Heading)
		}
		quote := c.Quote
		if c.Anchor != "" {
			quote = c.Anchor
		}
		lines := strings.Split(quote, "\n")
		for i, l := range lines {
			if i == maxQuote {
				fmt.Fprintf(&b, "> … %d more lines\n", len(lines)-i)
				break
			}
			b.WriteString(strings.TrimRight("> "+l, " "))
			b.WriteByte('\n')
		}
		if c.Body != "" {
			fmt.Fprintf(&b, "\n%s\n", c.Body)
		}
		if c.Suggest != nil {
			if *c.Suggest == "" {
				b.WriteString("\nSuggestion: delete these lines.\n")
			} else {
				fence := "```"
				for strings.Contains(*c.Suggest, fence) {
					fence += "`"
				}
				fmt.Fprintf(&b, "\nReplace these lines with:\n\n%smarkdown\n%s\n%s\n", fence, *c.Suggest, fence)
			}
		}
		for _, m := range c.Replies {
			fmt.Fprintf(&b, "\n%s replied: %s\n", m.Author, m.Body)
		}
	}
	if actionable {
		path := "'" + strings.ReplaceAll(r.Path, "'", `'\''`) + "'"
		fmt.Fprintf(&b, `
---
Work through each comment and edit the file. After each one, run the command that fits, so the reviewer sees it live:

    redline resolve %s ID 'what you changed'
    redline reply %s ID 'a question, or why you disagree'
`, path, path)
	}
	return b.String()
}
