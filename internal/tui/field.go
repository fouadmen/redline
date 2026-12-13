package tui

import (
	"strings"
	"unicode"
)

// field is editable text.
type field struct {
	text []rune
	cur  int
	past []saved // for undo
	lone bool    // a single line
}

type saved struct {
	text string
	cur  int
}

func newField(s string, lone bool) *field {
	f := &field{text: []rune(s), lone: lone}
	f.cur = len(f.text)
	return f
}

func (f *field) String() string { return string(f.text) }

func (f *field) remember() {
	if s := string(f.text); len(f.past) == 0 || f.past[len(f.past)-1].text != s {
		f.past = append(f.past, saved{s, f.cur})
	}
}

func (f *field) insert(s string) {
	if f.lone {
		s = strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " ")
		if s == "" {
			s = " "
		}
	}
	s = strings.ReplaceAll(s, "\t", "    ")
	rs := []rune(clean(s))
	if len(rs) > 1 || len(rs) == 1 && unicode.IsSpace(rs[0]) {
		f.remember()
	}
	f.text = append(f.text[:f.cur], append(rs, f.text[f.cur:]...)...)
	f.cur += len(rs)
}

func (f *field) remove(from, to int) {
	from, to = max(from, 0), min(to, len(f.text))
	if from >= to {
		return
	}
	f.remember()
	f.text = append(f.text[:from], f.text[to:]...)
	f.cur = from
}

// back returns where the character before i starts.
func (f *field) back(i int) int {
	if i <= 0 {
		return 0
	}
	from := max(i-12, 0)
	s, at, last := string(f.text[from:i]), from, from
	for s != "" {
		g, _ := first(s)
		last = at
		at += len([]rune(g))
		s = s[len(g):]
	}
	return last
}

func (f *field) next(i int) int {
	if i >= len(f.text) {
		return i
	}
	g, _ := first(string(f.text[i:min(i+12, len(f.text))]))
	return i + len([]rune(g))
}

func (f *field) word(dir int) int {
	i := f.cur
	if dir < 0 {
		for i > 0 && !isWordRune(f.text[i-1]) {
			i--
		}
		for i > 0 && isWordRune(f.text[i-1]) {
			i--
		}
		return i
	}
	for i < len(f.text) && !isWordRune(f.text[i]) {
		i++
	}
	for i < len(f.text) && isWordRune(f.text[i]) {
		i++
	}
	return i
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

func (f *field) lineStart() int {
	i := f.cur
	for i > 0 && f.text[i-1] != '\n' {
		i--
	}
	return i
}

func (f *field) lineEnd() int {
	i := f.cur
	for i < len(f.text) && f.text[i] != '\n' {
		i++
	}
	return i
}

// rows splits the text into rows of at most w columns. Each is a range of runes.
func (f *field) rows(w int) [][2]int {
	var out [][2]int
	w = max(w, 2)
	from, space, used := 0, -1, 0
	for i := 0; i < len(f.text); {
		r := f.text[i]
		if r == '\n' {
			out = append(out, [2]int{from, i})
			i++
			from, space, used = i, -1, 0
			continue
		}
		n := f.next(i)
		cw := width(string(f.text[i:n]))
		if used+cw > w && r != ' ' {
			if space > from {
				out = append(out, [2]int{from, space})
				from = space
			} else {
				out = append(out, [2]int{from, i})
				from = i
			}
			used, space = width(string(f.text[from:i])), -1
		}
		used += cw
		i = n
		if r == ' ' {
			space = i
		}
	}
	return append(out, [2]int{from, len(f.text)})
}

// place returns the row and the column of the cursor.
func (f *field) place(rows [][2]int) (row, col int) {
	for i, r := range rows {
		if f.cur >= r[0] && (f.cur <= r[1]) {
			row = i // the later of two rows that share an end
		}
	}
	return row, width(string(f.text[rows[row][0]:f.cur]))
}

func (f *field) vertical(dir, w int) {
	rows := f.rows(w)
	row, col := f.place(rows)
	if row += dir; row < 0 {
		f.cur = 0
		return
	} else if row >= len(rows) {
		f.cur = len(f.text)
		return
	}
	i, used := rows[row][0], 0
	for i < rows[row][1] && used < col {
		n := f.next(i)
		used += width(string(f.text[i:n]))
		i = n
	}
	f.cur = i
}

// key edits the text. It reports whether it knew the key.
func (f *field) key(k string, w int) bool {
	switch k {
	case "space":
		f.insert(" ")
	case "left", "ctrl+b":
		f.cur = f.back(f.cur)
	case "right", "ctrl+f":
		f.cur = f.next(f.cur)
	case "alt+left", "ctrl+left", "alt+b":
		f.cur = f.word(-1)
	case "alt+right", "ctrl+right", "alt+f":
		f.cur = f.word(1)
	case "home", "ctrl+a", "super+left":
		f.cur = f.lineStart()
	case "end", "ctrl+e", "super+right":
		f.cur = f.lineEnd()
	case "up", "ctrl+p":
		f.vertical(-1, w)
	case "down", "ctrl+n":
		f.vertical(1, w)
	case "backspace", "shift+backspace":
		f.remove(f.back(f.cur), f.cur)
	case "delete", "ctrl+d":
		f.remove(f.cur, f.next(f.cur))
	case "alt+backspace", "ctrl+w", "ctrl+backspace":
		f.remove(f.word(-1), f.cur)
	case "ctrl+u", "super+backspace":
		f.remove(f.lineStart(), f.cur)
	case "ctrl+k":
		f.remove(f.cur, f.lineEnd())
	case "ctrl+z", "super+z":
		if n := len(f.past); n > 0 {
			f.text, f.cur = []rune(f.past[n-1].text), f.past[n-1].cur
			f.past = f.past[:n-1]
		}
	default:
		if rs := []rune(k); len(rs) == 1 {
			f.insert(k)
			return true
		}
		return false
	}
	return true
}

// draw returns the rows that fit in h, and where the cursor is among them.
func (f *field) draw(w, h int, st style) (out []line, cx, cy int) {
	rows := f.rows(w)
	row, col := f.place(rows)
	top := max(row-h+1, 0)
	for i := top; i < len(rows) && i < top+h; i++ {
		out = append(out, text(string(f.text[rows[i][0]:rows[i][1]]), st))
	}
	return out, min(col, w), row - top
}
