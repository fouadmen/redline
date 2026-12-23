package mdparse

import (
	_ "embed"
	"strings"
	"sync"
)

//go:embed emoji.txt
var emojiList string

var emojis = sync.OnceValue(func() map[string]string {
	m := make(map[string]string, 2000)
	for l := range strings.SplitSeq(emojiList, "\n") {
		f := strings.Fields(l)
		for _, name := range f[min(1, len(f)):] {
			m[name] = f[0]
		}
	}
	return m
})

func emoji(s string) (string, int) {
	for i := 1; i < len(s) && i < 40; i++ {
		switch c := s[i]; {
		case c == ':':
			if text := emojis()[s[1:i]]; text != "" {
				return text, i + 1
			}
			return "", 0
		case !isAlnum(c) && c != '_' && c != '-' && c != '+':
			return "", 0
		}
	}
	return "", 0
}
