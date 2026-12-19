package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"redline/internal/review"
)

//go:embed .skills/redline/SKILL.md
var guide string

// Keep the guide in the binary so an upgrade also updates installed skills.
func skillStub() string {
	header, _, _ := strings.Cut(guide, "\n---\n")
	return header + "\n---\n\nRun `redline skill show` and follow the guide it prints.\n"
}

const skillUsage = `Use Redline with coding agents in this Git repository.

  redline skill show     print the agent guide
  redline skill status   check the project's skills
  redline skill setup    install the skill in this project
  redline skill remove   remove only unchanged Redline skills

Use --agent codex, opencode, pi (shared .agents folder) or claude
(.claude folder) to select one location. Both are used by default.
Use --dry-run to preview changes. No account settings are changed.
`

func skill(args []string) error {
	if len(args) == 0 {
		fmt.Print(skillUsage)
		return nil
	}
	cmd := args[0]
	switch cmd {
	case "help", "--help", "-h":
		fmt.Print(skillUsage)
		return nil
	case "show", "setup", "remove", "status":
	default:
		return fmt.Errorf("unknown skill command %q\n\n%s", cmd, skillUsage)
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, skillUsage) }
	var agent string
	var dry, project bool
	if cmd != "show" {
		fs.StringVar(&agent, "agent", "", "agent name")
		fs.BoolVar(&project, "project", true, "use the current project")
		fs.BoolVar(&dry, "dry-run", false, "preview changes")
	}
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if cmd == "show" {
		_, err := fmt.Print(guide)
		return err
	}
	if !project {
		return errors.New("only project skills are supported")
	}
	dirs := []string{".agents", ".claude"}
	switch agent {
	case "":
	case "codex", "opencode", "pi":
		dirs = dirs[:1]
	case "claude":
		dirs = dirs[1:]
	default:
		return fmt.Errorf("unknown agent %q", agent)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	dir := review.Root(review.Canon(cwd))
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return errors.New("run this command inside a Git repository")
	}
	if home, err := os.UserHomeDir(); err == nil && review.Canon(home) == dir {
		return errors.New("cannot install project skills in your home directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for _, dir := range dirs {
		path := filepath.Join(dir, "skills", "redline", "SKILL.md")
		state, err := skillFile(root, path, cmd, dry)
		if err != nil {
			return err
		}
		fmt.Println(state, filepath.Join(root.Name(), path))
	}
	return nil
}

func skillFile(root *os.Root, path, cmd string, dry bool) (string, error) {
	data, err := root.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if cmd != "setup" {
			return "missing", nil
		}
		if dry {
			return "would install", nil
		}
		if err := root.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		f, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return "", err
		}
		_, err = f.WriteString(skillStub())
		return "installed", errors.Join(err, f.Close())
	}
	if err != nil {
		return "", err
	}
	if string(data) != skillStub() {
		if cmd == "setup" {
			return "", fmt.Errorf("%s already contains a different skill", path)
		}
		return "different", nil
	}
	if cmd != "remove" {
		return "current", nil
	}
	if dry {
		return "would remove", nil
	}
	return "removed", root.Remove(path)
}
