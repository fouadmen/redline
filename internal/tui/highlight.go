package tui

import "strings"

// A small highlighter. It knows what comments, strings, numbers and keywords
// look like in each language, and works out the rest from shape: a name before
// a bracket is a function, a capital letter is a type.

type grammar struct {
	comment []string // start of a comment that runs to the end of the line
	open    string   // start and end of a longer one
	shut    string
	quotes  string
	words   map[string]bool
	consts  map[string]bool
	anycase bool
	plain   bool // no functions or types
}

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var constants = words("true false nil null None True False undefined NaN self this super")

var cLike = &grammar{comment: []string{"//"}, open: "/*", shut: "*/", quotes: "\"'`", consts: constants, words: words(`
	abstract as async await break case catch class const continue debugger declare default defer delete do else enum export extends
	extern final finally fn for foreach from func function get go goto if impl implements import in infer instanceof interface is keyof
	let loop macro match mod module move mut namespace new of operator override package private protected pub public range readonly ref
	register return sealed select set sizeof static struct switch template throw throws trait try type typedef typeof union unsafe use using
	val var virtual void volatile when where while with yield chan map string int bool byte float double char long short unsigned signed
	number boolean any unknown never object u8 u16 u32 u64 i8 i16 i32 i64 f32 f64 usize isize str error def lazy guard protocol extension`)}

var grammars = map[string]*grammar{
	"python": {comment: []string{"#"}, quotes: "\"'", consts: constants, words: words(`and as assert async await break case class continue def
		del elif else except finally for from global if import in is lambda match nonlocal not or pass raise return try while with yield`)},
	"ruby": {comment: []string{"#"}, quotes: "\"'`", consts: constants, words: words(`alias and begin break case class def defined do else elsif end
		ensure for if in module next not or redo require rescue retry return then undef unless until when while yield attr_accessor attr_reader`)},
	"shell": {comment: []string{"#"}, quotes: "\"'`", plain: true, consts: words("true false"), words: words(`if then else elif fi for in do done while until case esac function
		select time export local readonly declare return exit set unset source alias cd echo sudo eval exec trap shift`)},
	"sql": {comment: []string{"--"}, open: "/*", shut: "*/", quotes: "'\"`", anycase: true, consts: words("true false null"), words: words(`select from where and or not in is as on join left
		right inner outer full cross group by order having limit offset insert into values update set delete create table alter drop index view primary key
		foreign references constraint unique default check cascade distinct union all case when then else end exists between like returning with begin commit
		rollback grant revoke if add column type using asc desc over partition int integer bigint text varchar boolean timestamp date json jsonb uuid serial`)},
	"lua": {comment: []string{"--"}, quotes: "\"'", consts: constants, words: words(`and break do else elseif end for function goto if in local not or
		repeat return then until while`)},
	"data": {comment: []string{"#", "//"}, quotes: "\"'", plain: true, consts: words("true false null yes no on off")},
	"css":  {open: "/*", shut: "*/", quotes: "\"'", plain: true},
	"lisp": {comment: []string{";"}, quotes: "\"", consts: words("nil t true false"), words: words("def defn defun let lambda fn if cond when unless do loop recur ns require setq")},
}

var languages = func() map[string]string {
	m := map[string]string{}
	for g, names := range map[string]string{
		"":       "go rust rs js javascript jsx ts typescript tsx java kotlin kt swift c h cpp c++ cc cs csharp c# scala dart php zig proto protobuf solidity groovy graphql gql hcl terraform tf prisma",
		"python": "python py python3 starlark bzl",
		"ruby":   "ruby rb elixir ex exs crystal",
		"shell":  "sh bash shell zsh fish console shell-session powershell ps1 dockerfile docker makefile make just",
		"sql":    "sql postgresql postgres mysql sqlite plpgsql",
		"lua":    "lua haskell hs",
		"data":   "yaml yml toml json json5 jsonc jsonl ini env dotenv conf properties nginx",
		"css":    "css scss sass less",
		"lisp":   "lisp clojure clj elisp scheme",
	} {
		for _, n := range strings.Fields(names) {
			m[n] = g
		}
	}
	return m
}()

// highlight colors code and returns its lines.
func highlight(code []string, lang string, t *theme) [][]span {
	base := style{fg: t.text}
	lang = strings.ToLower(lang)
	switch lang {
	case "diff", "patch":
		return diffLines(code, t)
	case "markdown", "md", "mdx":
		return markdownLines(code, t)
	case "html", "xml", "svg", "vue", "svelte":
		return markupLines(code, t)
	}
	name, known := languages[lang]
	if !known {
		out := make([][]span, len(code))
		for i, l := range code {
			out[i] = []span{{l, base}}
		}
		return out
	}
	g := cLike
	if name != "" {
		g = grammars[name]
	}
	out := make([][]span, len(code))
	inside := "" // what ends the string or comment we are in
	var insideSt style
	for i, l := range code {
		out[i], inside, insideSt = g.line(l, inside, insideSt, name, t)
	}
	return out
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isName(c byte) bool  { return letter(c) || isDigit(c) || c == '_' || c >= 0x80 }

func (g *grammar) line(l, inside string, insideSt style, name string, t *theme) ([]span, string, style) {
	base := style{fg: t.text}
	comment := style{fg: t.note, attr: italic}
	quoted := style{fg: t.str}
	var out line
	i := 0
	if inside != "" {
		j := strings.Index(l, inside)
		if j < 0 {
			return []span{{l, insideSt}}, inside, insideSt
		}
		out.add(l[:j+len(inside)], insideSt)
		i, inside = j+len(inside), ""
	}
	// "key: value" and "key = value"
	if name == "data" || name == "css" {
		trim := strings.TrimLeft(l[i:], " \t-")
		lead := len(l) - i - len(trim)
		end := strings.IndexAny(trim, ":=")
		if strings.HasPrefix(trim, `"`) {
			if j := strings.IndexByte(trim[1:], '"'); j >= 0 && strings.HasPrefix(strings.TrimLeft(trim[j+2:], " "), ":") {
				end = j + 2
			} else {
				end = -1
			}
		}
		if strings.HasPrefix(trim, "[") && strings.HasSuffix(strings.TrimSpace(trim), "]") && strings.IndexByte(trim, ',') < 0 {
			out.add(l[i:], style{fg: t.typ, attr: bold})
			return out.spans, "", base
		}
		if end > 0 && !strings.ContainsAny(trim[:end], "#{}/ ") {
			out.add(l[i:i+lead], style{fg: t.muted})
			out.add(trim[:end], style{fg: t.fn})
			i += lead + end
		}
	}
	for i < len(l) {
		c := l[i]
		rest := l[i:]
		started := false
		for _, m := range g.comment {
			if strings.HasPrefix(rest, m) && (m != "#" || i == 0 || l[i-1] == ' ' || l[i-1] == '\t') && (m != "//" || i == 0 || l[i-1] != ':') {
				out.add(rest, comment)
				return out.spans, "", base
			}
		}
		if g.open != "" && strings.HasPrefix(rest, g.open) {
			j := strings.Index(rest[len(g.open):], g.shut)
			if j < 0 {
				out.add(rest, comment)
				return out.spans, g.shut, comment
			}
			n := len(g.open) + j + len(g.shut)
			out.add(rest[:n], comment)
			i += n
			continue
		}
		for _, q := range []string{`"""`, `'''`} {
			if name == "python" && strings.HasPrefix(rest, q) {
				j := strings.Index(rest[3:], q)
				if j < 0 {
					out.add(rest, quoted)
					return out.spans, q, quoted
				}
				out.add(rest[:j+6], quoted)
				i += j + 6
				started = true
				break
			}
		}
		if started {
			continue
		}
		switch {
		case strings.IndexByte(g.quotes, c) >= 0:
			j := i + 1
			for j < len(l) && l[j] != c {
				if l[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(l) {
				if c == '`' {
					out.add(rest, quoted)
					return out.spans, "`", quoted
				}
				if c == '\'' { // an apostrophe, or a lifetime
					out.add("'", base)
					i++
					continue
				}
				j = len(l) - 1
			}
			out.add(l[i:j+1], quoted)
			i = j + 1
		case isDigit(c):
			j := i
			for j < len(l) && (isName(l[j]) || l[j] == '.' && j+1 < len(l) && isDigit(l[j+1])) {
				j++
			}
			out.add(l[i:j], style{fg: t.num})
			i = j
		case isName(c) || c == '$' || c == '@':
			j := i + 1
			for j < len(l) && (isName(l[j]) || name == "shell" && l[j] == '-' || name == "css" && l[j] == '-') {
				j++
			}
			w := l[i:j]
			look := w
			if g.anycase {
				look = strings.ToLower(w)
			}
			st := base
			switch {
			case g.words[look]:
				st = style{fg: t.key}
			case g.consts[look]:
				st = style{fg: t.num}
			case c == '$' || c == '@':
				st = style{fg: t.typ}
			case name == "shell" && strings.TrimSpace(l[:i]) == "":
				st = style{fg: t.fn}
			case g.plain:
			case j < len(l) && l[j] == '(':
				st = style{fg: t.fn}
			case c >= 'A' && c <= 'Z' && !g.anycase:
				st = style{fg: t.typ}
			}
			out.add(w, st)
			i = j
		case c == '-' && name == "shell" && (i == 0 || l[i-1] == ' ') && i+1 < len(l) && (letter(l[i+1]) || l[i+1] == '-'):
			j := i
			for j < len(l) && l[j] != ' ' && l[j] != '=' {
				j++
			}
			out.add(l[i:j], style{fg: t.typ})
			i = j
		case c == ' ' || c == '\t':
			out.add(l[i:i+1], base)
			i++
		default:
			out.add(l[i:i+1], style{fg: t.muted})
			i++
		}
	}
	return out.spans, "", base
}

func diffLines(code []string, t *theme) [][]span {
	out := make([][]span, len(code))
	for i, l := range code {
		st := style{fg: t.muted}
		switch {
		case strings.HasPrefix(l, "+++"), strings.HasPrefix(l, "---"), strings.HasPrefix(l, "diff "):
			st = style{fg: t.bright, attr: bold}
		case strings.HasPrefix(l, "+"):
			st = style{fg: t.green}
		case strings.HasPrefix(l, "-"):
			st = style{fg: t.red}
		case strings.HasPrefix(l, "@@"):
			st = style{fg: t.violet}
		}
		out[i] = []span{{l, st}}
	}
	return out
}

// markdownLines colors Markdown source lightly, for the source view.
func markdownLines(code []string, t *theme) [][]span {
	out := make([][]span, len(code))
	fenced := false
	for i, l := range code {
		trim := strings.TrimLeft(l, " ")
		var ln line
		switch {
		case strings.HasPrefix(trim, "```"), strings.HasPrefix(trim, "~~~"):
			fenced = !fenced
			ln.add(l, style{fg: t.note})
		case fenced:
			ln.add(l, style{fg: t.str})
		case strings.HasPrefix(trim, "#"):
			ln.add(l, style{fg: t.gold, attr: bold})
		case strings.HasPrefix(trim, ">"):
			ln.add(l, style{fg: t.violet})
		default:
			lead := len(l) - len(trim)
			if n := marker(trim); n > 0 {
				ln.add(l[:lead+n], style{fg: t.gold})
				lead += n
			} else {
				ln.add(l[:lead], style{fg: t.text})
			}
			rest := l[lead:]
			for rest != "" {
				j := strings.IndexAny(rest, "`|[")
				if j < 0 {
					break
				}
				ln.add(rest[:j], style{fg: t.text})
				rest = rest[j:]
				switch rest[0] {
				case '`':
					k := strings.IndexByte(rest[1:], '`')
					if k < 0 {
						k = len(rest) - 2
					}
					ln.add(rest[:k+2], style{fg: t.code})
					rest = rest[k+2:]
				case '|':
					ln.add("|", style{fg: t.note})
					rest = rest[1:]
				case '[':
					k := strings.Index(rest, "](")
					e := -1
					if k > 0 {
						e = strings.IndexByte(rest[k:], ')')
					}
					if e < 0 {
						ln.add("[", style{fg: t.text})
						rest = rest[1:]
						continue
					}
					ln.add(rest[:k+1], style{fg: t.link})
					ln.add(rest[k+1:k+e+1], style{fg: t.note})
					rest = rest[k+e+1:]
				}
			}
			ln.add(rest, style{fg: t.text})
		}
		out[i] = ln.spans
	}
	return out
}

// marker returns the length of a list marker at the start of s.
func marker(s string) int {
	if len(s) > 1 && strings.IndexByte("-*+", s[0]) >= 0 && s[1] == ' ' {
		return 2
	}
	n := 0
	for n < len(s) && isDigit(s[n]) {
		n++
	}
	if n > 0 && n+1 < len(s) && (s[n] == '.' || s[n] == ')') && s[n+1] == ' ' {
		return n + 2
	}
	return 0
}

func markupLines(code []string, t *theme) [][]span {
	out := make([][]span, len(code))
	comment := false
	for i, l := range code {
		var ln line
		for l != "" {
			if comment {
				j := strings.Index(l, "-->")
				if j < 0 {
					ln.add(l, style{fg: t.note, attr: italic})
					break
				}
				ln.add(l[:j+3], style{fg: t.note, attr: italic})
				l, comment = l[j+3:], false
				continue
			}
			j := strings.IndexByte(l, '<')
			if j < 0 {
				ln.add(l, style{fg: t.text})
				break
			}
			ln.add(l[:j], style{fg: t.text})
			l = l[j:]
			if strings.HasPrefix(l, "<!--") {
				comment = true
				continue
			}
			end := strings.IndexByte(l, '>')
			if end < 0 {
				end = len(l) - 1
			}
			tag := l[:end+1]
			l = l[end+1:]
			k := strings.IndexAny(tag, " \t>")
			if k < 0 {
				k = len(tag)
			}
			ln.add(tag[:k], style{fg: t.key})
			for k < len(tag) {
				if tag[k] == '"' {
					e := strings.IndexByte(tag[k+1:], '"')
					if e < 0 {
						e = len(tag) - k - 2
					}
					ln.add(tag[k:k+e+2], style{fg: t.str})
					k += e + 2
					continue
				}
				ln.add(tag[k:k+1], style{fg: t.fn})
				k++
			}
		}
		out[i] = ln.spans
	}
	return out
}
