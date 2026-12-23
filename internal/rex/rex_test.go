package rex

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRex(t *testing.T) {
	real, err := exec.LookPath("rex")
	if err != nil {
		t.Skip("rex is not installed")
	}
	tmp, err := os.MkdirTemp("/tmp", "mdr") // a socket's path must be short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(tmp); err != nil {
			t.Error(err)
		}
	})
	dir, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		t.Fatal(err)
	}
	write := func(t *testing.T, name, text string) string {
		f := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return f
	}

	for _, v := range []string{"GOPATH", "GOCACHE", "GOMODCACHE"} {
		out, err := exec.Command("go", "env", v).Output()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv(v, strings.TrimSpace(string(out)))
	}
	copied := filepath.Join(dir, "copied")
	if err := os.Chmod(write(t, "bin/pbcopy", "#!/bin/sh\necho \"$LC_CTYPE\" > "+copied+"; cat >> "+copied+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(dir, "bin")+":"+os.Getenv("PATH"))
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	init := write(t, ".config/rex/init.lua", "-- the user's own line\n")
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("REX_SERVER", "unix://"+filepath.Join(dir, "s"))
	for _, v := range []string{"REX_BLOCK", "REX_SESSION", "REX_CLIENT", "REX_CONFIG"} {
		t.Setenv(v, "")
		if err := os.Unsetenv(v); err != nil {
			t.Fatal(err)
		}
	}
	server := exec.Command("rex", "server", "run", "--listen", os.Getenv("REX_SERVER"), "--state-dir", filepath.Join(dir, "rex"), "--restore=false", "--config", init)
	link := filepath.Join(dir, appBinary)
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	server.Env = append(os.Environ(), "PATH="+filepath.Join(dir, "bin")+":/usr/bin:/bin:/usr/sbin:/sbin:/usr/local/bin")
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Process.Signal(os.Interrupt); err != nil {
			t.Error(err)
		}
		if err := server.Wait(); err != nil {
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.Sys().(syscall.WaitStatus).Signal() != os.Interrupt {
				t.Error(err)
			}
		}
	}()

	rex := func(into any, args ...string) error {
		out, err := exec.Command("rex", args...).CombinedOutput()
		if err != nil {
			return &exec.Error{Name: string(out), Err: err}
		}
		if into != nil {
			return json.Unmarshal(out, into)
		}
		return nil
	}
	wait := func(t *testing.T, what string, ok func() bool) {
		t.Helper()
		for range 100 {
			if ok() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("timed out: %s", what)
	}
	wait(t, "server", func() bool { return rex(nil, "ls", "--autostart=false") == nil })

	for range 2 {
		if out, err := exec.Command("../../install.sh", "--build").CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	if b, _ := os.ReadFile(init); strings.Count(string(b), "require") != 1 || !strings.HasPrefix(string(b), "-- the user's own line\n") {
		t.Fatalf("init.lua is now:\n%s", b)
	}

	sessions := map[string]string{}
	pane := func(label, script string) string {
		var s struct {
			ID string `json:"session_id"`
			W  []struct {
				B []string `json:"block_ids"`
			} `json:"initial_windows"`
		}
		if err := rex(&s, "new", label, "--json", "-c", dir, "--shell=none", "--", "/bin/sh", "-c", script); err != nil {
			t.Fatal(err)
		}
		sessions[s.W[0].B[0]] = s.ID
		return s.W[0].B[0]
	}
	agent := func(label, state string) (string, string) {
		log := filepath.Join(dir, label+".log")
		return pane(label, `printf '\033]7501;state=`+state+`:app=codex\033\\\033[?2004h'; stty raw -echo; while c=$(dd bs=4096 count=1 2>/dev/null; echo .); [ "$c" != . ]; do printf %s "${c%.}" >> `+log+`; done`), log
	}
	idle, idleLog := agent("idle", "idle")
	busy, busyLog := agent("busy", "blocked")
	shell := pane("shell", "stty raw; sleep 100; :")

	found := map[string]Agent{}
	wait(t, "both agents", func() bool {
		as, err := Agents()
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range as {
			found[a.Block] = a
		}
		return len(found) >= 2
	})
	read := func(f string) string { b, _ := os.ReadFile(f); return string(b) }
	t.Run("agents", func(t *testing.T) {
		if len(found) != 2 || found[idle].App != "codex" || found[idle].Label != "idle" || found[busy].State != "blocked" {
			t.Errorf("found %+v", found)
		}

		if err := Send(found[idle], "two\nlines"); err != nil {
			t.Fatal(err)
		}
		wait(t, "the review", func() bool { return strings.Contains(read(idleLog), "\r") })
		if got := read(idleLog); got != "\x1b[200~two\nlines\x1b[201~\r" {
			t.Errorf("the agent got %q", got)
		}
		if err := Send(found[busy], "x"); err == nil || !strings.Contains(err.Error(), "waiting for an answer") {
			t.Errorf("sent to a blocked agent: %v", err)
		}
		if err := Send(Agent{Block: shell, Session: sessions[shell]}, "x"); err == nil || !strings.Contains(err.Error(), "no longer runs an agent") {
			t.Errorf("sent to a shell: %v", err)
		}
		if got := read(busyLog); got != "" {
			t.Errorf("the blocked agent got %q", got)
		}
	})
	write(t, "docs/old.md", "# Old")
	newest := write(t, "docs/plan.md", "# Plan")
	if err := os.Chtimes(newest, time.Now().Add(time.Hour), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	type result struct {
		Block   string `json:"block_id"`
		File    string `json:"file"`
		ID      string `json:"id"`
		Lines   string `json:"lines"`
		Saved   string `json:"saved"`
		Message string `json:"message"`
		Files   int    `json:"files"`
	}
	screen := func(block string) string {
		out, _ := exec.Command("rex", "capture", "-s", "idle", "-b", block).Output()
		return string(out)
	}
	act := func(into *result, args ...string) error {
		*into = result{}
		return rex(into, append([]string{"do", "-s", "idle", "-b", idle, "--json"}, args...)...)
	}
	press := func(into *result, keys ...string) error {
		var m struct {
			Bindings []struct {
				Keys   []string `json:"keys"`
				Action string   `json:"action"`
			} `json:"bindings"`
		}
		if err := rex(&m, "keymap", "--json"); err != nil {
			return err
		}
		for _, b := range m.Bindings {
			if slices.Equal(b.Keys, keys) {
				return act(into, "--origin", "key", b.Action)
			}
		}
		return fmt.Errorf("nothing is bound to %v", keys)
	}

	t.Run("review", func(t *testing.T) {
		var first, again, other result
		if err := press(&first, "ctrl+j", "shift+m"); err != nil {
			t.Fatal(err)
		}
		if first.File != newest || first.Block == "" {
			t.Errorf("opened %+v", first)
		}
		wait(t, "the reviewer", func() bool { return strings.Contains(screen(first.Block), "? keys") })
		var tabs struct{ Windows []struct{ Label string } }
		if err := rex(&tabs, "window", "ls", "-s", "idle", "--json"); err != nil || !slices.Contains(tabs.Windows, struct{ Label string }{"plan.md"}) {
			t.Errorf("review tab %s (%v)", tabs.Windows, err)
		}
		lookPath := filepath.Join(dir, "state", "redline", "look")
		setZoom := func(key string, steps int) {
			t.Helper()
			if err := rex(nil, "send", "-s", "idle", "-b", first.Block, key); err != nil {
				t.Fatal(err)
			}
			wait(t, "saved preview zoom", func() bool {
				var look struct{ Zoom int }
				return json.Unmarshal([]byte(read(lookPath)), &look) == nil && look.Zoom == steps
			})
		}
		setZoom("+", 1)
		setZoom("0", 0)
		wait(t, "reading width restored", func() bool {
			frame := screen(first.Block)
			if !strings.Contains(frame, "Plan") || !strings.Contains(frame, "Reading width") {
				return false
			}
			t.Log(strings.TrimSpace(frame[strings.LastIndex(strings.TrimRight(frame, "\n"), "\n")+1:]))
			return true
		})
		if err := act(&again, "redline", "file=docs/plan.md"); err != nil || again.Block != first.Block {
			t.Errorf("%v: opened a second reviewer %+v", err, again)
		}
		if err := act(&other, "redline_split", "file=docs/old.md"); err != nil || other.Block == first.Block {
			t.Errorf("%v: %+v", err, other)
		}
		if err := act(&other, "redline", "file=docs/none.md"); err == nil {
			t.Error("a missing file should fail")
		}

		var res result
		if err := act(&res, "redline_comment", "file=docs/plan.md", "lines=1", "text=!! too short"); err != nil || res.ID != "c1" {
			t.Fatalf("%v %+v", err, res)
		}
		wait(t, "the comment on screen", func() bool { return strings.Contains(screen(first.Block), "too short") })
		if err := rex(nil, "send", "-s", "idle", "-b", first.Block, "G"); err != nil {
			t.Fatal(err)
		}
		if err := rex(&res, "do", "-s", "idle", "-b", first.Block, "--json", "redline_comment", "text=? and this"); err != nil || res.ID != "c2" || res.File != newest || res.Lines != "1-1" {
			t.Errorf("comment at the cursor: %v %+v", err, res)
		}
		if err := act(&res, "redline_export", "file=docs/plan.md", "to=file"); err != nil || !strings.Contains(read(res.Saved), "too short") {
			t.Errorf("export: %v %+v", err, res)
		}
		saved := res.Saved
		if err := act(&res, "redline_export", "file=docs/plan.md", "to=file"); err != nil || res.Saved == saved {
			t.Errorf("the second export replaced the first: %v %+v", err, res)
		}
		if err := act(&res, "redline_export", "file=docs/plan.md", "to=clipboard"); err != nil || !strings.HasPrefix(read(copied), "UTF-8\n# Review: changes requested") {
			t.Errorf("copy: %v %q", err, read(copied))
		}
		if err := os.WriteFile(idleLog, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := act(&res, "redline_send", "file=docs/plan.md", "note=from the palette"); err != nil || !strings.Contains(res.Message, "Sent 2 comments") {
			t.Errorf("send: %v %+v", err, res)
		}
		wait(t, "the review from the palette", func() bool { return strings.HasSuffix(read(idleLog), "\x1b[201~\r") })
		if got := read(idleLog); !strings.Contains(got, "from the palette") || !strings.Contains(got, "too short") || !strings.Contains(got, "and this") {
			t.Errorf("the agent got %q", got)
		}
		if err := act(&res, "redline_send", "file=docs/plan.md", "note="); err == nil {
			t.Error("sent the same comments twice")
		}

		if err := act(&res, "redline_changed"); err == nil {
			t.Errorf("nothing changed yet, but opened %+v", res)
		}
		write(t, "docs/old.md", "# Old\n\nnow with more text")
		if err := act(&res, "redline_changed"); err != nil || res.Files != 1 {
			t.Fatalf("changed: %v %+v", err, res)
		}
		wait(t, "the changed file", func() bool { return strings.Contains(screen(res.Block), "now with more text") })
	})
	t.Run("folder", func(t *testing.T) {
		var res result
		if err := act(&res, "redline_folder", "dir=docs"); err != nil || res.Block == "" {
			t.Fatalf("folder: %v %+v", err, res)
		}
		wait(t, "the folder", func() bool {
			s := screen(res.Block)
			return strings.Contains(s, " Files ") && strings.Contains(s, "old.md")
		})
		if err := act(&res, "redline_folder", "dir=nowhere"); err == nil {
			t.Error("a missing folder should fail")
		}
	})
}
