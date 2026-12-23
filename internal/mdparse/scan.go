package mdparse

import "strings"

func isBlank(s string) bool { return indentOf(s) == len(s) }

func expandTabs(s string) string {
	if strings.IndexByte(s, '\t') < 0 {
		return s
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		if r == '\t' {
			n := 4 - col%4
			b.WriteString("    "[:n])
			col += n
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

func indentOf(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func stripIndent(s string, n int) string { return s[min(n, indentOf(s)):] }

func isAlpha(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isAlnum(c byte) bool { return isAlpha(c) || isDigit(c) }

func countRun(s string, i int, c byte) int {
	n := i
	for n < len(s) && s[n] == c {
		n++
	}
	return n - i
}

func onlyRun(s string, c byte) bool {
	n := countRun(s, 0, c)
	return n > 0 && isBlank(s[n:])
}

func isRule(s string) bool {
	c, n := s[0], 0
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			n++
		} else if s[i] != ' ' {
			return false
		}
	}
	return n >= 3
}

func numberSignHeading(s string) (level int8, text string, ok bool) {
	signs := countRun(s, 0, '#')
	if signs > 6 || signs < len(s) && s[signs] != ' ' {
		return 0, "", false
	}
	level, text = int8(signs), strings.TrimSpace(s[signs:])
	if end := strings.TrimRight(text, "#"); end == "" || end != text && end[len(end)-1] == ' ' {
		text = strings.TrimRight(end, " ")
	}
	return level, text, true
}

func fenceAt(s string) (n int, info string, ok bool) {
	n = countRun(s, 0, s[0])
	info = strings.TrimSpace(s[n:])
	return n, info, n >= 3 && (s[0] == '~' || strings.IndexByte(info, '`') < 0)
}

func listMarker(s string) string {
	n := 0
	switch c := s[0]; {
	case c == '-' || c == '*' || c == '+':
		n = 1
	case isDigit(c):
		for n < len(s) && isDigit(s[n]) {
			n++
		}
		if n > 9 || n == len(s) || s[n] != '.' && s[n] != ')' {
			return ""
		}
		n++
	}
	if n == 0 || n < len(s) && s[n] != ' ' {
		return ""
	}
	return s[:n]
}

func splitRow(s string) []string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "|")
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, `\|`) {
		s = s[:len(s)-1]
	}
	cells := make([]string, 0, strings.Count(s, "|")+1)
	from := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '|' && (i == 0 || s[i-1] != '\\') {
			cells = append(cells, s[from:i])
			from = i + 1
		}
	}
	cells = append(cells, s[from:])
	for i, c := range cells {
		cells[i] = strings.TrimSpace(strings.ReplaceAll(c, `\|`, "|"))
	}
	return cells
}

func delimiterRow(s string) ([]Align, bool) {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c != '|' && c != '-' && c != ':' && c != ' ' {
			return nil, false
		}
	}
	if strings.IndexByte(s, '-') < 0 && strings.IndexByte(s, '|') < 0 {
		return nil, false
	}
	cells := splitRow(s)
	aligns := make([]Align, len(cells))
	for i, c := range cells {
		l, r := strings.HasPrefix(c, ":"), len(c) > 1 && strings.HasSuffix(c, ":")
		c = strings.TrimSuffix(strings.TrimPrefix(c, ":"), ":")
		if c == "" || strings.Trim(c, "-") != "" {
			return nil, false
		}
		switch {
		case l && r:
			aligns[i] = AlignCenter
		case r:
			aligns[i] = AlignRight
		case l:
			aligns[i] = AlignLeft
		}
	}
	return aligns, true
}

func setOf(names string) map[string]bool {
	set := map[string]bool{}
	for _, name := range strings.Fields(names) {
		set[name] = true
	}
	return set
}

func indexFold(s, lowerCase string) int {
	for i := 0; i+len(lowerCase) <= len(s); i++ {
		k := 0
		for k < len(lowerCase) && lowerByte(s[i+k]) == lowerCase[k] {
			k++
		}
		if k == len(lowerCase) {
			return i
		}
	}
	return -1
}

func lowerByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c | 0x20
	}
	return c
}

var htmlBlockTags = setOf(`address article aside base basefont blockquote body caption center col colgroup dd details
		dialog dir div dl dt fieldset figcaption figure footer form frame frameset h1 h2 h3 h4 h5 h6 head header hr html iframe
		legend li link main menu menuitem nav noframes ol optgroup option p param search section summary table tbody td tfoot th
		thead title tr track ul`)

func htmlBlockStart(s string, inParagraph bool) (ends []string, ok bool) {
	switch {
	case strings.HasPrefix(s, "<!--"):
		return []string{"-->"}, true
	case strings.HasPrefix(s, "<?"):
		return []string{"?>"}, true
	case strings.HasPrefix(s, "<![CDATA["):
		return []string{"]]>"}, true
	case len(s) > 2 && s[1] == '!' && isAlpha(s[2]):
		return []string{">"}, true
	}
	i := 1
	if i < len(s) && s[i] == '/' {
		i++
	}
	j := i
	for j < len(s) && isAlnum(s[j]) {
		j++
	}
	name := strings.ToLower(s[i:j])
	open := j == len(s) || s[j] == ' ' || s[j] == '>'
	switch name {
	case "script", "pre", "style", "textarea":
		if i == 1 && open {
			return []string{"</script>", "</pre>", "</style>", "</textarea>"}, true
		}
	}
	if htmlBlockTags[name] && (open || strings.HasPrefix(s[j:], "/>")) {
		return nil, true
	}
	if !inParagraph {
		if end := scanTag(s, 0, false); end > 0 && isBlank(s[end:]) {
			return nil, true
		}
	}
	return nil, false
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' }

func skipSpace(s string, i int) int {
	for i < len(s) && isSpace(s[i]) {
		i++
	}
	return i
}

func nameEnd(s string, i int, jsx bool) int {
	for i < len(s) && (isAlnum(s[i]) || s[i] == '-' || jsx && (s[i] == '.' || s[i] == ':' || s[i] == '_' || s[i] == '$')) {
		i++
	}
	return i
}

const needMore = -1

func scanTag(s string, i int, jsx bool) int {
	if i >= len(s) || s[i] != '<' {
		return 0
	}
	i++
	if i == len(s) {
		return needMore
	}
	if s[i] == '/' {
		i++
		if jsx && i < len(s) && s[i] == '>' {
			return i + 1
		}
		if i == len(s) {
			return needMore
		}
		if !isAlpha(s[i]) {
			return 0
		}
		i = skipSpace(s, nameEnd(s, i, jsx))
		if i == len(s) {
			return needMore
		}
		if s[i] == '>' {
			return i + 1
		}
		return 0
	}
	if jsx && s[i] == '>' {
		return i + 1
	}
	if !isAlpha(s[i]) {
		return 0
	}
	i = nameEnd(s, i, jsx)
	for {
		at := i
		i = skipSpace(s, i)
		if i == len(s) {
			return needMore
		}
		switch {
		case s[i] == '>':
			return i + 1
		case s[i] == '/':
			if i+1 == len(s) {
				return needMore
			}
			if s[i+1] == '>' {
				return i + 2
			}
			return 0
		case jsx && s[i] == '{':
			end := scanBraces(s, i)
			if end <= 0 {
				return end
			}
			i = end
			continue
		}
		if at == i || !isAlpha(s[i]) && s[i] != '_' && s[i] != ':' {
			return 0
		}
		for i < len(s) && (isAlnum(s[i]) || strings.IndexByte("_:.-", s[i]) >= 0) {
			i++
		}
		eq := skipSpace(s, i)
		if eq == len(s) {
			return needMore
		}
		if s[eq] != '=' {
			continue
		}
		i = skipSpace(s, eq+1)
		if i == len(s) {
			return needMore
		}
		switch c := s[i]; {
		case c == '"' || c == '\'':
			end := strings.IndexByte(s[i+1:], c)
			if end < 0 {
				return needMore
			}
			i += end + 2
		case jsx && c == '{':
			end := scanBraces(s, i)
			if end <= 0 {
				return end
			}
			i = end
		case jsx:
			return 0
		default:
			from := i
			for i < len(s) && !isSpace(s[i]) && strings.IndexByte("\"'=<>`", s[i]) < 0 {
				i++
			}
			if i == from {
				return 0
			}
		}
	}
}

func scanBraces(s string, i int) int {
	var nested []byte
	for i < len(s) {
		c := s[i]
		if n := len(nested); n > 0 && nested[n-1] == '`' {
			switch {
			case c == '\\':
				i++
			case c == '`':
				nested = nested[:n-1]
			case c == '$' && i+1 < len(s) && s[i+1] == '{':
				nested = append(nested, '{')
				i++
			}
			i++
			continue
		}
		switch {
		case c == '{':
			nested = append(nested, '{')
		case c == '}':
			if nested = nested[:len(nested)-1]; len(nested) == 0 {
				return i + 1
			}
		case c == '`':
			nested = append(nested, '`')
		case c == '"' || c == '\'':
			for j := i + 1; j < len(s) && s[j] != '\n'; j++ {
				if s[j] == '\\' {
					j++
				} else if s[j] == c {
					i = j
					break
				}
			}
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return needMore
			}
			i += end + 3
		case strings.HasPrefix(s[i:], "//") && (i == 0 || s[i-1] != ':'):
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				if j := strings.IndexByte(s[i:], '}'); j >= 0 {
					i += j - 1
					break
				}
				return needMore
			}
			i += end
		}
		i++
	}
	return needMore
}
