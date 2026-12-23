package mdparse

import (
	"html"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Style uint32

const (
	SBold Style = 1 << iota
	SItalic
	SCode
	SStrike
	SLink
	SImage
	SHTML
	SBreak
	SFootnote
	SMath
	SDisplay
	SMark
	SUnder
	SSub
	SSup
	SKey
	SExpr
	SSmall
)

type Span struct {
	Text  string
	Style Style
	URL   string
	Title string
	Src   string
	Width int
}

type Link struct {
	Text  string
	URL   string
	Image bool
	Src   string
}

const (
	NoteURL = "footnote:"
	WikiURL = "wiki:"
)

func ParseInline(s string, refs *Refs) []Span { return AppendInline(nil, s, refs) }

func AppendInline(reused []Span, s string, refs *Refs) []Span {
	if s != "" && !mayHoldMarkup(s) {
		return append(reused[:0], Span{Text: s})
	}
	spans := parseInlineInto(reused, s, refs)
	if strings.IndexByte(s, '<') >= 0 {
		spans = applyInlineTags(spans, refs)
	}
	return merge(spans)
}

func merge(in []Span) []Span {
	out := in[:0]
	for _, s := range in {
		if s.Text == "" && s.Style&(SBreak|SImage) == 0 {
			continue
		}
		const alone = SBreak | SImage | SMath | SFootnote | SKey | SExpr
		if n := len(out); n > 0 && s.Style&alone == 0 && out[n-1].Style == s.Style && out[n-1].URL == s.URL && out[n-1].Title == s.Title {
			out[n-1].Text += s.Text
			continue
		}
		out = append(out, s)
	}
	return out
}

func isPunct(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

func isASCIIPunct(c byte) bool {
	return c > ' ' && c < 0x7f && !isAlnum(c)
}

type delim struct {
	span        int
	ch          byte
	n, orig     int
	open, close bool
}

func newDelim(s string, i, n, span int) delim {
	prev, next := ' ', ' '
	if i > 0 {
		prev, _ = utf8.DecodeLastRuneInString(s[:i])
	}
	if i+n < len(s) {
		next, _ = utf8.DecodeRuneInString(s[i+n:])
	}
	left := !unicode.IsSpace(next) && (!isPunct(next) || unicode.IsSpace(prev) || isPunct(prev))
	right := !unicode.IsSpace(prev) && (!isPunct(prev) || unicode.IsSpace(next) || isPunct(next))
	d := delim{span: span, ch: s[i], n: n, orig: n, open: left, close: right}
	if d.ch == '_' {
		d.open = left && (!right || isPunct(prev))
		d.close = right && (!left || isPunct(next))
	}
	return d
}

func needsEqualCounts(c byte) bool { return c == '~' || c == '=' || c == '+' }

func emphasize(out []Span, ds []delim) {
	bottom := map[[3]int]int{}
	for c := range ds {
		for ds[c].close && ds[c].n > 0 {
			key := [3]int{int(ds[c].ch), ds[c].orig % 3, 0}
			if needsEqualCounts(ds[c].ch) {
				key[1] = ds[c].n
			}
			if ds[c].open {
				key[2] = 1
			}
			low := bottom[key]
			o := c - 1
			for ; o >= low; o-- {
				a, b := ds[o], ds[c]
				if a.ch != b.ch || !a.open || a.n == 0 {
					continue
				}
				if needsEqualCounts(a.ch) && a.n != b.n {
					continue
				}
				if !needsEqualCounts(a.ch) && (a.close || b.open) && (a.orig+b.orig)%3 == 0 && (a.orig%3 != 0 || b.orig%3 != 0) {
					continue
				}
				break
			}
			if o < low {
				bottom[key] = c
				break
			}
			use, style := 1, SItalic
			switch {
			case ds[c].ch == '~':
				use, style = ds[c].n, SStrike
			case ds[c].ch == '=':
				use, style = 2, SMark
			case ds[c].ch == '+':
				use, style = 2, SUnder
			case ds[o].n >= 2 && ds[c].n >= 2:
				use, style = 2, SBold
			}
			for k := ds[o].span + 1; k < ds[c].span; k++ {
				out[k].Style |= style
			}
			for k := o + 1; k < c; k++ {
				ds[k].open, ds[k].close = false, false
			}
			for _, k := range []int{o, c} {
				ds[k].n -= use
				out[ds[k].span].Text = out[ds[k].span].Text[use:]
			}
		}
	}
}

type bracket struct {
	span   int
	pos    int
	delims int
	image  bool
	active bool
}

type inlineReader struct {
	s          string
	refs       *Refs
	out        []Span
	delims     []delim
	brackets   []bracket
	plainStart int
}

var startsMarkup = func() (t [256]bool) {
	for _, c := range "\\`*_[]!<&~=+^$:@\n{w" {
		t[c] = true
	}
	return t
}()

func parseInline(s string, refs *Refs) []Span { return parseInlineInto(nil, s, refs) }

func parseInlineInto(reused []Span, s string, refs *Refs) []Span {
	p := inlineReader{s: s, refs: refs, out: reused[:0]}
	for i := 0; i < len(s); {
		for i < len(s) && !startsMarkup[s[i]] {
			i++
		}
		if i == len(s) {
			break
		}
		if n := p.readSpecial(i); n > 0 {
			i += n
			p.plainStart = i
		} else {
			i++
		}
	}
	p.endPlainText(len(s))
	emphasize(p.out, p.delims)
	return p.out
}

func (p *inlineReader) endPlainText(to int) {
	if to > p.plainStart {
		p.out = append(p.out, Span{Text: p.s[p.plainStart:to]})
	}
	p.plainStart = to
}

func (p *inlineReader) add(i int, sp Span) {
	p.endPlainText(i)
	p.out = append(p.out, sp)
}

func (p *inlineReader) readSpecial(i int) int {
	s := p.s
	switch c := s[i]; c {
	case '\\':
		if i+1 == len(s) {
			return 0
		}
		if s[i+1] == '\n' {
			p.add(i, Span{Style: SBreak})
			return 2 + indentOf(s[i+2:])
		}
		if isASCIIPunct(s[i+1]) {
			p.add(i, Span{Text: s[i+1 : i+2]})
			return 2
		}
	case '\n':
		end := i
		for end > p.plainStart && s[end-1] == ' ' {
			end--
		}
		if i-end >= 2 {
			p.add(end, Span{Style: SBreak})
		} else {
			p.add(end, Span{Text: " "})
		}
		return 1 + indentOf(s[i+1:])
	case '`':
		return p.code(i)
	case '*', '_', '~', '=', '+':
		n := countRun(s, i, c)
		if n == 1 && (c == '=' || c == '+' || c == '_' && i > 0 && i+1 < len(s) && isAlnum(s[i-1]) && isAlnum(s[i+1])) {
			return 0
		}
		if (c != '=' && c != '+' || n == 2) && (c != '~' || n <= 2) {
			p.endPlainText(i)
			p.delims = append(p.delims, newDelim(s, i, n, len(p.out)))
			p.out = append(p.out, Span{Text: s[i : i+n]})
			return n
		}
		p.add(i, Span{Text: s[i : i+n]})
		return n
	case '^':
		if n := superscript(s, i); n > 0 {
			p.add(i, Span{Text: s[i+1 : i+n-1], Style: SSup})
			return n
		}
	case '!':
		if i+1 < len(s) && s[i+1] == '[' {
			if n := p.wiki(i+1, true); n > 0 {
				return n + 1
			}
			p.add(i, Span{Text: "!["})
			p.brackets = append(p.brackets, bracket{len(p.out) - 1, i + 2, len(p.delims), true, true})
			return 2
		}
	case '[':
		if n := p.footnote(i); n > 0 {
			return n
		}
		if n := p.wiki(i, false); n > 0 {
			return n
		}
		p.add(i, Span{Text: "["})
		p.brackets = append(p.brackets, bracket{len(p.out) - 1, i + 1, len(p.delims), false, true})
		return 1
	case ']':
		return p.closeBracket(i)
	case '&':
		if text, n := entity(s[i:]); n > 0 {
			p.add(i, Span{Text: text})
			return n
		}
	case '<':
		return p.angle(i)
	case '$':
		return p.math(i)
	case '{':
		if p.refs != nil && p.refs.MDX {
			return p.expression(i)
		}
	case ':', 'w', '@':
		within := len(s)
		if len(p.brackets) > 0 {
			if j := strings.IndexByte(s[i:], ']'); j >= 0 {
				within = i + j
			}
		}
		if start, end, url := autolink(s[:within], i, p.plainStart); end > 0 {
			p.add(start, Span{Text: s[start:end], Style: SLink, URL: url})
			return end - i
		}
		if c == ':' {
			if text, n := emoji(s[i:]); n > 0 {
				p.add(i, Span{Text: text})
				return n
			}
		}
	}
	return 0
}

func (p *inlineReader) code(i int) int {
	s := p.s
	n := countRun(s, i, '`')
	for j := i + n; j < len(s); {
		if s[j] != '`' {
			j++
			continue
		}
		m := countRun(s, j, '`')
		if m != n {
			j += m
			continue
		}
		code := strings.ReplaceAll(s[i+n:j], "\n", " ")
		if len(code) >= 2 && code[0] == ' ' && code[len(code)-1] == ' ' && !isBlank(code) {
			code = code[1 : len(code)-1]
		}
		p.add(i, Span{Text: code, Style: SCode})
		return j + n - i
	}
	p.add(i, Span{Text: s[i : i+n]})
	return n
}

func superscript(s string, i int) int {
	end := strings.IndexByte(s[i+1:], '^')
	if end <= 0 || end > 40 || strings.ContainsAny(s[i+1:i+1+end], " \n") {
		return 0
	}
	n := end + 2
	if i+n < len(s) && isAlnum(s[i+n]) || i == 0 {
		return 0
	}
	return n
}

func (p *inlineReader) footnote(i int) int {
	s := p.s
	if p.refs == nil || i+3 > len(s) || s[i+1] != '^' {
		return 0
	}
	end := strings.IndexByte(s[i:], ']')
	if end < 3 {
		return 0
	}
	label := foldLabel(s[i+2 : i+end])
	if _, defined := p.refs.Notes[label]; !defined && p.refs.mentioned == nil {
		return 0
	}
	if p.refs.mentioned != nil {
		*p.refs.mentioned = append(*p.refs.mentioned, label)
	}
	p.add(i, Span{Text: s[i+2 : i+end], Style: SFootnote, URL: NoteURL + label})
	return end + 1
}

func (p *inlineReader) wiki(i int, embed bool) int {
	s := p.s
	if !strings.HasPrefix(s[i:], "[[") {
		return 0
	}
	end := strings.Index(s[i:], "]]")
	if end < 3 {
		return 0
	}
	inner := s[i+2 : i+end]
	if isSpace(inner[0]) || isSpace(inner[len(inner)-1]) || strings.ContainsAny(inner, "[]\n`") || i+end+2 < len(s) && s[i+end+2] == '(' {
		return 0
	}
	if p.refs != nil {
		if _, ok := p.refs.Links[foldLabel(inner)]; ok {
			return 0
		}
	}
	target, shown, named := strings.Cut(strings.ReplaceAll(inner, `\|`, "|"), "|")
	if !named {
		shown = strings.TrimPrefix(target, "#")
	}
	sp := Span{Text: shown, Style: SLink, URL: WikiURL + target}
	if embed && isImageName(target) {
		sp = Span{Text: target, Style: SImage, URL: target, Src: target}
	}
	if embed {
		i--
	}
	p.add(i, sp)
	return end + 2
}

func isImageName(s string) bool {
	dot := strings.LastIndexByte(s, '.')
	return dot > 0 && slices.Contains([]string{".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp"}, strings.ToLower(s[dot:]))
}

func (p *inlineReader) closeBracket(i int) int {
	n := len(p.brackets)
	if n == 0 {
		return 0
	}
	b := p.brackets[n-1]
	p.brackets = p.brackets[:n-1]
	if !b.active {
		return 0
	}
	ref, used, ok := p.target(b, i)
	if !ok {
		return 0
	}
	p.endPlainText(i)
	emphasize(p.out[:], p.delims[b.delims:])
	p.delims = p.delims[:b.delims]
	p.out[b.span].Text = ""
	if b.image {
		var alt strings.Builder
		for _, sp := range p.out[b.span+1:] {
			if sp.Style&SBreak != 0 {
				alt.WriteByte(' ')
			}
			if sp.Style&SHTML == 0 {
				alt.WriteString(sp.Text)
			}
		}
		p.out = append(p.out[:b.span+1], Span{Text: alt.String(), Style: SImage, URL: ref.URL, Src: ref.URL, Title: ref.Title})
		return used + 1
	}
	for k := b.span + 1; k < len(p.out); k++ {
		sp := &p.out[k]
		if sp.Style&(SHTML|SFootnote) != 0 {
			continue
		}
		if sp.Style |= SLink; sp.Style&SImage == 0 {
			sp.Title = ref.Title
		}
		sp.URL = ref.URL
	}
	if b.span+1 == len(p.out) {
		p.out = append(p.out, Span{Style: SLink, URL: ref.URL})
	}
	for k := range p.brackets {
		if !p.brackets[k].image {
			p.brackets[k].active = false
		}
	}
	return used + 1
}

func (p *inlineReader) target(b bracket, i int) (Ref, int, bool) {
	s := p.s
	rest := s[i+1:]
	if strings.HasPrefix(rest, "(") {
		if ref, n, ok := inlineTarget(rest); ok {
			return ref, n, true
		}
	}
	if p.refs == nil || len(p.refs.Links) == 0 {
		return Ref{}, 0, false
	}
	label, used := s[b.pos:i], 0
	if inner, n, ok := linkLabel(rest); ok {
		label, used = inner, n
	} else if strings.HasPrefix(rest, "[]") {
		used = 2
	}
	if used == 0 || used == 2 {
		if _, n, ok := linkLabel("[" + label + "]"); !ok || n != len(label)+2 {
			return Ref{}, 0, false
		}
	}
	ref, ok := p.refs.Links[foldLabel(label)]
	return ref, used, ok
}

func linkLabel(s string) (string, int, bool) {
	if s == "" || s[0] != '[' {
		return "", 0, false
	}
	for i := 1; i < len(s) && i < 1001; i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			return "", 0, false
		case ']':
			return s[1:i], i + 1, strings.TrimSpace(s[1:i]) != ""
		}
	}
	return "", 0, false
}

func foldLabel(s string) string {
	s = strings.ToLower(strings.Join(strings.Fields(s), " "))
	return strings.ReplaceAll(s, "ß", "ss")
}

func inlineTarget(s string) (Ref, int, bool) {
	i := skipSpace(s, 1)
	if i < len(s) && s[i] == ')' {
		return Ref{}, i + 1, true
	}
	dest, n, ok := destination(s[i:])
	if !ok {
		return Ref{}, 0, false
	}
	i += n
	end := skipSpace(s, i)
	title := ""
	if end > i && end < len(s) && s[end] != ')' {
		t, n, ok := linkTitle(s[end:])
		if !ok {
			return Ref{}, 0, false
		}
		title, end = t, skipSpace(s, end+n)
	}
	if end >= len(s) || s[end] != ')' {
		return Ref{}, 0, false
	}
	return Ref{dest, title}, end + 1, true
}

func destination(s string) (string, int, bool) {
	if s == "" {
		return "", 0, false
	}
	if s[0] == '<' {
		for i := 1; i < len(s); i++ {
			switch s[i] {
			case '\\':
				i++
			case '\n', '<':
				return "", 0, false
			case '>':
				return unescape(s[1:i]), i + 1, true
			}
		}
		return "", 0, false
	}
	depth, i := 0, 0
loop:
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]):
			i++
		case c == '(':
			depth++
		case c == ')':
			if depth == 0 {
				break loop
			}
			depth--
		case c <= ' ' || c == 0x7f:
			break loop
		}
	}
	return unescape(s[:i]), i, i > 0 && depth == 0
}

func linkTitle(s string) (string, int, bool) {
	end := s[0]
	switch end {
	case '"', '\'':
	case '(':
		end = ')'
	default:
		return "", 0, false
	}
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == '\\':
			i++
		case s[i] == end:
			return unescape(s[1:i]), i + 1, true
		case s[i] == '(' && end == ')', s[i] == '\n' && i+1 < len(s) && isBlank(strings.SplitN(s[i+1:], "\n", 2)[0]):
			return "", 0, false
		}
	}
	return "", 0, false
}

func parseReference(lines []string) (label string, ref Ref, n int, ok bool) {
	s := strings.Join(lines, "\n")
	label, i, ok := linkLabel(s)
	if !ok || i >= len(s) || s[i] != ':' || label[0] == '^' {
		return "", Ref{}, 0, false
	}
	i = skipSpace(s, i+1)
	dest, used, ok := destination(s[i:])
	if !ok {
		return "", Ref{}, 0, false
	}
	i += used
	lineEnds := func(at int) bool {
		rest, _, _ := strings.Cut(s[at:], "\n")
		return isBlank(rest)
	}
	at := skipSpace(s, i)
	if at > i && at < len(s) {
		if title, used, ok := linkTitle(s[at:]); ok && lineEnds(at+used) {
			return strings.TrimSpace(label), Ref{dest, title}, strings.Count(s[:at+used], "\n") + 1, true
		}
	}
	if !lineEnds(i) {
		return "", Ref{}, 0, false
	}
	return strings.TrimSpace(label), Ref{dest, ""}, strings.Count(s[:i], "\n") + 1, true
}

func unescape(s string) string {
	if strings.IndexByte(s, '\\') < 0 && strings.IndexByte(s, '&') < 0 {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]) {
			i++
		} else if s[i] == '&' {
			if text, n := entity(s[i:]); n > 0 {
				b.WriteString(text)
				i += n - 1
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func Escape(s string) string { return escapeBytes(s, "\\`*_[]!<&~=+^$:@{") }

func escapeBytes(s, marks string) string {
	if !strings.ContainsAny(s, marks) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(marks, s[i]) >= 0 {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

const longestEntity = 34

func entity(s string) (text string, used int) {
	end := strings.IndexByte(s[:min(len(s), longestEntity)], ';')
	if end < 2 {
		return "", 0
	}
	name, used := s[1:end], end+1
	if name[0] == '#' {
		return numericEntity(name[1:], used)
	}
	if strings.ContainsFunc(name, func(r rune) bool { return r >= 0x80 || !isAlnum(byte(r)) }) || !isAlpha(name[0]) {
		return "", 0
	}
	switch name {
	case "amp":
		return "&", used
	case "lt":
		return "<", used
	case "gt":
		return ">", used
	case "quot":
		return `"`, used
	case "nbsp":
		return "\u00a0", used
	}
	text = html.UnescapeString(s[:used])
	if text == s[:used] || strings.HasSuffix(text, ";") && name != "semi" {
		return "", 0
	}
	return text, used
}

func numericEntity(digits string, used int) (string, int) {
	base, mostDigits := 10, 7
	if len(digits) > 1 && digits[0]|0x20 == 'x' {
		digits, base, mostDigits = digits[1:], 16, 6
	}
	code, err := strconv.ParseUint(digits, base, 32)
	if err != nil || len(digits) > mostDigits || digits[0] == '+' || digits[0] == '-' {
		return "", 0
	}
	if code == 0 || code > unicode.MaxRune || !utf8.ValidRune(rune(code)) {
		return "\ufffd", used
	}
	return string(rune(code)), used
}

const longestScheme = 32

func bracketedAddress(s string) (address string, used int) {
	end := strings.IndexByte(s, '>')
	if end < 0 || strings.ContainsAny(s[1:end], " <\n\t") {
		return "", 0
	}
	inner := s[1:end]
	scheme, _, ok := strings.Cut(inner, ":")
	isScheme := ok && len(scheme) >= 2 && len(scheme) <= longestScheme && isAlpha(scheme[0]) &&
		!strings.ContainsFunc(scheme, func(r rune) bool { return r >= 0x80 || !isAlnum(byte(r)) && !strings.ContainsRune("+.-", r) })
	if !isScheme {
		return "", 0
	}
	return inner, end + 1
}

const marksInMailbox = ".!#$%&'*+/=?^_`{|}~-"

func bracketedEmail(s string) (address string, used int) {
	end := strings.IndexByte(s, '>')
	if end < 0 {
		return "", 0
	}
	inner := s[1:end]
	mailbox, domain, ok := strings.Cut(inner, "@")
	isBad := func(text, marks string) bool {
		return text == "" || strings.ContainsFunc(text, func(r rune) bool { return r >= 0x80 || !isAlnum(byte(r)) && !strings.ContainsRune(marks, r) })
	}
	if !ok || isBad(mailbox, marksInMailbox) {
		return "", 0
	}
	const longestLabel = 63
	for label := range strings.SplitSeq(domain, ".") {
		if isBad(label, "-") || len(label) > longestLabel || label[0] == '-' || label[len(label)-1] == '-' {
			return "", 0
		}
	}
	return inner, end + 1
}

func (p *inlineReader) angle(i int) int {
	s := p.s[i:]
	jsx := p.refs != nil && p.refs.MDX
	if !jsx {
		if address, used := bracketedAddress(s); used > 0 {
			p.add(i, Span{Text: address, Style: SLink, URL: address})
			return used
		}
		if address, used := bracketedEmail(s); used > 0 {
			p.add(i, Span{Text: address, Style: SLink, URL: "mailto:" + address})
			return used
		}
	}
	end := scanTag(s, 0, jsx)
	if end <= 0 && !jsx {
		end = 0
		for _, w := range [][2]string{{"<!--", "-->"}, {"<?", "?>"}, {"<![CDATA[", "]]>"}, {"<!", ">"}} {
			if !strings.HasPrefix(s, w[0]) {
				continue
			}
			from := len(w[0])
			if w[0] == "<!--" {
				from = 2
			} else if w[0] == "<!" && (len(s) < 3 || !isAlpha(s[2])) {
				continue
			}
			if j := strings.Index(s[from:], w[1]); j >= 0 {
				end = from + j + len(w[1])
			}
			break
		}
	}
	if end <= 0 {
		return 0
	}
	p.add(i, Span{Text: s[:end], Style: SHTML})
	return end
}

func (p *inlineReader) math(i int) int {
	s := p.s
	if i > 0 && (isAlnum(s[i-1]) || s[i-1] == '\\') {
		return 0
	}
	n := countRun(s, i, '$')
	if n > 2 {
		p.add(i, Span{Text: s[i : i+n]})
		return n
	}
	style := SMath
	mark := s[i : i+n]
	from := i + n
	if n == 2 {
		style |= SDisplay
	} else if from < len(s) && s[from] == '`' {
		if end := strings.Index(s[from:], "`$"); end > 1 {
			p.add(i, Span{Text: s[from+1 : from+end], Style: SMath})
			return n + end + 2
		}
	}
	if from >= len(s) || n == 1 && isSpace(s[from]) {
		return 0
	}
	for j := from; j < len(s); j++ {
		switch {
		case s[j] == '\\':
			j++
		case s[j] == '`':
			return 0
		case s[j] != '$' || !strings.HasPrefix(s[j:], mark) || j == from:
		case n == 1 && (isSpace(s[j-1]) || j+1 < len(s) && isDigit(s[j+1])):
			return 0
		default:
			p.add(i, Span{Text: strings.TrimSpace(strings.ReplaceAll(s[from:j], "\n", " ")), Style: style})
			return j + n - i
		}
	}
	return 0
}

func (p *inlineReader) expression(i int) int {
	end := scanBraces(p.s, i)
	if end <= 0 {
		return 0
	}
	value, known := p.refs.valueOf(p.s[i+1 : end-1])
	if known {
		p.add(i, Span{Text: value})
	} else {
		p.add(i, Span{Text: p.s[i:end], Style: SExpr})
	}
	return end - i
}

func autolink(s string, i, from int) (start, end int, url string) {
	switch s[i] {
	case 'w':
		if !strings.HasPrefix(s[i:], "www.") || i > 0 && !strings.ContainsRune(" \n*_~(", rune(s[i-1])) {
			return 0, 0, ""
		}
		if n := addressEnd(s[i:], false); n > 0 {
			return i, i + n, "http://" + s[i:i+n]
		}
	case ':':
		if !strings.HasPrefix(s[i:], "://") {
			return 0, 0, ""
		}
		start = i
		for start > from && isAlpha(s[start-1]) {
			start--
		}
		switch s[start:i] {
		case "http", "https", "ftp":
		default:
			return 0, 0, ""
		}
		if start > 0 && isDigit(s[start-1]) {
			return 0, 0, ""
		}
		if n := addressEnd(s[i+3:], true); n > 0 {
			return start, i + 3 + n, s[start : i+3+n]
		}
	case '@':
		return email(s, i, from)
	}
	return 0, 0, ""
}

func email(s string, i, from int) (start, end int, url string) {
	start = i
	for start > from && (isAlnum(s[start-1]) || strings.IndexByte(".-_+", s[start-1]) >= 0) {
		start--
	}
	if start == i {
		return 0, 0, ""
	}
	prefix := "mailto:"
	for _, scheme := range []string{"mailto:", "xmpp:"} {
		if at := start - len(scheme); at >= from && s[at:start] == scheme && (at == 0 || !isAlnum(s[at-1])) {
			start, prefix = at, ""
		}
	}
	end = i + 1
	dots := 0
	for end < len(s) && (isAlnum(s[end]) || strings.IndexByte("-_.", s[end]) >= 0) {
		if s[end] == '.' {
			if end+1 == len(s) || !isAlnum(s[end+1]) {
				break
			}
			dots++
		}
		end++
	}
	if dots == 0 || s[end-1] == '-' || s[end-1] == '_' {
		return 0, 0, ""
	}
	if strings.HasPrefix(s[start:], "xmpp:") && end < len(s) && s[end] == '/' {
		j := end + 1
		for j < len(s) && (isAlnum(s[j]) || s[j] == '@' || s[j] == '.') {
			j++
		}
		for j > end+1 && s[j-1] == '.' {
			j--
		}
		if j > end+1 {
			end = j
		}
	}
	return start, end, prefix + s[start:end]
}

func addressEnd(s string, short bool) int {
	n, dots := 0, 0
	under := [2]bool{}
	for n < len(s) {
		c := s[n]
		if c == '.' {
			dots++
			under[0], under[1] = under[1], false
		} else if c == '_' {
			under[1] = true
		} else if c < 0x80 && !isAlnum(c) && c != '-' {
			break
		}
		n++
	}
	if n == 0 || under[0] || under[1] || dots == 0 && !short || s[0] == '.' || s[0] == '-' {
		return 0
	}
	for n < len(s) && !isSpace(s[n]) && s[n] != '<' {
		n++
	}
	for n > 0 {
		switch c := s[n-1]; {
		case strings.IndexByte("?!.,:*_~'\"|", c) >= 0:
		case c == ')' && strings.Count(s[:n], ")") > strings.Count(s[:n], "("):
		case c == ']' && strings.Count(s[:n], "]") > strings.Count(s[:n], "["):
		case c == ';':
			j := n - 2
			for j > 0 && isAlnum(s[j]) {
				j--
			}
			if j < n-2 && s[j] == '&' {
				n = j + 1
			}
		default:
			return n
		}
		n--
	}
	return 0
}

func mayHoldMarkup(s string) bool {
	for i := range len(s) {
		if startsMarkup[s[i]] && (s[i] != 'w' || strings.HasPrefix(s[i:], "www.")) {
			return true
		}
	}
	return false
}

func PlainText(s string, refs *Refs) string {
	if !mayHoldMarkup(s) {
		return strings.TrimSpace(s)
	}
	var b strings.Builder
	hasUnnamedImage := false
	for _, sp := range ParseInline(s, refs) {
		switch {
		case sp.Style&SBreak != 0:
			b.WriteByte(' ')
		case sp.Style&(SHTML|SFootnote) != 0:
		case sp.Text == "" && sp.Style&SImage != 0:
			hasUnnamedImage = true
		default:
			b.WriteString(sp.Text)
		}
	}
	text := strings.TrimSpace(b.String())
	if text == "" && hasUnnamedImage {
		return "image"
	}
	return text
}

func mayHoldLinks(s string) bool {
	return strings.IndexByte(s, '[') >= 0 || strings.IndexByte(s, '<') >= 0 || strings.IndexByte(s, '@') >= 0 ||
		strings.Contains(s, "://") || strings.Contains(s, "www.")
}

func Links(s string, refs *Refs) []Link {
	if !mayHoldLinks(s) {
		return nil
	}
	var out []Link
	spans := ParseInline(s, refs)
	for k := 0; k < len(spans); k++ {
		sp := spans[k]
		if sp.URL == "" {
			continue
		}
		l := Link{Text: sp.Text, URL: sp.URL, Image: sp.Style&SImage != 0 && sp.Style&SLink == 0, Src: sp.Src}
		if sp.Style&SFootnote == 0 {
			for k+1 < len(spans) && spans[k+1].URL == sp.URL && spans[k+1].Style&SImage == sp.Style&SImage {
				k++
				l.Text += spans[k].Text
			}
		}
		out = append(out, l)
	}
	return out
}

func (b *Book) BlockLinks(block Block) []Link {
	switch block.Kind {
	case KHeading, KParagraph, KListItem, KTerm, KOpen:
		out := Links(block.Text, b.Refs)
		if block.URL != "" {
			out = append(out, Link{Text: block.Text, URL: block.URL})
		}
		return out
	case KTable:
		var out []Link
		for _, c := range block.Header {
			out = append(out, Links(c, b.Refs)...)
		}
		for _, r := range block.Rows {
			for _, c := range r {
				out = append(out, Links(c, b.Refs)...)
			}
		}
		return out
	case KRefDef:
		return []Link{{Text: block.Label, URL: block.URL}}
	}
	return nil
}
