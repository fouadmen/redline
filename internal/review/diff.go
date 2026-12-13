package review

import (
	"slices"
	"strings"

	"github.com/rivo/uniseg"
)

// Op is a run of a diff. Kind is '=', '-' or '+'.
type Op struct {
	Kind byte
	Text []string
}

// diffOps compares two lists by their longest common subsequence.
func diffOps(a, b []string) []Op {
	var ops []Op
	add := func(kind byte, text ...string) {
		if len(text) == 0 {
			return
		}
		if n := len(ops); n > 0 && ops[n-1].Kind == kind {
			ops[n-1].Text = append(ops[n-1].Text, text...)
			return
		}
		ops = append(ops, Op{kind, slices.Clone(text)})
	}
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	add('=', a[:pre]...)
	x, y := a[pre:len(a)-suf], b[pre:len(b)-suf]
	// ponytail: quadratic table, so a huge rewrite shows as one replacement.
	// Use Myers' algorithm if that ever matters.
	if len(x)*len(y) > 16_000_000 {
		add('-', x...)
		add('+', y...)
	} else {
		w := len(y) + 1
		lcs := make([]int32, (len(x)+1)*w)
		for i := len(x) - 1; i >= 0; i-- {
			for j := len(y) - 1; j >= 0; j-- {
				if x[i] == y[j] {
					lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
				} else {
					lcs[i*w+j] = max(lcs[(i+1)*w+j], lcs[i*w+j+1])
				}
			}
		}
		i, j := 0, 0
		for i < len(x) || j < len(y) {
			switch {
			case i < len(x) && j < len(y) && x[i] == y[j]:
				add('=', x[i])
				i++
				j++
			case j == len(y) || i < len(x) && lcs[(i+1)*w+j] >= lcs[i*w+j+1]:
				add('-', x[i])
				i++
			default:
				add('+', y[j])
				j++
			}
		}
	}
	add('=', a[len(a)-suf:]...)
	return ops
}

// Hunk is a place where the text changed. Lines Start to End are new. When
// End is before Start, lines were only removed, right before Start.
type Hunk struct {
	Start, End int
	Old, New   []string
}

// Touches reports whether the hunk changed something in lines start to end.
func (h Hunk) Touches(start, end int) bool {
	if h.End < h.Start { // a removal shows on the line that follows it
		return start <= h.Start && h.Start <= end
	}
	return start <= h.End && h.Start <= end
}

// Hunks lists what changed between two versions of a file.
func Hunks(old, new []string) []Hunk {
	var out []Hunk
	line, joined := 1, false
	for _, op := range diffOps(old, new) {
		if op.Kind == '=' {
			line += len(op.Text)
			joined = false
			continue
		}
		if !joined {
			out = append(out, Hunk{Start: line, End: line - 1})
			joined = true
		}
		h := &out[len(out)-1]
		if op.Kind == '-' {
			h.Old = append(h.Old, op.Text...)
		} else {
			h.New = append(h.New, op.Text...)
			line += len(op.Text)
			h.End = line - 1
		}
	}
	return out
}

// words splits text into words, spaces and punctuation. Each CJK character is
// a word of its own.
func words(s string) []string {
	var out []string
	for state := -1; s != ""; {
		var w string
		w, s, state = uniseg.FirstWordInString(s, state)
		out = append(out, w)
	}
	return out
}

// WordDiff compares two texts word by word. Texts with little in common come
// back as one removal and one addition, which reads better than confetti.
func WordDiff(old, new string) []Op {
	a, b := words(old), words(new)
	if similar(a, b) < 0.4 {
		var ops []Op
		if old != "" {
			ops = append(ops, Op{'-', []string{old}})
		}
		if new != "" {
			ops = append(ops, Op{'+', []string{new}})
		}
		return ops
	}
	ops := diffOps(a, b)
	// Fold a lone space between two changes into them: "a b" to "c d" is one
	// change, not two.
	var out []Op
	for i, op := range ops {
		if op.Kind == '=' && i > 0 && i+1 < len(ops) && strings.TrimSpace(strings.Join(op.Text, "")) == "" && !strings.Contains(strings.Join(op.Text, ""), "\n") {
			out = append(out, Op{'-', op.Text}, Op{'+', op.Text})
			continue
		}
		out = append(out, op)
	}
	// Put the removals of each change before its additions.
	var res []Op
	for i := 0; i < len(out); {
		if out[i].Kind == '=' {
			res = append(res, out[i])
			i++
			continue
		}
		del, ins := Op{Kind: '-'}, Op{Kind: '+'}
		for ; i < len(out) && out[i].Kind != '='; i++ {
			if out[i].Kind == '-' {
				del.Text = append(del.Text, out[i].Text...)
			} else {
				ins.Text = append(ins.Text, out[i].Text...)
			}
		}
		for _, o := range []Op{del, ins} {
			if len(o.Text) > 0 {
				res = append(res, o)
			}
		}
	}
	return res
}
