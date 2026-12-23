package tex

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

type alphabet uint8

const (
	plain alphabet = iota
	blackboard
	script
	fraktur
)

var alphabets = [...]struct {
	capital, small rune
	from, to       string
}{
	blackboard: {'𝔸', '𝕒', "CHNPQRZ", "ℂℍℕℙℚℝℤ"},
	script:     {'𝒜', '𝒶', "BEFHILMRego", "ℬℰℱℋℐℒℳℛℯℊℴ"},
	fraktur:    {'𝔄', '𝔞', "CHIRZ", "ℭℌℑℜℨ"},
}

func (a alphabet) letter(text string) string {
	if a == plain || len(text) != 1 {
		return text
	}
	set, r := &alphabets[a], rune(text[0])
	if p, ok := counterpart(r, set.from, set.to); ok {
		return string(p)
	}
	switch {
	case r >= 'A' && r <= 'Z':
		return string(set.capital + r - 'A')
	case r >= 'a' && r <= 'z':
		return string(set.small + r - 'a')
	case a == blackboard && r >= '0' && r <= '9':
		return string('𝟘' + r - '0')
	}
	return text
}

func inScript(r rune, up bool) (rune, bool) {
	if up {
		return counterpart(r,
			"0123456789+−=()abcdefghijklmnoprstuvwxyzABDEGHIJKLMNOPRTUVWαβγδεθιφχ′″‴⁗∗†‡∘°⊤⊺",
			"⁰¹²³⁴⁵⁶⁷⁸⁹⁺⁻⁼⁽⁾ᵃᵇᶜᵈᵉᶠᵍʰⁱʲᵏˡᵐⁿᵒᵖʳˢᵗᵘᵛʷˣʸᶻᴬᴮᴰᴱᴳᴴᴵᴶᴷᴸᴹᴺᴼᴾᴿᵀᵁⱽᵂᵅᵝᵞᵟᵋᶿᶥᵠᵡ′″‴⁗*†‡°°ᵀᵀ")
	}
	return counterpart(r,
		"0123456789+−=()aehijklmnoprstuvxβγρφχ",
		"₀₁₂₃₄₅₆₇₈₉₊₋₌₍₎ₐₑₕᵢⱼₖₗₘₙₒₚᵣₛₜᵤᵥₓᵦᵧᵨᵩᵪ")
}

func fractionCharacter(s string) string {
	switch s {
	case "1/2":
		return "½"
	case "1/3":
		return "⅓"
	case "2/3":
		return "⅔"
	case "1/4":
		return "¼"
	case "3/4":
		return "¾"
	case "1/5":
		return "⅕"
	case "2/5":
		return "⅖"
	case "3/5":
		return "⅗"
	case "4/5":
		return "⅘"
	case "1/6":
		return "⅙"
	case "5/6":
		return "⅚"
	case "1/8":
		return "⅛"
	case "3/8":
		return "⅜"
	case "5/8":
		return "⅝"
	case "7/8":
		return "⅞"
	}
	return ""
}

const (
	combiningUnderline     = '\u0332'
	combiningMacron        = '\u0304'
	combiningOverline      = '\u0305'
	combiningArrow         = '\u20d7'
	combiningSlash         = "\u0338"
	combiningBackslash     = "\u20e5"
	combiningStrikethrough = "\u0336"
)

func precomposed(r, mark rune) (rune, bool) {
	switch mark {
	case '\u0300':
		return counterpart(r, "AEINOUWYaeinouwy", "ÀÈÌǸÒÙẀỲàèìǹòùẁỳ")
	case '\u0301':
		return counterpart(r, "ACEGIKLMNOPRSUWYZacegiklmnoprsuwyz", "ÁĆÉǴÍḰĹḾŃÓṔŔŚÚẂÝŹáćéǵíḱĺḿńóṕŕśúẃýź")
	case '\u0302':
		return counterpart(r, "ACEGHIJOSUWYZaceghijosuwyz", "ÂĈÊĜĤÎĴÔŜÛŴŶẐâĉêĝĥîĵôŝûŵŷẑ")
	case '\u0303':
		return counterpart(r, "AEINOUVYaeinouvy", "ÃẼĨÑÕŨṼỸãẽĩñõũṽỹ")
	case combiningMacron:
		return counterpart(r, "AEGIOUYaegiouy", "ĀĒḠĪŌŪȲāēḡīōūȳ")
	case '\u0306':
		return counterpart(r, "AEGIOUaegiou", "ĂĔĞĬŎŬăĕğĭŏŭ")
	case '\u0307':
		return counterpart(r, "ABCDEFGHIMNOPRSTWXYZabcdefghmnoprstwxyz", "ȦḂĊḊĖḞĠḢİṀṄȮṖṘṠṪẆẊẎŻȧḃċḋėḟġḣṁṅȯṗṙṡṫẇẋẏż")
	case '\u0308':
		return counterpart(r, "AEHIOUWXYaehiotuwxy", "ÄËḦÏÖÜẄẌŸäëḧïöẗüẅẍÿ")
	case '\u030a':
		return counterpart(r, "AUauwy", "ÅŮåůẘẙ")
	case '\u030b':
		return counterpart(r, "OUou", "ŐŰőű")
	case '\u030c':
		return counterpart(r, "ACDEGHIKLNORSTUZacdeghijklnorstuz", "ǍČĎĚǦȞǏǨĽŇǑŘŠŤǓŽǎčďěǧȟǐǰǩľňǒřšťǔž")
	case '\u0327':
		return counterpart(r, "CDEGHKLNRSTcdeghklnrst", "ÇḐȨĢḨĶĻŅŖŞŢçḑȩģḩķļņŗşţ")
	}
	return 0, false
}

func withMark(text string, mark rune) (string, bool) {
	r, size := utf8.DecodeRuneInString(text)
	if size == 0 || size != len(text) || unicode.Is(unicode.M, r) || cellsOf(text) != 1 {
		return "", false
	}
	if c, ok := precomposed(r, mark); ok {
		return string(c), true
	}
	return text + string(mark), true
}

func markAll(text, mark string) string {
	var b strings.Builder
	for text != "" {
		c, rest, _, _ := uniseg.FirstGraphemeClusterInString(text, -1)
		text = rest
		b.WriteString(c)
		if r, _ := utf8.DecodeRuneInString(c); r != ' ' && !isDrawing(r) && !strings.Contains(c, mark) {
			b.WriteString(mark)
		}
	}
	return b.String()
}

func isDrawing(r rune) bool {
	return r == '_' || r == '‾' || r == '√' || r == '/' || r >= '⎛' && r <= '⎳' || r >= '─' && r <= '╿'
}

func cellsOf(s string) int {
	for i := range len(s) {
		if s[i] < ' ' || s[i] > '~' {
			return ansi.StringWidth(s)
		}
	}
	return len(s)
}

func isOneCharacter(s string) bool {
	if len(s) < 2 {
		return s != ""
	}
	_, rest, _, _ := uniseg.FirstGraphemeClusterInString(s, -1)
	return rest == ""
}
