package main

import (
	"errors"
	"os"
	"strings"
	"testing"

	"redline/internal/tui"
)

func TestStdin(t *testing.T) {
	in, out := os.Stdin, os.Stdout
	defer func() { os.Stdin, os.Stdout = in, out }()
	for _, src := range []string{"# Clipboard\n\n**hello** 🌍", ""} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.WriteString(src); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		f, err := os.CreateTemp(t.TempDir(), "out")
		if err != nil {
			t.Fatal(err)
		}
		os.Stdin, os.Stdout = r, f
		err = errors.Join(run(nil), r.Close(), f.Close())
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(f.Name())
		var want strings.Builder
		if err := tui.Print(&want, src, tui.PrintOptions{Name: "-", Width: widthWithoutTerminal}); err != nil {
			t.Fatal(err)
		}
		if err != nil || string(got) != want.String() {
			t.Fatalf("output %q, error %v", got, err)
		}
	}
}

func TestSkillShow(t *testing.T) {
	want, err := os.ReadFile(".skills/redline/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(t.TempDir(), "guide")
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	defer func() { os.Stdout = stdout }()
	os.Stdout = f
	if err := errors.Join(run([]string{"skill", "show"}), f.Close()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(f.Name())
	if err != nil || string(got) != string(want) {
		t.Fatalf("skill show differs from SKILL.md, error %v", err)
	}
}

func TestProjectSkill(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := run([]string{"skill", "setup"}); err == nil {
		t.Fatal("setup outside a repository succeeded")
	}
	if err := os.Mkdir(".git", 0o755); err != nil {
		t.Fatal(err)
	}
	const path = ".agents/skills/redline/SKILL.md"
	call := func(args ...string) {
		t.Helper()
		if err := run(append([]string{"skill"}, args...)); err != nil {
			t.Fatal(err)
		}
	}
	check := func(path, want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if want == "" && errors.Is(err, os.ErrNotExist) {
			return
		}
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, error %v", path, got, err)
		}
	}
	call("status")
	call("setup", "--dry-run")
	check(path, "")
	call("setup", "--agent", "codex")
	call("setup", "--agent", "pi")
	check(".claude/skills/redline/SKILL.md", "")
	call("remove", "--dry-run")
	check(path, skillStubPointingToBinary())
	call("remove")
	call("remove")
	check(path, "")
	if err := os.WriteFile(path, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"skill", "setup"}); err == nil {
		t.Fatal("expected conflict")
	}
	call("remove")
	check(path, "mine")
}

func TestVersion(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "version")
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	defer func() { os.Stdout = stdout }()
	os.Stdout = f
	if err := errors.Join(run([]string{"--version"}), f.Close()); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(f.Name()); err != nil || string(got) != "redline dev\n" {
		t.Fatalf("printed %q, error %v", got, err)
	}
}

func TestPrint(t *testing.T) {
	name := t.TempDir() + "/page.mdx"
	if err := os.WriteFile(name, []byte("import a from 'a'\n\n# Title\n\nSome `code` and\n\n<details><summary>More</summary>inside</details>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(t.TempDir(), "printed")
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	defer func() { os.Stdout = stdout }()
	os.Stdout = f
	if err := errors.Join(run([]string{"print", name, "--width", "40", "--plain"}), f.Close()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(f.Name())
	want := "▸ 1 import\n\n\nTitle\n" + strings.Repeat("━", 40) + "\n\nSome code and\n\n▾ More\n│ inside\n"
	if err != nil || string(got) != want {
		t.Fatalf("printed %q, want %q, error %v", got, want, err)
	}
	if err := run([]string{"print", name, "--theme", "Nope"}); err == nil {
		t.Fatal("an unknown theme should fail")
	}
}
