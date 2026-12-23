package tex

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

type token struct {
	text            string
	spaceBefore     bool
	keepsItsMeaning bool
}

const (
	endOfFormula = ""
	wordSpace    = " "
	verbatim     = `\verb `
)

func lex(src string) ([]token, error) {
	tokens := make([]token, 0, len(src)/2+8)
	spaceBefore := false
	add := func(text string) {
		tokens = append(tokens, token{text: text, spaceBefore: spaceBefore})
		spaceBefore = false
	}
	for i := 0; i < len(src); {
		switch {
		case isBlank(src[i]):
			spaceBefore = true
			i++
		case src[i] == '%':
			if i > 0 && isDigit(src[i-1:i]) {
				return nil, errors.New(`a % after a number starts a comment; \% writes the sign`)
			}
			i += lengthOfComment(src[i:])
		case src[i] == '\\':
			text, length, err := lexCommand(src[i:])
			if err != nil {
				return nil, err
			}
			add(text)
			i += length
			if isWordCommand(text) {
				i += len(src[i:]) - len(strings.TrimLeft(src[i:], " \t\r\n"))
			}
		case isPlainASCII(src, i):
			add(src[i : i+1])
			i++
		default:
			character, _, _, _ := uniseg.FirstGraphemeClusterInString(src[i:], -1)
			i += len(character)
			if strings.TrimSpace(character) == "" {
				spaceBefore = true
				continue
			}
			if takesNoRoom(character) {
				continue
			}
			if err := checkPrintable(character); err != nil {
				return nil, err
			}
			add(character)
		}
	}
	return tokens, nil
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isDigit(text string) bool { return len(text) == 1 && text[0] >= '0' && text[0] <= '9' }

func isPlainASCII(src string, i int) bool {
	combinesWithNext := i+1 < len(src) && src[i+1] >= utf8.RuneSelf
	return src[i] > ' ' && src[i] <= '~' && !combinesWithNext
}

func isCommand(text string) bool {
	return len(text) > 1 && text[0] == '\\' && !strings.HasPrefix(text, verbatim)
}

func isWordCommand(text string) bool { return isCommand(text) && isLetter(text[1]) }

func lengthOfComment(src string) int {
	if end := strings.IndexByte(src, '\n'); end >= 0 {
		return end
	}
	return len(src)
}

func lexCommand(src string) (text string, length int, err error) {
	n := 1
	for n < len(src) && isLetter(src[n]) {
		n++
	}
	switch {
	case src[:n] == `\verb`:
		return lexVerbatim(src)
	case n > 1:
		return src[:n], n, nil
	case len(src) == 1:
		return "", 0, errors.New(`nothing follows the last \`)
	}
	r, size := utf8.DecodeRuneInString(src[1:])
	if unicode.IsSpace(r) {
		return `\ `, 1 + size, nil
	}
	return src[:1+size], 1 + size, checkPrintable(src[1 : 1+size])
}

func lexVerbatim(src string) (text string, length int, err error) {
	rest := strings.TrimPrefix(src[len(`\verb`):], "*")
	if rest == "" || rest[0] >= utf8.RuneSelf {
		return "", 0, errors.New(`\verb quotes nothing`)
	}
	quoted, after, closed := strings.Cut(rest[1:], rest[:1])
	if !closed {
		return "", 0, errors.New(`\verb has no end`)
	}
	return verbatim + quoted, len(src) - len(after), checkPrintable(quoted)
}

func takesNoRoom(character string) bool {
	return strings.Trim(character, "\u00ad\u200b\u200c\u200d\u2060\u2061\u2062\u2063\u2064\ufeff") == ""
}

func checkPrintable(text string) error {
	if !utf8.ValidString(text) {
		return errors.New("the formula is not valid text")
	}
	if first, _ := utf8.DecodeRuneInString(text); unicode.Is(unicode.M, first) {
		return fmt.Errorf("the accent %U has no letter to sit on", first)
	}
	for i, r := range text {
		joinsEmoji := i > 0 && r == '\u200d'
		if !joinsEmoji && !unicode.IsGraphic(r) {
			return fmt.Errorf("the character %U can't be shown", r)
		}
	}
	return nil
}
