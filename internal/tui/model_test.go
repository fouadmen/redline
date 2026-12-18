package tui

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"testing"
)

func TestResumeRequiresTerminal(t *testing.T) {
	m := open(t, sample)
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := in.Close(); err != nil {
			t.Error(err)
		}
	})
	term := newTerminal()
	term.in = in
	term.events <- event{key: "j"}
	m.program = &program{cmd: exec.Command("true"), then: func(error) after {
		t.Fatal("resumed with non-terminal input")
		return nil
	}}
	if err := m.loop(term); err == nil {
		t.Fatal("missing terminal error")
	}
}

func TestOutputFailure(t *testing.T) {
	for _, copyText := range []bool{false, true} {
		m := open(t, sample)
		r, w := io.Pipe()
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		m.out = w
		if copyText {
			m.copy("hello")
			m.out = io.Discard
		}
		if err := m.draw(); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("copy=%t: %v", copyText, err)
		}
	}
}

func TestInvalidLookUsesDefaults(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if err := (look{}).save(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lookFile(), []byte(`{"zoom":3,"motion":"yes"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadLook(); got != (look{Motion: true}) {
		t.Fatalf("partially loaded invalid settings: %+v", got)
	}
}
