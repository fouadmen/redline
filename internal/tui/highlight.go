package tui

import (
	"strings"
	"sync"
)

type highlightMode uint8

const (
	plainText highlightMode = iota
	sourceCode
	diffText
	diffOfCode
	markdownText
)

type highlightState struct {
	current, removed stack
	start            frame
	mode             highlightMode
	inFence, inHunk  bool
}

const (
	spansPerChunk     = 1024
	spansPerLine      = 6
	largestPooledLine = 1 << 16
)

var lexers sync.Pool

func borrowLexer() *lexer {
	if x, ok := lexers.Get().(*lexer); ok {
		return x
	}
	return &lexer{}
}

func returnLexer(x *lexer) {
	if cap(x.row) > spansPerChunk || cap(x.inks) > largestPooledLine {
		return
	}
	clear(x.row[:cap(x.row)])
	clear(x.heredocs[:cap(x.heredocs)])
	x.stack, x.src, x.line = stack{}, "", ""
	lexers.Put(x)
}

func highlight(code []string, lang string, t *theme) [][]span {
	state := highlightStart(code, lang)
	switch state.mode {
	case diffText:
		return diffLines(code, t)
	case markdownText:
		return markdownLines(code, t)
	}
	return state.lines(code, t)
}

func highlightStart(code []string, lang string) highlightState {
	name, diffed := strings.CutPrefix(languageName(lang), "diff-")
	mode, f := startFrame(name, code)
	switch {
	case diffed && mode == sourceCode:
		return highlightState{mode: diffOfCode, start: f, current: stackOf(f), removed: stackOf(f)}
	case diffed:
		return highlightState{mode: diffText}
	case mode == sourceCode:
		return highlightState{mode: sourceCode, current: stackOf(f)}
	}
	return highlightState{mode: mode}
}

func languageName(info string) string {
	name := strings.ToLower(strings.TrimLeft(info, "{."))
	if i := strings.IndexAny(name, ",{}:;"); i >= 0 {
		name = name[:i]
	}
	return name
}

func (s *highlightState) lines(code []string, t *theme) [][]span {
	x := borrowLexer()
	defer returnLexer(x)
	styles := inksOf(t)
	out := make([][]span, len(code))
	var chunk []span
	for i, l := range code {
		x.row = s.appendLine(x, x.row[:0], l, t, &styles)
		if len(x.row) > cap(chunk)-len(chunk) {
			chunk = make([]span, 0, max(len(x.row), min(spansPerChunk, spansPerLine*(len(code)-i))))
		}
		from := len(chunk)
		chunk = append(chunk, x.row...)
		out[i] = chunk[from:len(chunk):len(chunk)]
	}
	return out
}

func (s *highlightState) appendLine(x *lexer, out []span, l string, t *theme, styles *[inkCount]style) []span {
	switch s.mode {
	case sourceCode:
		return x.appendCode(&s.current, out, l, styles)
	case diffText:
		return append(out, span{l, diffStyle(l, t)})
	case diffOfCode:
		return s.appendDiffedCode(x, out, l, t, styles)
	case markdownText:
		return s.appendMarkdown(out, l, t)
	}
	return append(out, span{l, style{fg: t.text}})
}

func (x *lexer) appendCode(st *stack, out []span, l string, styles *[inkCount]style) []span {
	x.stack = *st
	x.scanLine(l)
	*st = x.stack
	return x.appendSpans(out, styles)
}

type alias struct {
	names string
	mode  highlightMode
	kind  kind
	lang  lang
	flags uint16
}

var aliases = [...]alias{
	{names: "diff patch udiff", mode: diffText},
	{names: "markdown md mdx mdown mdwn mkd mkdn mkdown livemd pandoc rmarkdown rmd qmd", mode: markdownText},
	{"go golang", sourceCode, inCode, langGo, 0},
	{"rust rs", sourceCode, inCode, langRust, 0},
	{"javascript js node mjs cjs es es6 jsm jsx javascriptreact", sourceCode, inCode, langJavaScript, 0},
	{"typescript ts cts mts", sourceCode, inCode, langTypeScript, 0},
	{"tsx typescriptreact", sourceCode, inCode, langTSX, 0},
	{"java jav jsh", sourceCode, inCode, langJava, 0},
	{"groovy gvy grt gtpl gradle jenkinsfile", sourceCode, inCode, langGroovy, 0},
	{"kotlin kt kts ktm", sourceCode, inCode, langKotlin, 0},
	{"swift", sourceCode, inCode, langSwift, 0},
	{"c h cats idc", sourceCode, inCode, langC, 0},
	{"cpp c++ cc cxx cp cppm hpp hh hxx h++ inl ipp ixx tpp tcc txx ino arduino", sourceCode, inCode, langCPP, 0},
	{"objective-c objc obj-c objectivec", sourceCode, inCode, langObjC, 0},
	{"c# csharp cs csx cake cakescript linq", sourceCode, inCode, langCSharp, 0},
	{"scala sc sbt kojo mill", sourceCode, inCode, langScala, 0},
	{"dart", sourceCode, inCode, langDart, 0},
	{"php inc php3 php4 php5 phps phpt phtml ctp", sourceCode, inCode, langPHP, 0},
	{"zig zon", sourceCode, inCode, langZig, 0},
	{"proto protobuf protocol-buffer", sourceCode, inCode, langProto, 0},
	{"solidity sol", sourceCode, inCode, langSolidity, 0},
	{"graphql gql graphqls", sourceCode, inCode, langGraphQL, 0},
	{"hcl terraform tf tfvars tofu opentofu nomad tftpl", sourceCode, inCode, langHCL, 0},
	{"prisma", sourceCode, inCode, langPrisma, 0},
	{"python py py3 python3 rusthon pyw pyi gyp gypi starlark bzl bazel star", sourceCode, inCode, langPython, 0},
	{"ruby rb rbx jruby macruby rake rbw gemspec podspec rbi ru crystal cr", sourceCode, inCode, langRuby, 0},
	{"elixir ex exs", sourceCode, inCode, langElixir, 0},
	{"haskell hs hsc hs-boot", sourceCode, inCode, langHaskell, 0},
	{"ocaml ml mli eliom mll mly", sourceCode, inCode, langOCaml, 0},
	{"lua rockspec nse wlua", sourceCode, inCode, langLua, 0},
	{"r rscript splus rd rsx", sourceCode, inCode, langR, 0},
	{"julia jl", sourceCode, inCode, langJulia, 0},
	{"perl cperl pl pm psgi plx", sourceCode, inCode, langPerl, 0},
	{"sql plsql plpgsql pgsql postgresql postgres sqlite tsql t-sql ddl prc udf viw pls pkb pks", sourceCode, inCode, langSQL, 0},
	{"mysql mariadb", sourceCode, inCode, langMySQL, 0},
	{"lisp lsp common-lisp cl asd elisp emacs-lisp el emacs cask eask scheme scm sch sld sls sps ss racket rkt clojure clj cljs cljc cljx edn bb boot", sourceCode, inCode, langLisp, 0},
	{"powershell ps1 pwsh posh psm1 psd1", sourceCode, inCode, langPowerShell, 0},
	{"nix nixos", sourceCode, inCode, langNix, 0},
	{"vim viml vimscript nvim vim-script vimrc", sourceCode, inCode, langVim, 0},
	{"sh bash shell zsh shell-script shellscript envrc ksh bats tmux sbatch slurm zsh-theme command tool", sourceCode, inShell, langShell, expectsCommand},
	{"fish", sourceCode, inShell, langFish, expectsCommand},
	{"console shell-session sh-session bash-session shellsession", sourceCode, inSession, langShell, 0},
	{"dockerfile docker containerfile", sourceCode, inDockerfile, langShell, 0},
	{"makefile make mf mk mak mkfile bsdmake gnumakefile", sourceCode, inMakefile, langMakeShell, 0},
	{"just justfile", sourceCode, inMakefile, langJustShell, 0},
	{"yaml yml", sourceCode, inYAML, langNone, 0},
	{"toml", sourceCode, inTOML, langNone, 0},
	{"json jsonc json5 jsonl geojson topojson sarif har webmanifest avsc gltf tfstate code-workspace json-with-comments", sourceCode, inJSON, langNone, 0},
	{"ini env dotenv conf dosini cfg cnf properties java-properties editorconfig editor-config gitconfig git-config gitmodules desktop service socket timer mount prefs npmrc", sourceCode, inINI, langNone, 0},
	{"css", sourceCode, inCSS, langCSS, 0},
	{"scss sass less less-css", sourceCode, inCSS, langSCSS, 0},
	{"nginx nginxconf vhost", sourceCode, inNginx, langNone, 0},
	{"latex tex sty cls ltx dtx bbx cbx", sourceCode, inLaTeX, langNone, 0},
	{"html htm xhtml hta xht xml svg rss xsd wsdl xsl xslt atom plist xaml csproj", sourceCode, inMarkup, langNone, 0},
	{"vue", sourceCode, inMarkup, langNone, vueTemplate},
	{"svelte", sourceCode, inMarkup, langNone, svelteTemplate},
}

func startFrame(name string, code []string) (highlightMode, frame) {
	for i := range aliases {
		for one := range strings.FieldsSeq(aliases[i].names) {
			if one != name {
				continue
			}
			a := &aliases[i]
			f := frame{kind: a.kind, lang: a.lang, flags: a.flags}
			switch {
			case f.kind == inSession:
				f.set(rootPrompts, !hasDollarPrompt(code))
			case f.lang == langPHP && startsWithMarkup(code):
				f = frame{kind: inMarkup}
			}
			return a.mode, f
		}
	}
	return plainText, frame{}
}

func startsWithMarkup(code []string) bool {
	for _, l := range code {
		if trim := strings.TrimSpace(l); trim != "" {
			return strings.HasPrefix(trim, "<") && !strings.HasPrefix(trim, "<?")
		}
	}
	return false
}

func hasDollarPrompt(code []string) bool {
	for _, l := range code {
		if n, _ := promptLength(l, false); n > 0 {
			return true
		}
	}
	return false
}

func diffStyle(l string, t *theme) style {
	switch {
	case strings.HasPrefix(l, "+++"), strings.HasPrefix(l, "---"), strings.HasPrefix(l, "diff "):
		return style{fg: t.bright, attr: bold}
	case strings.HasPrefix(l, "+"):
		return style{fg: t.green}
	case strings.HasPrefix(l, "-"):
		return style{fg: t.red}
	case strings.HasPrefix(l, "@@"):
		return style{fg: t.violet}
	}
	return style{fg: t.muted}
}

func diffLines(code []string, t *theme) [][]span {
	state := highlightState{mode: diffText}
	return state.lines(code, t)
}

func (s *highlightState) isDiffHeader(l string) bool {
	for _, prefix := range []string{"@@", "diff ", "index ", "--- a/", "+++ b/", "--- /dev/null", "+++ /dev/null"} {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return !s.inHunk && (strings.HasPrefix(l, "--- ") || strings.HasPrefix(l, "+++ "))
}

func (s *highlightState) appendDiffedCode(x *lexer, out []span, l string, t *theme, styles *[inkCount]style) []span {
	if s.isDiffHeader(l) {
		if strings.HasPrefix(l, "@@") {
			s.inHunk = true
			s.current, s.removed = stackOf(s.start), stackOf(s.start)
		}
		if strings.HasPrefix(l, "diff ") {
			s.inHunk = false
		}
		return append(out, span{l, diffStyle(l, t)})
	}
	sign := ""
	if l != "" && strings.IndexByte("+- ", l[0]) >= 0 {
		sign = l[:1]
		out = append(out, span{sign, diffStyle(sign, t).with(bold)})
	}
	body := l[len(sign):]
	switch sign {
	case "+":
		return x.appendCode(&s.current, out, body, styles)
	case "-":
		return x.appendCode(&s.removed, out, body, styles)
	}
	if s.removed != s.current {
		kept := len(out)
		out = x.appendCode(&s.removed, out, body, styles)[:kept]
	} else {
		defer func() { s.removed = s.current }()
	}
	return x.appendCode(&s.current, out, body, styles)
}

type runs struct {
	out      []span
	line     string
	start    int
	from, to int
}

func (r *runs) until(to int, st style) {
	if to <= r.to {
		return
	}
	if n := len(r.out); n > r.start && r.out[n-1].st == st {
		r.out[n-1].text = r.line[r.from:to]
	} else {
		r.from = r.to
		r.out = append(r.out, span{r.line[r.from:to], st})
	}
	r.to = to
}

func markdownLines(code []string, t *theme) [][]span {
	state := highlightState{mode: markdownText}
	return state.lines(code, t)
}

func (s *highlightState) appendMarkdown(out []span, l string, t *theme) []span {
	trim := strings.TrimLeft(l, " ")
	r := runs{out: out, line: l, start: len(out)}
	switch {
	case strings.HasPrefix(trim, "```"), strings.HasPrefix(trim, "~~~"):
		s.inFence = !s.inFence
		r.until(len(l), style{fg: t.note})
	case s.inFence:
		r.until(len(l), style{fg: t.str})
	case strings.HasPrefix(trim, "#"):
		r.until(len(l), style{fg: t.gold, attr: bold})
	case strings.HasPrefix(trim, ">"):
		r.until(len(l), style{fg: t.violet})
	default:
		r.markdownProse(len(l)-len(trim), t)
	}
	return r.out
}

func (r *runs) markdownProse(indent int, t *theme) {
	l, plain := r.line, style{fg: t.text}
	if n := marker(l[indent:]); n > 0 {
		r.until(indent+n, style{fg: t.gold})
	} else {
		r.until(indent, plain)
	}
	target, paren := -1, -1
	for at := r.to; ; {
		j := strings.IndexAny(l[at:], "`|[")
		if j < 0 {
			break
		}
		at += j
		r.until(at, plain)
		switch l[at] {
		case '`':
			end := len(l)
			if k := strings.IndexByte(l[at+1:], '`'); k >= 0 {
				end = at + k + 2
			}
			r.until(end, style{fg: t.code})
			at = end
		case '|':
			at++
			r.until(at, style{fg: t.note})
		case '[':
			if target < at {
				target, paren = indexFrom(l, at, "]("), -1
			}
			if paren < target && target < len(l) {
				paren = indexFrom(l, target, ")")
			}
			if target >= len(l) || paren >= len(l) {
				at++
				r.until(at, plain)
				continue
			}
			r.until(target+1, style{fg: t.link})
			r.until(paren+1, style{fg: t.note})
			at = paren + 1
		}
	}
	r.until(len(l), plain)
}

func indexFrom(s string, at int, sub string) int {
	if k := strings.Index(s[at:], sub); k >= 0 {
		return at + k
	}
	return len(s)
}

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
