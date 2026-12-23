package review

import (
	"slices"
	"strings"

	"github.com/rivo/uniseg"

	"redline/internal/mdparse"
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

type differ struct {
	old, new          []string
	forward, backward []int
	ops               []Op
}

func diffOps(old, new []string) []Op {
	reach := len(old) + len(new) + 3
	d := &differ{old: old, new: new, forward: make([]int, reach), backward: make([]int, reach)}
	d.compare(0, len(old), 0, len(new))
	return d.ops
}

func (d *differ) add(kind OpKind, text []string) {
	if len(text) == 0 {
		return
	}
	if n := len(d.ops); n > 0 && d.ops[n-1].Kind == kind {
		d.ops[n-1].Text = append(d.ops[n-1].Text, text...)
		return
	}
	d.ops = append(d.ops, Op{kind, slices.Clone(text)})
}

func (d *differ) compare(oldFrom, oldTo, newFrom, newTo int) {
	start := oldFrom
	for oldFrom < oldTo && newFrom < newTo && d.old[oldFrom] == d.new[newFrom] {
		oldFrom++
		newFrom++
	}
	d.add(Unchanged, d.old[start:oldFrom])
	end := oldTo
	for oldFrom < oldTo && newFrom < newTo && d.old[oldTo-1] == d.new[newTo-1] {
		oldTo--
		newTo--
	}
	if oldFrom == oldTo || newFrom == newTo {
		d.add(Removed, d.old[oldFrom:oldTo])
		d.add(Added, d.new[newFrom:newTo])
	} else {
		oldMiddle, newMiddle := d.middle(d.old[oldFrom:oldTo], d.new[newFrom:newTo])
		d.compare(oldFrom, oldFrom+oldMiddle, newFrom, newFrom+newMiddle)
		d.compare(oldFrom+oldMiddle, oldTo, newFrom+newMiddle, newTo)
	}
	d.add(Unchanged, d.old[oldTo:end])
}

func (d *differ) middle(old, new []string) (oldAt, newAt int) {
	difference := len(old) - len(new)
	center := len(new) + 1
	width := len(old) + len(new) + 3
	for i := range width {
		d.forward[i], d.backward[i] = -1, -1
	}
	d.forward[center+1], d.backward[center+1] = 0, 0
	sameAt := func(x, y int) bool { return old[x] == new[y] }
	sameFromEnd := func(x, y int) bool { return old[len(old)-1-x] == new[len(new)-1-y] }
	for edits := 0; ; edits++ {
		for diagonal := max(-edits, -len(new)+(edits+len(new))%2); diagonal <= min(edits, len(old)); diagonal += 2 {
			x := furthest(d.forward, center, diagonal, edits, len(old), len(new), sameAt)
			other := difference - diagonal
			if difference%2 != 0 && max(other, -other) < edits && x >= 0 && d.backward[center+other] >= 0 && x+d.backward[center+other] >= len(old) {
				return x, x - diagonal
			}
		}
		for diagonal := max(-edits, -len(new)+(edits+len(new))%2); diagonal <= min(edits, len(old)); diagonal += 2 {
			x := furthest(d.backward, center, diagonal, edits, len(old), len(new), sameFromEnd)
			other := difference - diagonal
			if difference%2 == 0 && max(other, -other) <= edits && x >= 0 && d.forward[center+other] >= 0 && x+d.forward[center+other] >= len(old) {
				return len(old) - x, len(new) - (x - diagonal)
			}
		}
	}
}

func furthest(reached []int, center, diagonal, edits, oldLength, newLength int, same func(x, y int) bool) int {
	fromRemoval, fromAddition := -1, -1
	if diagonal > -edits && reached[center+diagonal-1] >= 0 {
		fromRemoval = reached[center+diagonal-1] + 1
	}
	if diagonal < edits || edits == 0 {
		fromAddition = reached[center+diagonal+1]
	}
	x := fromAddition
	if fromRemoval > x && fromRemoval <= oldLength || fromAddition >= 0 && fromAddition-diagonal > newLength {
		x = fromRemoval
	}
	if x < 0 || x > oldLength || x-diagonal < 0 || x-diagonal > newLength {
		reached[center+diagonal] = -1
		return -1
	}
	for x < oldLength && x-diagonal < newLength && same(x, x-diagonal) {
		x++
	}
	reached[center+diagonal] = x
	return x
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

func Hunks(old, new *mdparse.Text) []Hunk {
	same, sameAtEnd := mdparse.SharedLines(old, new)
	return hunksFrom(same+1, old.Slice(same, old.Len()-sameAtEnd), new.Slice(same, new.Len()-sameAtEnd))
}

func hunksFrom(line int, old, new []string) []Hunk {
	var out []Hunk
	joined := false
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
