package tex

import "strings"

type kind uint8

const (
	group kind = iota
	symbol
	space
	scripts
	fraction
	root
	accent
	stretch
	fence
	loneBracket
	labelledArrow
	framed
	struck
	phantom
	styleSwitch
	table
)

type node struct {
	kind   kind
	class  class
	sign   sign
	flags  flags
	design uint8
	gap    mu
	text   string
	list   []node
	grid   *grid
}

type mu int16

const wordGap mu = 9

type flags uint8

const (
	keepsInnerSpacing flags = 1 << iota
	withoutBar
	asOneCharacter
	limitsStacked
	limitsBeside
	withoutHeight
	withoutWidth
)

const (
	inScriptSize flags = 1 << iota
	inDisplaySize
)

const (
	scriptsBase = iota
	scriptsBelow
	scriptsAbove
)

const (
	fractionTop = iota
	fractionBottom
)

const (
	rootBody = iota
	rootIndex
)

const (
	arrowAbove = iota
	arrowBelow
)

const nullBracket = '.'

func (n *node) is(f flags) bool { return n.flags&f != 0 }

func (n *node) isEmpty() bool { return n.kind == group && len(n.list) == 0 }

func (n *node) atoms() []node {
	if n.kind == group {
		return n.list
	}
	return []node{*n}
}

type class uint8

const (
	none class = iota
	ordinary
	operator
	binary
	relation
	opening
	closing
	punctuation
	inner
)

type sign uint8

const (
	notSign sign = iota
	function
	limitFunction
	bigSign
	integral
)

type style struct {
	tight        bool
	stacksLimits bool
}

var (
	displayStyle = style{stacksLimits: true}
	textStyle    = style{}
	scriptStyle  = style{tight: true}
)

type grid struct {
	kind         gridKind
	style        style
	spreadsPairs bool
	ownsTags     bool
	rows         [][][]node
	tags         []node
	columns      string
	columnRules  string
	rowRules     string
}

type gridKind uint8

const (
	matrixGrid gridKind = iota
	casesGrid
	alignedGrid
	alignedWithoutGapsGrid
	linesGrid
	limitLinesGrid
)

const (
	noRule     = ' '
	singleRule = '|'
	doubleRule = '='
	dashedRule = ':'
)

type line struct{ left, fill, middle, right string }

var accents = [...]struct {
	command  string
	onLetter rune
	aboveAll string
}{
	{`\hat`, '\u0302', "^"}, {`\widehat`, '\u0302', "^"},
	{`\tilde`, '\u0303', "~"}, {`\widetilde`, '\u0303', "~"},
	{`\check`, '\u030c', "ˇ"}, {`\widecheck`, '\u030c', "ˇ"},
	{`\vec`, combiningArrow, "→"},
	{`\dot`, '\u0307', "."}, {`\ddot`, '\u0308', ".."},
	{`\dddot`, '\u20db', "..."}, {`\ddddot`, '\u20dc', "...."},
	{`\acute`, '\u0301', "´"}, {`\grave`, '\u0300', "`"},
	{`\breve`, '\u0306', "˘"}, {`\mathring`, '\u030a', "°"},
}

type stretchDesign struct {
	command      string
	line         line
	below        bool
	takesLabel   bool
	onEachLetter rune
}

var stretches = [...]stretchDesign{
	{`\overline`, line{fill: "_"}, false, false, combiningOverline},
	{`\bar`, line{fill: "_"}, false, false, combiningOverline},
	{`\underline`, line{fill: "‾"}, true, false, combiningUnderline},
	{`\underbar`, line{fill: "‾"}, true, false, combiningUnderline},
	{`\overbrace`, line{"╭", "─", "┴", "╮"}, false, true, 0},
	{`\underbrace`, line{"╰", "─", "┬", "╯"}, true, true, 0},
	{`\overbracket`, line{"┌", "─", "", "┐"}, false, true, 0},
	{`\underbracket`, line{"└", "─", "", "┘"}, true, true, 0},
	{`\overgroup`, line{"╭", "─", "", "╮"}, false, false, 0},
	{`\overparen`, line{"╭", "─", "", "╮"}, false, false, 0},
	{`\undergroup`, line{"╰", "─", "", "╯"}, true, false, 0},
	{`\underparen`, line{"╰", "─", "", "╯"}, true, false, 0},
	{`\overlinesegment`, line{"├", "─", "", "┤"}, false, false, 0},
	{`\underlinesegment`, line{"├", "─", "", "┤"}, true, false, 0},
	{`\overrightarrow`, line{"", "─", "", "→"}, false, false, 0},
	{`\underrightarrow`, line{"", "─", "", "→"}, true, false, 0},
	{`\overleftarrow`, line{"←", "─", "", ""}, false, false, 0},
	{`\underleftarrow`, line{"←", "─", "", ""}, true, false, 0},
	{`\overleftrightarrow`, line{"←", "─", "", "→"}, false, false, 0},
	{`\underleftrightarrow`, line{"←", "─", "", "→"}, true, false, 0},
	{`\Overrightarrow`, line{"", "═", "", "⇒"}, false, false, 0},
	{`\overrightharpoon`, line{"", "─", "", "⇀"}, false, false, 0},
	{`\overleftharpoon`, line{"↼", "─", "", ""}, false, false, 0},
	{`\utilde`, line{"", "~", "", ""}, true, false, 0},
}

var labelledArrows = [...]struct {
	command string
	line    line
}{
	{`\xrightarrow`, line{"", "─", "", "→"}},
	{`\xleftarrow`, line{"←", "─", "", ""}},
	{`\xleftrightarrow`, line{"←", "─", "", "→"}},
	{`\xRightarrow`, line{"", "═", "", "⇒"}},
	{`\xLeftarrow`, line{"⇐", "═", "", ""}},
	{`\xLeftrightarrow`, line{"⇐", "═", "", "⇒"}},
	{`\xlongequal`, line{"", "═", "", ""}},
	{`\xmapsto`, line{"├", "─", "", "→"}},
	{`\xhookrightarrow`, line{"╰", "─", "", "→"}},
	{`\xhookleftarrow`, line{"←", "─", "", "╯"}},
	{`\xtwoheadrightarrow`, line{"", "─", "", "↠"}},
	{`\xtwoheadleftarrow`, line{"↞", "─", "", ""}},
	{`\xrightharpoonup`, line{"", "─", "", "⇀"}},
	{`\xrightharpoondown`, line{"", "─", "", "⇁"}},
	{`\xleftharpoonup`, line{"↼", "─", "", ""}},
	{`\xleftharpoondown`, line{"↽", "─", "", ""}},
	{`\xrightleftharpoons`, line{middle: "⇌"}},
	{`\xleftrightharpoons`, line{middle: "⇋"}},
	{`\xrightleftarrows`, line{middle: "⇄"}},
	{`\xtofrom`, line{middle: "⇄"}},
}

func (l line) drawn(width int) string {
	around := width - cellsOf(l.left+l.middle+l.right)
	left := around / 2
	if l.middle == "" {
		left = max(0, around)
	}
	return l.left + strings.Repeat(l.fill, max(0, left)) + l.middle + strings.Repeat(l.fill, max(0, around-left)) + l.right
}

func (d stretchDesign) onOneLetter(text string) (marked string, ok bool) {
	switch d.onEachLetter {
	case combiningOverline:
		return withMark(text, combiningMacron)
	case combiningUnderline:
		return withMark(text, combiningUnderline)
	}
	return "", false
}
