package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"

	"redline/internal/mdparse"
	"redline/internal/review"
	"redline/internal/rex"
	"redline/internal/tui"
)

const usage = `Review Markdown in the terminal.

  redline [FILE|DIR]...          read and comment. Press ? inside for the keys
                                 a folder opens with its files on the left
  pbpaste | redline             read Markdown from standard input
  redline --changed [DIR]        only files that changed since your last review
  redline print FILE... [--width N] [--theme NAME] [--plain]
                                 print formatted Markdown, for pipes and scripts
  redline --version              print the version

For agents and scripts:
  redline skill                  manage the project skill or show the agent guide
  redline ask FILE               open FILE for review, wait, print the review
  redline list FILE [--json]     show the open comments
  redline add FILE LINES TEXT    comment on a line (12) or lines (12-15)
  redline reply FILE ID TEXT     answer a comment
  redline resolve FILE ID [TEXT] close a comment, and say what changed
  redline export FILE [--save]   print the open comments, or save them beside FILE
  redline lint FILE...           find broken links and other problems
  redline send FILE [--to BLOCK] [--note TEXT]
                                 send the new comments to an agent in Rex
  redline agents                 list the agents in Rex as JSON
  redline blocks FILE            list the parts of a file as JSON
  redline docs [DIR]             list Markdown files as JSON, newest first

Start a comment with !! blocker, ! issue, ? question, ~ nit, or + praise.
`

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		if !errors.Is(err, errFound) {
			fmt.Fprintln(os.Stderr, "redline:", err)
		}
		os.Exit(1)
	}
}

var errFound = errors.New("problems found")

func run(args []string) error {
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	need := func(n int) error {
		if len(args)-1 < n {
			return fmt.Errorf("%s needs more arguments\n\n%s", cmd, usage)
		}
		return nil
	}
	switch cmd {
	case "-h", "--help", "help":
		fmt.Print(usage)
		return nil
	case "--version":
		fmt.Println("redline", version)
		return nil
	case "skill":
		return skill(args[1:])
	case "print":
		return printFiles(args[1:])
	case "ask":
		return ask(args[1:])
	case "docs":
		dir := "."
		if len(args) > 1 {
			dir = args[1]
		}
		return printJSON(map[string]any{"docs": review.Docs(dir), "pending": review.Pending()})
	case "agents":
		agents, err := rex.Agents()
		if err != nil {
			return err
		}
		return printJSON(map[string]any{"agents": agents})
	case "blocks":
		if err := need(1); err != nil {
			return err
		}
		return blocks(args[1])
	case "send":
		return send(args[1:])
	case "list", "export":
		if err := need(1); err != nil {
			return err
		}
		r, _, src, err := load(args[1])
		if err != nil {
			return err
		}
		if len(args) > 2 && args[2] == "--json" {
			return printJSON(r.Open())
		}
		if len(args) > 2 && args[2] == "--save" {
			name, err := r.Save(src)
			if err == nil {
				fmt.Println(name)
			}
			return err
		}
		if cmd == "list" && len(r.Open()) == 0 {
			fmt.Println("No open comments.")
			return nil
		}
		fmt.Print(r.Export(src, "", r.Open()))
		return nil
	case "add":
		if err := need(3); err != nil {
			return err
		}
		return add(args[1], args[2], strings.Join(args[3:], " "))
	case "reply", "resolve":
		n := 2
		if cmd == "reply" {
			n = 3
		}
		if err := need(n); err != nil {
			return err
		}
		if _, _, _, err := load(args[1]); err != nil {
			return err
		}
		_, err := review.Update(args[1], func(r *review.Review) error {
			c, err := r.Get(args[2])
			if err != nil {
				return err
			}
			c.Reply(author(), strings.Join(args[3:], " "))
			c.Resolved = c.Resolved || cmd == "resolve"
			return nil
		})
		if err == nil {
			fmt.Println(args[2], map[string]string{"reply": "answered", "resolve": "resolved"}[cmd])
		}
		return err
	case "lint":
		if err := need(1); err != nil {
			return err
		}
		return lint(args[1:])
	}
	return open(args)
}

func author() string {
	if a := os.Getenv("REDLINE_AUTHOR"); a != "" {
		return a
	}
	return "agent"
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	return enc.Encode(v)
}

func load(file string) (*review.Review, *mdparse.Book, string, error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, "", err
	}
	r, err := review.Load(file)
	if err != nil {
		return nil, nil, "", err
	}
	d := mdparse.Open(file, string(src))
	r.Sync(d)
	return r, d, string(src), nil
}

func add(file, lines, text string) error {
	_, d, _, err := load(file)
	if err != nil {
		return err
	}
	m := regexp.MustCompile(`^(\d+)(?:-(\d+))?$`).FindStringSubmatch(lines)
	if m == nil {
		return fmt.Errorf("%q is not a line such as 12, or a range such as 12-15", lines)
	}
	start, _ := strconv.Atoi(m[1])
	end := start
	if m[2] != "" {
		end, _ = strconv.Atoi(m[2])
	}
	if start < 1 || end < start || end > d.Lines.Len() {
		return fmt.Errorf("lines %s are not in the file, it has %d", lines, d.Lines.Len())
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("the comment is empty")
	}
	_, err = review.Update(file, func(r *review.Review) error {
		fmt.Println(r.Add(d, start, end, author(), text, nil).ID, "added")
		return nil
	})
	return err
}

func lint(files []string) error {
	found := false
	for _, f := range files {
		_, d, _, err := load(f)
		if err != nil {
			return err
		}
		for _, p := range review.Lint(review.Canon(f), d) {
			fmt.Printf("%s:%d: %s\n", f, p.Line, p.Msg)
			found = true
		}
	}
	if found {
		return errFound
	}
	return nil
}

func blocks(file string) error {
	_, d, _, err := load(file)
	if err != nil {
		return err
	}
	type block struct {
		Lines string `json:"lines"`
		Kind  string `json:"kind"`
		Text  string `json:"text"`
	}
	out := []block{}
	for page := range d.PageCount() {
		doc := d.Pages(page, page+1)
		for _, b := range doc.Blocks {
			text := []rune(strings.Join(strings.Fields(doc.PlainOf(b)), " "))
			out = append(out, block{fmt.Sprintf("%d-%d", b.Start, b.End), b.Kind.String(), string(text[:min(len(text), 120)])})
		}
	}
	return printJSON(map[string]any{"blocks": out})
}

func send(args []string) error {
	fs := flag.NewFlagSet("send", flag.ContinueOnError)
	to := fs.String("to", "", "the Rex block of the agent")
	note := fs.String("note", "", "text to put above the comments")
	file := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		file, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if file == "" {
		file = fs.Arg(0)
	}
	if file == "" {
		return errors.New("usage: redline send FILE [--to BLOCK] [--note TEXT]")
	}
	r, _, src, err := load(file)
	if err != nil {
		return err
	}
	cs := r.Unsent()
	if len(cs) == 0 && !r.Decided(src) {
		return errors.New("there is nothing new to send")
	}
	text, name := r.Export(src, *note, cs), "the agent that asked for it"
	if review.Asked(file) {
		err = review.Submit(file, text)
	} else {
		var a rex.Agent
		if a, err = target(*to); err != nil {
			return err
		}
		name, err = a.App, rex.Send(a, text)
	}
	if err != nil {
		return err
	}
	if _, err := review.Delivered(file, src, cs); err != nil {
		return err
	}
	fmt.Printf("Sent %s to %s.\n", review.Count(cs), name)
	return nil
}

func target(block string) (rex.Agent, error) {
	agents, err := rex.Agents()
	if err != nil {
		return rex.Agent{}, err
	}
	var here []rex.Agent
	for _, a := range agents {
		if a.Block == block {
			return a, nil
		}
		if a.Here {
			here = append(here, a)
		}
	}
	if block != "" {
		return rex.Agent{}, errors.New("that pane doesn't run an agent")
	}
	if len(here) != 1 {
		return rex.Agent{}, fmt.Errorf("%d agents in this session. Choose one with --to BLOCK. \"redline agents\" lists them", len(here))
	}
	return here[0], nil
}

func ask(args []string) error {
	fs := flag.NewFlagSet("ask", flag.ContinueOnError)
	timeout := fs.Duration("timeout", 0, "give up after this long, such as 9m. The default waits forever")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: redline ask [--timeout 9m] FILE")
	}
	file := review.Canon(fs.Arg(0))
	before, _, _, err := load(file)
	if err != nil {
		return err
	}
	return review.Wait(file, func() error {
		fmt.Fprintln(os.Stderr, "Waiting for a review of", file)
		opened := errors.New("not in Rex")
		if rex.Inside() {
			opened = rex.Command("do", "redline", "file="+file, "-b", os.Getenv("REX_BLOCK")).Run()
		}
		if opened != nil {
			fmt.Fprintf(os.Stderr, "Open it with: redline %q\n", file)
		}
		start := time.Now()
		for *timeout == 0 || time.Since(start) < *timeout {
			time.Sleep(300 * time.Millisecond)
			r, err := review.Load(file)
			if err != nil {
				return err
			}
			if s := r.Submitted; s != nil && (before.Submitted == nil || s.At.After(before.Submitted.At)) {
				fmt.Print(s.Text)
				return nil
			}
		}
		return errors.New("no review yet. Run the same command again to keep waiting")
	})
}

func open(args []string) error {
	fs := flag.NewFlagSet("redline", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	agent := fs.String("agent", "", "the Rex block to send the review to")
	changed := fs.Bool("changed", false, "only files that changed since your last review")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	paths := fs.Args()
	if len(paths) == 0 && !*changed && !term.IsTerminal(os.Stdin.Fd()) {
		if term.IsTerminal(os.Stdout.Fd()) {
			return tui.RunStdin()
		}
		return printFiles([]string{"-"})
	}
	if len(paths) == 0 {
		paths = []string{"."}
	}
	var files []string
	var docs []review.DocInfo
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			return err
		}
		if !st.IsDir() {
			files = append(files, p)
			continue
		}
		for _, d := range review.Docs(p) {
			if d.Changed || !*changed {
				files = append(files, d.Path)
				docs = append(docs, d)
			}
		}
	}
	if len(files) == 0 && *changed {
		return errors.New("no Markdown files changed since your last review")
	}
	if len(files) == 0 {
		return errors.New("no Markdown files here")
	}
	if !term.IsTerminal(os.Stdout.Fd()) {
		return printFiles(files)
	}
	if st, _ := os.Stat(paths[0]); len(paths) == 1 && st.IsDir() && !*changed {
		return tui.Browse(review.Canon(paths[0]), docs, *agent)
	}
	return tui.Run(files, *agent)
}

const widthWithoutTerminal = 100

func printFiles(args []string) error {
	fs := flag.NewFlagSet("print", flag.ContinueOnError)
	width := fs.Int("width", outputWidth(), "how many columns to use")
	theme := fs.String("theme", "", "the name of a theme")
	plain := fs.Bool("plain", os.Getenv("NO_COLOR") != "", "no colors or links")
	files, err := parseAnywhere(fs, args)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("usage: redline print FILE... [--width N] [--theme NAME] [--plain]")
	}
	for _, name := range files {
		source, err := readInput(name)
		if err != nil {
			return err
		}
		options := tui.PrintOptions{Name: name, Width: max(*width, 20), Theme: *theme, Plain: *plain}
		if err := tui.Print(os.Stdout, source, options); err != nil {
			return err
		}
	}
	return nil
}

func outputWidth() int {
	if w, _, err := term.GetSize(os.Stdout.Fd()); err == nil && w > 0 {
		return w
	}
	return widthWithoutTerminal
}

func readInput(name string) (string, error) {
	if name == "-" {
		source, err := io.ReadAll(os.Stdin)
		return string(source), err
	}
	source, err := os.ReadFile(name)
	return string(source), err
}

func parseAnywhere(fs *flag.FlagSet, args []string) (files []string, err error) {
	for len(args) > 0 {
		if args[0] == "-" || !strings.HasPrefix(args[0], "-") {
			files, args = append(files, args[0]), args[1:]
			continue
		}
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
	}
	return files, nil
}
