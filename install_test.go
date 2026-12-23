package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The installer runs the way "curl ... | sh" runs it: from standard input, in
// another folder, on a machine without Go. The programs in testdata/machine and
// testdata/rex stand in for uname, sysctl and rex, and read what to say from env.
type machine struct {
	t             *testing.T
	home, release string
	path          string
	env           []string
}

func newMachine(t *testing.T, system, chip string, env ...string) machine {
	t.Helper()
	return machine{t, t.TempDir(), t.TempDir(), here(t, "testdata/machine") + ":/usr/bin:/bin", append(env, "FAKE_SYSTEM="+system, "FAKE_CHIP="+chip)}
}

func here(t *testing.T, path string) string {
	t.Helper()
	path, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func (m machine) write(path, text string, mode os.FileMode) {
	m.t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(text), mode)); err != nil {
		m.t.Fatal(err)
	}
}

func (m machine) read(path string) string {
	b, err := os.ReadFile(filepath.Join(m.home, path))
	if err != nil {
		return ""
	}
	return string(b)
}

func (m machine) publish(target string) {
	m.t.Helper()
	dir := m.t.TempDir()
	m.write(filepath.Join(dir, "redline"), "program for "+target, 0o700)
	m.write(filepath.Join(dir, "redline.lua"), "actions", 0o600)
	name := "redline-" + target + ".tar.gz"
	file := filepath.Join(m.release, name)
	if out, err := exec.Command("tar", "-C", dir, "-czf", file, "redline", "redline.lua").CombinedOutput(); err != nil {
		m.t.Fatalf("%v %s", err, out)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		m.t.Fatal(err)
	}
	m.write(filepath.Join(m.release, "checksums.txt"), fmt.Sprintf("%x  %s\n", sha256.Sum256(b), name), 0o600)
}

func (m machine) install() (string, error) {
	m.t.Helper()
	script, err := os.Open("install.sh")
	if err != nil {
		m.t.Fatal(err)
	}
	defer func() { _ = script.Close() }()
	c := exec.Command("/bin/sh")
	c.Stdin, c.Dir = script, m.home
	c.Env = append(m.env, "HOME="+m.home, "PATH="+m.path, "REDLINE_DOWNLOAD=file://"+m.release)
	out, err := c.CombinedOutput()
	return string(out), err
}

const installed = ".local/bin/redline"

func TestInstallPicksTheDownload(t *testing.T) {
	for _, c := range []struct{ system, chip, target string }{
		{"Darwin", "arm64", "darwin-arm64"},
		{"Darwin", "x86_64", "darwin-amd64"},
		{"Linux", "aarch64", "linux-arm64"},
		{"Linux", "x86_64", "linux-amd64"},
	} {
		t.Run(c.target, func(t *testing.T) {
			t.Parallel()
			m := newMachine(t, c.system, c.chip)
			m.publish(c.target)
			out, err := m.install()
			if err != nil || m.read(installed) != "program for "+c.target {
				t.Fatalf("installed %q, error %v\n%s", m.read(installed), err, out)
			}
			st, err := os.Stat(filepath.Join(m.home, installed))
			if err != nil || st.Mode().Perm() != 0o755 {
				t.Errorf("mode %v, error %v", st.Mode(), err)
			}
			if !strings.Contains(out, "to your PATH") {
				t.Errorf("didn't say the folder is missing from PATH:\n%s", out)
			}
		})
	}
	t.Run("rosetta", func(t *testing.T) {
		t.Parallel()
		m := newMachine(t, "Darwin", "x86_64", "FAKE_ROSETTA=1")
		m.publish("darwin-arm64")
		if out, err := m.install(); err != nil || m.read(installed) != "program for darwin-arm64" {
			t.Fatalf("error %v\n%s", err, out)
		}
	})
}

func TestInstallKeepsTheOldProgram(t *testing.T) {
	for name, c := range map[string]struct {
		system, chip, want string
		spoil              func(m machine)
	}{
		"damaged":  {"Linux", "x86_64", "damaged", func(m machine) { m.write(filepath.Join(m.release, "redline-linux-amd64.tar.gz"), "junk", 0o600) }},
		"unlisted": {"Linux", "x86_64", "damaged", func(m machine) { m.write(filepath.Join(m.release, "checksums.txt"), "", 0o600) }},
		"missing":  {"Linux", "aarch64", "", func(machine) {}},
		"system":   {"FreeBSD", "x86_64", "no download for FreeBSD", func(machine) {}},
		"chip":     {"Linux", "riscv64", "no download for riscv64", func(machine) {}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := newMachine(t, c.system, c.chip)
			m.publish("linux-amd64")
			c.spoil(m)
			m.write(filepath.Join(m.home, installed), "old", 0o700)
			out, err := m.install()
			if err == nil || !strings.Contains(out, c.want) || m.read(installed) != "old" {
				t.Fatalf("program %q, error %v\n%s", m.read(installed), err, out)
			}
		})
	}
}

func TestInstallAddsRexActions(t *testing.T) {
	const init, lua = ".config/rex/init.lua", ".config/rex/redline.lua"
	for name, c := range map[string]struct {
		rex   string
		works bool
	}{
		"running": {"check reload", true},
		"stopped": {"check", true},
		"broken":  {"", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := newMachine(t, "Linux", "x86_64", "FAKE_REX="+c.rex)
			m.path += ":" + here(t, "testdata/rex")
			m.publish("linux-amd64")
			m.write(filepath.Join(m.home, init), "-- mine\n", 0o600)
			for range 2 {
				if out, err := m.install(); (err == nil) != c.works {
					t.Fatalf("error %v\n%s", err, out)
				}
			}
			if m.read(installed) != "program for linux-amd64" {
				t.Error("the program is missing")
			}
			if !c.works {
				if m.read(init) != "-- mine\n" || m.read(lua) != "" {
					t.Errorf("changed the Rex config:\n%s", m.read(init))
				}
				return
			}
			if m.read(lua) != "actions" || strings.Count(m.read(init), "require") != 1 || m.read(init+".before-redline") != "-- mine\n" {
				t.Errorf("init.lua is now:\n%s", m.read(init))
			}
		})
	}
}
