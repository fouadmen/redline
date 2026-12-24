package tui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"
)

type terminalBackground uint8

const (
	backgroundUnknown terminalBackground = iota
	backgroundDark
	backgroundLight
)

type event struct {
	key         string
	paste       string
	mouse       string
	x, y        int
	focus       string
	size        bool
	graphics    bool
	lostPicture int
	background  terminalBackground
}

type terminal struct {
	in, out *os.File
	old     *term.State
	events  chan event
	stop    chan struct{}
}

const (
	clearScreen = "\x1b[2J"
	enterSeq    = "\x1b[?1049h\x1b[?25l\x1b[?1002h\x1b[?1006h\x1b[?1004h\x1b[?2004h\x1b[>1u"
	leaveSeq    = clearScreen + "\x1b[<u\x1b[?2004l\x1b[?1004l\x1b[?1006l\x1b[?1002l\x1b[?25h\x1b[0 q\x1b[?1049l"
	askColor    = "\x1b]11;?\x1b\\"
)

func newTerminal() *terminal {
	return &terminal{in: os.Stdin, out: os.Stdout, events: make(chan event, 64)}
}

func (t *terminal) size() (int, int) {
	w, h, err := term.GetSize(t.out.Fd())
	if err != nil || w <= 0 || h <= 0 {
		return 80, 24
	}
	return w, h
}

func (t *terminal) start() error {
	old, err := term.MakeRaw(t.in.Fd())
	if err != nil {
		return err
	}
	t.old = old
	_, err = t.out.WriteString(enterSeq)
	return err
}

func (t *terminal) finish() error {
	if t.old == nil {
		return nil
	}
	_, err := t.out.WriteString(leaveSeq)
	restoreErr := term.Restore(t.in.Fd(), t.old)
	if restoreErr == nil {
		t.old = nil
	}
	return errors.Join(err, restoreErr)
}

func (t *terminal) listen() {
	resized := make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH)
	go func() {
		for range resized {
			t.events <- event{size: true}
		}
	}()
	t.read()
}

func (t *terminal) read() {
	stop := make(chan struct{})
	t.stop = stop
	go func() {
		buf := make([]byte, 64<<10)
		var held []byte
		for {
			if !readable(t.in, stop) {
				return
			}
			n, err := t.in.Read(buf)
			if err != nil {
				t.events <- event{key: "ctrl+c"}
				return
			}
			data := append(held, buf[:n]...)
			evs, rest := parse(data)
			held = bytes.Clone(rest)
			for _, e := range evs {
				t.events <- e
			}
		}
	}()
}

func (t *terminal) pause() {
	if t.stop != nil {
		close(t.stop)
		t.stop = nil
	}
}

func readable(f *os.File, stop chan struct{}) bool {
	fd := int(f.Fd())
	for {
		select {
		case <-stop:
			return false
		default:
		}
		var set syscall.FdSet
		set.Bits[fd/32] |= 1 << (fd % 32)
		ready, err := wait(fd, &set)
		if err != nil && err != syscall.EINTR {
			return true
		}
		if ready {
			return true
		}
	}
}

var pasteStart, pasteEnd = []byte("\x1b[200~"), []byte("\x1b[201~")

func parse(b []byte) (evs []event, rest []byte) {
	for len(b) > 0 {
		if bytes.HasPrefix(b, pasteStart) {
			end := bytes.Index(b, pasteEnd)
			if end < 0 {
				return evs, b
			}
			text := strings.ReplaceAll(strings.ReplaceAll(string(b[len(pasteStart):end]), "\r\n", "\n"), "\r", "\n")
			evs = append(evs, event{paste: text})
			b = b[end+len(pasteEnd):]
			continue
		}
		e, n := parseOne(b)
		if n == 0 {
			return evs, b
		}
		if e != (event{}) {
			evs = append(evs, e)
		}
		b = b[n:]
	}
	return evs, nil
}

func parseOne(b []byte) (event, int) {
	c := b[0]
	switch {
	case c == 0x1b:
		return parseEscape(b)
	case c == '\r':
		return event{key: "enter"}, 1
	case c == '\t':
		return event{key: "tab"}, 1
	case c == 0x7f || c == 0x08:
		return event{key: "backspace"}, 1
	case c == 0:
		return event{key: "ctrl+space"}, 1
	case c < 0x20:
		return event{key: "ctrl+" + string(rune(c+'a'-1))}, 1
	case c == ' ':
		return event{key: "space"}, 1
	}
	if !utf8.FullRune(b) {
		return event{}, 0
	}
	r, n := utf8.DecodeRune(b)
	if r == utf8.RuneError {
		return event{}, n
	}
	return event{key: string(r)}, n
}

var finals = map[byte]string{'A': "up", 'B': "down", 'C': "right", 'D': "left", 'H': "home", 'F': "end", 'Z': "shift+tab", 'I': "", 'O': ""}
var tildes = map[int]string{1: "home", 2: "insert", 3: "delete", 4: "end", 5: "pgup", 6: "pgdown", 7: "home", 8: "end"}
var codes = map[int]string{9: "tab", 13: "enter", 27: "esc", 32: "space", 127: "backspace", 57414: "enter"}

func parseEscape(b []byte) (event, int) {
	if len(b) == 1 {
		return event{key: "esc"}, 1
	}
	switch b[1] {
	case '[':
	case 'O':
		if len(b) < 3 {
			return event{}, 0
		}
		return event{key: finals[b[2]]}, 3
	case ']', 'P', '_':
		end, skip := bytes.Index(b, []byte("\x1b\\")), 2
		if i := bytes.IndexByte(b, 7); i >= 0 && (end < 0 || i < end) {
			end, skip = i, 1
		}
		if end < 0 {
			if len(b) > 4096 {
				return event{}, len(b)
			}
			return event{}, 0
		}
		if string(b[1:end]) == "_Gi=31;OK" {
			return event{graphics: true}, end + skip
		}
		if answer, ok := strings.CutPrefix(string(b[1:end]), "_G"); ok {
			return event{lostPicture: lostPicture(answer)}, end + skip
		}
		return event{background: parseBackground(string(b[2:end]))}, end + skip
	case 0x1b:
		return event{key: "esc"}, 1
	default:
		e, n := parseOne(b[1:])
		if n == 0 || e.key == "" {
			return event{}, n
		}
		return event{key: "alt+" + e.key}, n + 1
	}

	end := 2
	for end < len(b) && (b[end] < 0x40 || b[end] > 0x7e) {
		end++
	}
	if end == len(b) {
		if len(b) > 64 {
			return event{}, len(b)
		}
		return event{}, 0
	}
	args, final := string(b[2:end]), b[end]
	n := end + 1
	if strings.HasPrefix(args, "<") {
		return mouseEvent(args[1:], final), n
	}
	if args == "" && final == 'I' {
		return event{focus: "in"}, n
	}
	if args == "" && final == 'O' {
		return event{focus: "out"}, n
	}
	if strings.HasPrefix(args, "?") {
		return event{}, n
	}
	var nums [3]int
	for i, p := range strings.SplitN(args, ";", 3) {
		p, _, _ = strings.Cut(p, ":")
		nums[i], _ = strconv.Atoi(p)
	}
	mods := ""
	if m := nums[1] - 1; m > 0 {
		for bit, name := range []string{"shift+", "alt+", "ctrl+", "super+"} {
			if m&(1<<bit) != 0 {
				mods = name + mods
			}
		}
	}
	switch final {
	case 'u':
		name, ok := codes[nums[0]]
		if !ok {
			if nums[0] < 32 || nums[0] > 0xe000 {
				return event{}, n
			}
			name = string(rune(nums[0]))
			if mods == "shift+" {
				mods, name = "", strings.ToUpper(name)
			}
		}
		if name == "tab" && mods == "shift+" || name == "enter" || name != "" {
			return event{key: mods + name}, n
		}
	case '~':
		if name := tildes[nums[0]]; name != "" {
			return event{key: mods + name}, n
		}
	default:
		if name := finals[final]; name != "" {
			return event{key: mods + name}, n
		}
	}
	return event{}, n
}

func lostPicture(answer string) (id int) {
	keys, message, _ := strings.Cut(answer, ";")
	if message == "OK" {
		return 0
	}
	if number, ok := strings.CutPrefix(keys, "i="); ok {
		number, _, _ = strings.Cut(number, ",")
		id, _ = strconv.Atoi(number)
	}
	return id
}

func mouseEvent(args string, final byte) event {
	var button, x, y int
	if _, err := fmt.Sscanf(args, "%d;%d;%d", &button, &x, &y); err != nil {
		return event{}
	}
	e := event{x: x - 1, y: y - 1}
	isThumbButton := button&0x83 == 0x80
	switch {
	case button&64 != 0 && button&1 == 0:
		e.mouse = "up"
	case button&64 != 0:
		e.mouse = "down"
	case button&3 == 0 && button&32 == 0 && final == 'M':
		e.mouse = "press"
	case isThumbButton && final == 'M':
		return event{key: "backspace"}
	default:
		return event{}
	}
	return e
}

func parseBackground(s string) terminalBackground {
	_, v, ok := strings.Cut(s, "11;rgb:")
	if !ok {
		return backgroundUnknown
	}
	sum := 0.0
	for i, p := range strings.SplitN(v, "/", 3) {
		n, err := strconv.ParseUint(p, 16, 32)
		if err != nil || p == "" {
			return backgroundUnknown
		}
		full := float64(uint64(1)<<(4*len(p)) - 1)
		sum += float64(n) / full * []float64{0.299, 0.587, 0.114}[i]
	}
	if sum < 0.5 {
		return backgroundDark
	}
	return backgroundLight
}
