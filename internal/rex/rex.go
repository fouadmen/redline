// Package rex talks to the Rex terminal around the reviewer.
package rex

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
)

//go:embed agents.lua
var agentsLua string

// Agent is a coding agent running in a Rex terminal.
type Agent struct {
	Block   string `json:"block"`
	Session string `json:"session"`
	Label   string `json:"label"` // the session's
	App     string `json:"app"`
	State   string `json:"state"` // idle, working, blocked...
	Title   string `json:"title"`
	Dir     string `json:"dir"`
	Here    bool   `json:"here"` // in this pane's session
}

// appBinary is where the Mac app keeps its server, below the home directory.
const appBinary = "Library/Application Support/com.superlogical.rex/RexServer/Versions/Current/Rex Server.app/Contents/MacOS/rex"

// Command prepares a run of the rex program. The Mac app's server runs actions
// with a bare PATH that doesn't hold it, so look where the app keeps it too.
func Command(args ...string) *exec.Cmd {
	name := "rex"
	if _, err := exec.LookPath(name); err != nil {
		if home, err := os.UserHomeDir(); err == nil {
			if p := filepath.Join(home, appBinary); fileExists(p) {
				name = p
			}
		}
	}
	return exec.Command(name, args...)
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// Inside reports whether this process runs in a Rex terminal.
func Inside() bool { return os.Getenv("REX_BLOCK") != "" }

func run(args map[string]any) ([]Agent, error) {
	in, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	cmd := Command("do", "-e", agentsLua, "--args", "-", "--json")
	cmd.Stdin = bytes.NewReader(in)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, err
	}
	var res struct {
		Agents json.RawMessage `json:"agents"`
		Error  string          `json:"error"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("rex: %w", err)
	}
	if res.Error != "" {
		return nil, errors.New(res.Error)
	}
	var agents []Agent
	if string(res.Agents) == "{}" { // Lua's empty table
		return nil, nil
	}
	return agents, json.Unmarshal(res.Agents, &agents)
}

// Agents lists the agents in every session.
func Agents() ([]Agent, error) { return run(map[string]any{}) }

// Send pastes text into an agent's prompt and submits it.
func Send(a Agent, text string) error {
	_, err := run(map[string]any{"to": a.Block, "session": a.Session, "text": text})
	return err
}

// Status is the escape sequence that tells Rex what the reviewer is doing. The
// title carries the file, so the Lua actions can find its reviewer.
//
// The record "cursor" holds the lines selected, for comments from outside.
func Status(state, file, msg, lines string) string {
	if state == "clear" {
		return "\x1b]7501;state=clear\x1b\\"
	}
	return fmt.Sprintf("\x1b]7501;state=%s:app=redline:title=%s:msg=%s\x1b\\", state, b64(file), b64(msg)) +
		fmt.Sprintf("\x1b]7501;id=cursor:state=idle:msg=%s\x1b\\", b64(lines))
}

func b64(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return base64.StdEncoding.EncodeToString([]byte(s))
}
