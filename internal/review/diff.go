package review

import (
	"slices"
	"strings"

	"github.com/rivo/uniseg"
)

type OpKind byte

const (
	Unchanged OpKind = '='
	Added     OpKind = '+'
	Removed   OpKind = '-'
)

type Op struct {
	Kind OpKind
	Text []string
}

func diffOps(a, b []string) []Op {
	var ops []Op
	add := func(kind OpKind, text ...string) {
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
	add(Unchanged, a[:pre]...)
	x, y := a[pre:len(a)-suf], b[pre:len(b)-suf]
	if len(x)*len(y) > 16_000_000 {
		add(Removed, x...)
		add(Added, y...)
	} else {
		w := len(y) + 1
		lcs := make([]int32, (len(x)+1)*w)
		for i, left := range slices.Backward(x) {
			for j, right := range slices.Backward(y) {
				if left == right {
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
				add(Unchanged, x[i])
				i++
				j++
			case j == len(y) || i < len(x) && lcs[(i+1)*w+j] >= lcs[i*w+j+1]:
				add(Removed, x[i])
				i++
			default:
				add(Added, y[j])
				j++
			}
		}
	}
	add(Unchanged, a[len(a)-suf:]...)
	return ops
}

type Hunk struct {
	Start, End int
	Old, New   []string
}

func (h Hunk) DeletionOnly() bool { return h.End < h.Start }

func (h Hunk) Touches(start, end int) bool {
	if h.DeletionOnly() {
		return start <= h.Start && h.Start <= end
	}
	return start <= h.End && h.Start <= end
}

func Hunks(old, new []string) []Hunk {
	var out []Hunk
	line, joined := 1, false
	for _, op := range diffOps(old, new) {
		if op.Kind == Unchanged {
			line += len(op.Text)
			joined = false
			continue
		}
		if !joined {
			out = append(out, Hunk{Start: line, End: line - 1})
			joined = true
		}
		h := &out[len(out)-1]
		if op.Kind == Removed {
			h.Old = append(h.Old, op.Text...)
		} else {
			h.New = append(h.New, op.Text...)
			line += len(op.Text)
			h.End = line - 1
		}
	}
	return out
}

func words(s string) []string {
	var out []string
	for state := -1; s != ""; {
		var w string
		w, s, state = uniseg.FirstWordInString(s, state)
		out = append(out, w)
	}
	return out
}

func WordDiff(old, new string) []Op {
	a, b := words(old), words(new)
	if similar(a, b) < 0.4 {
		var ops []Op
		if old != "" {
			ops = append(ops, Op{Removed, []string{old}})
		}
		if new != "" {
			ops = append(ops, Op{Added, []string{new}})
		}
		return ops
	}
	ops := diffOps(a, b)
	var out []Op
	for i, op := range ops {
		if op.Kind == Unchanged && i > 0 && i+1 < len(ops) && strings.TrimSpace(strings.Join(op.Text, "")) == "" && !strings.Contains(strings.Join(op.Text, ""), "\n") {
			out = append(out, Op{Removed, op.Text}, Op{Added, op.Text})
			continue
		}
		out = append(out, op)
	}
	var res []Op
	for i := 0; i < len(out); {
		if out[i].Kind == Unchanged {
			res = append(res, out[i])
			i++
			continue
		}
		del, ins := Op{Kind: Removed}, Op{Kind: Added}
		for ; i < len(out) && out[i].Kind != Unchanged; i++ {
			if out[i].Kind == Removed {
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
