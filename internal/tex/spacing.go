package tex

import "strings"

const (
	noGap     mu = 0
	thinGap   mu = 3
	mediumGap mu = 4
	thickGap  mu = 5
)

func gapBetween(left, right class, tight bool) mu {
	if tight && !keepsGapInScripts(left, right) {
		return noGap
	}
	return looseGapBetween(left, right)
}

func keepsGapInScripts(left, right class) bool {
	if right == operator {
		return left != binary && left != relation && left != punctuation
	}
	return left == operator && right == ordinary
}

func looseGapBetween(left, right class) mu {
	switch {
	case left == none || right == none || left == opening:
		return noGap
	case right == relation && left != relation:
		return thickGap
	case left == relation && right != relation && right != closing && right != punctuation:
		return thickGap
	case left == binary || right == binary:
		return mediumGap
	case right == closing || right == punctuation:
		return noGap
	case left == punctuation || left == inner || right == inner || right == operator:
		return thinGap
	case left == operator && right == ordinary:
		return thinGap
	}
	return noGap
}

func (g mu) cells() int {
	if g <= 0 {
		return 0
	}
	return max(1, int(g+3)/9)
}

type item struct {
	node        *node
	left, right class
	style       style
	gap         int
	box         box
}

type surroundings struct {
	before, after class
	inOneRow      bool
}

func arrange(items []item, list []node, st style, around surroundings) (arranged []item, trailingGap int) {
	start := len(items)
	before := around.before
	var spacing mu
	for i := range list {
		n := &list[i]
		switch n.kind {
		case space:
			spacing = min(spacing+n.gap, maxGap)
			continue
		case styleSwitch:
			st = style{tight: n.is(inScriptSize), stacksLimits: n.is(inDisplaySize)}
			continue
		}
		left, right := n.sides()
		if around.inOneRow && n.innermostBase().kind == fraction {
			left, right = ordinary, ordinary
		}
		if left == binary && standsWithoutLeftSide(before) {
			left, right = ordinary, ordinary
		}
		if standsWithoutRightSide(left) {
			makeUnary(items[start:])
		}
		items = append(items, item{node: n, left: left, right: right, style: st, gap: int(spacing)})
		before, spacing = right, noGap
	}
	if around.after == none {
		makeUnary(items[start:])
	}
	before = around.before
	for i := start; i < len(items); i++ {
		it := &items[i]
		between := gapBetween(before, it.left, it.style.tight)
		if i > start && it.left == opening && items[i-1].node.keepsBracketsAway() {
			between = thinGap
		}
		if i > start && it.left == operator && items[i-1].isUnarySign() {
			between = noGap
		}
		it.gap = (mu(it.gap) + between).cells()
		before = it.right
	}
	if len(items) == start {
		return items, spacing.cells()
	}
	return items, (spacing + gapBetween(before, around.after, st.tight)).cells()
}

func standsWithoutLeftSide(before class) bool {
	switch before {
	case none, binary, operator, relation, opening, punctuation:
		return true
	}
	return false
}

func standsWithoutRightSide(after class) bool {
	return after == relation || after == closing || after == punctuation
}

func makeUnary(items []item) {
	if len(items) == 0 {
		return
	}
	if last := &items[len(items)-1]; last.right == binary {
		last.left, last.right = ordinary, ordinary
	}
}

func (n *node) sides() (left, right class) {
	switch n.kind {
	case scripts:
		if n.class == relation {
			return relation, relation
		}
		return n.list[scriptsBase].sides()
	case fraction:
		if n.text != "" {
			return opening, closing
		}
		return inner, inner
	case fence:
		left, right = opening, closing
		if n.text[0] == nullBracket {
			left = inner
		}
		if n.text[len(n.text)-1] == nullBracket {
			right = inner
		}
		return left, right
	case loneBracket:
		if n.class == none {
			return ordinary, ordinary
		}
	}
	return max(n.class, ordinary), max(n.class, ordinary)
}

func (n *node) keepsBracketsAway() bool {
	return n.sign == bigSign || n.sign == integral || n.sign == limitFunction && n.kind == scripts
}

func (n *node) innermostBase() *node {
	for n.kind == scripts {
		n = &n.list[scriptsBase]
	}
	return n
}

func (it *item) isUnarySign() bool {
	return it.left == ordinary && it.node.kind == symbol && it.node.class == binary
}

func (n *node) isBar() bool {
	return (n.kind == symbol || n.kind == loneBracket) && (n.text == "|" || n.text == "‖")
}

func (n *node) unwrapped() *node {
	for n.kind == group && len(n.list) == 1 {
		n = &n.list[0]
	}
	return n
}

func (n *node) isLetterWithoutPower() bool {
	if n.kind == scripts && n.list[scriptsAbove].isEmpty() {
		n = &n.list[scriptsBase]
	}
	return n.kind == symbol || n.kind == accent
}

func splitPrimes(above *node) (primes string, rest *node) {
	switch {
	case above.isPrimes():
		return above.text, &node{}
	case above.kind == group && len(above.list) > 0 && above.list[0].isPrimes():
		return above.list[0].text, &node{kind: group, list: above.list[1:]}
	}
	return "", above
}

func (n *node) isPrimes() bool { return n.kind == symbol && strings.ContainsAny(n.text, primeSigns) }
