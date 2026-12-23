package mdparse

import (
	_ "embed"
	"strings"
)

//go:embed emoji.txt
var emojiByGitHubName string

const longestEmojiName = 40

func emoji(s string) (text string, used int) {
	end := strings.IndexByte(s[1:min(len(s), longestEmojiName)], ':') + 1
	if end < 2 || strings.ContainsFunc(s[1:end], func(r rune) bool { return !isEmojiNameByte(r) }) {
		return "", 0
	}
	name := s[1:end]
	for _, after := range []string{"\n", " "} {
		at := strings.Index(emojiByGitHubName, " "+name+after)
		if at < 0 {
			continue
		}
		line := emojiByGitHubName[strings.LastIndexByte(emojiByGitHubName[:at], '\n')+1:]
		text, _, _ := strings.Cut(line, " ")
		return text, end + 1
	}
	return "", 0
}

func isEmojiNameByte(r rune) bool {
	return r < 0x80 && isAlnum(byte(r)) || r == '_' || r == '-' || r == '+'
}
