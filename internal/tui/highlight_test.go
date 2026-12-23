package tui

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func classLetters(t *theme) map[style]byte {
	inks := inksOf(t)
	letters := map[style]byte{}
	for k, letter := range map[ink]byte{
		inkText: '.', inkPunct: 'm', inkComment: 'c', inkString: 's', inkConstant: 'n', inkKeyword: 'k', inkType: 't',
		inkCall: 'f', inkFuncName: 'F', inkTypeName: 'T', inkLifetime: 'l',
	} {
		letters[inks[k]] = letter
	}
	letters[style{fg: t.gold, attr: bold}] = 'G'
	letters[style{fg: t.gold}] = 'g'
	letters[style{fg: t.note}] = 'o'
	letters[style{fg: t.code}] = 'd'
	letters[style{fg: t.bright, attr: bold}] = 'B'
	letters[style{fg: t.red}] = '-'
	letters[style{fg: t.green}] = '+'
	letters[style{fg: t.red, attr: bold}] = 'R'
	letters[style{fg: t.green, attr: bold}] = 'Q'
	return letters
}

func classes(lang, code string) string {
	letters := classLetters(themes[0])
	var out strings.Builder
	for i, spans := range highlight(strings.Split(code, "\n"), lang, themes[0]) {
		if i > 0 {
			out.WriteByte('\n')
		}
		for _, s := range spans {
			letter, ok := letters[s.st]
			if !ok {
				letter = '?'
			}
			out.WriteString(strings.Repeat(string(letter), len(s.text)))
		}
	}
	return out.String()
}

func annotated(code, got string) string {
	lines, letters := strings.Split(code, "\n"), strings.Split(got, "\n")
	var out strings.Builder
	for i := range lines {
		out.WriteString(lines[i] + "\n" + letters[i] + "\n")
	}
	return out.String()
}

func withBackquotes(s string) string { return strings.ReplaceAll(s, "ˋ", "`") }

func TestHighlightClasses(t *testing.T) {
	for _, c := range highlightCases {
		t.Run(c.lang, func(t *testing.T) {
			code := withBackquotes(c.code)
			got := classes(c.lang, code)
			at, wrong := 0, []string{}
			for field := range strings.FieldsSeq(withBackquotes(c.want)) {
				k := strings.LastIndexByte(field, '=')
				if k < 1 {
					t.Fatalf("%q is not word=class", field)
				}
				word, class := field[:k], field[k+1:]
				i := strings.Index(code[at:], word)
				if i < 0 {
					t.Fatalf("%q does not follow byte %d", word, at)
				}
				at += i
				if have := got[at : at+len(word)]; have != strings.Repeat(class, len(word)) {
					wrong = append(wrong, word+" is "+have+", not "+class)
				}
				at += len(word)
			}
			if len(wrong) > 0 {
				t.Errorf("%s\n%s", strings.Join(wrong, "\n"), annotated(code, got))
			}
		})
	}
}

func TestHighlightCommentsStayComments(t *testing.T) {
	const bait = " note: a = \"b\" (c) {d} [e] $f 'g' `h </i> <<J k: 1 \\"
	openers := map[string]string{
		"//": "go rust js jsx ts tsx java kotlin swift c cpp objc csharp scala dart zig proto solidity groovy prisma hcl php json scss",
		"#":  "python ruby elixir r julia perl sh fish dockerfile make just nix yaml toml ini nginx graphql hcl php powershell mysql",
		"--": "haskell lua sql",
		";":  "lisp clojure ini",
		"%":  "latex",
		"\"": "vim",
	}
	for opener, langs := range openers {
		for lang := range strings.FieldsSeq(langs) {
			for _, code := range []string{opener + bait, "  " + opener + bait} {
				if opener == `"` {
					code = strings.ReplaceAll(code, `"b"`, "b")
				}
				got := classes(lang, code)
				if at := strings.Index(code, opener); strings.Trim(got[at:], "c") != "" {
					t.Errorf("%s\n%s", lang, annotated(code, got))
				}
			}
		}
	}
	for lang, code := range map[string]string{"ocaml": "(*" + bait + " *)", "css": "/*" + bait + " */", "c": "/*" + bait + " */", "html": "<!--" + bait + " -->"} {
		if got := classes(lang, code); strings.Trim(got, "c") != "" {
			t.Errorf("%s\n%s", lang, annotated(code, got))
		}
	}
}

func TestHighlightMarkersInStringsStayStrings(t *testing.T) {
	const quoted = `"# // -- ; /* <!-- % (*"`
	const langs = "go rust js ts tsx java kotlin swift c cpp objc csharp scala dart php zig proto solidity groovy graphql hcl prisma python ruby " +
		"elixir haskell ocaml lua r julia perl sql lisp clojure sh fish powershell nix toml json ini nginx just"
	lines := map[string]string{"yaml": "x: " + quoted}
	for lang := range strings.FieldsSeq(langs) {
		lines[lang] = "x = " + quoted
	}
	for lang, code := range lines {
		got := classes(lang, code)
		if at := strings.IndexByte(code, '"'); strings.Trim(got[at:], "s") != "" {
			t.Errorf("%s\n%s", lang, annotated(code, got))
		}
	}
}

func TestHighlightHashInsideWordsIsNotAComment(t *testing.T) {
	for _, lang := range []string{"sh", "bash", "zsh", "fish", "yaml", "ini", "nginx", "dockerfile", "powershell", "html", "css"} {
		code := "x a#b http://h.dev/p#frag"
		if got := classes(lang, code); strings.Contains(got, "c") {
			t.Errorf("%s\n%s", lang, annotated(code, got))
		}
	}
	code := "$ open http://h.dev/p#frag\n# a#b"
	if got := classes("console", code); strings.Contains(got, "c") {
		t.Errorf("console\n%s", annotated(code, got))
	}
}

func languageNames() []string {
	var names []string
	for _, a := range aliases {
		names = append(names, strings.Fields(a.names)...)
	}
	for _, name := range slices.Clone(names) {
		names = append(names, "diff-"+name)
	}
	return append(names, "", "nope", "text", "diff-nope")
}

var awkwardCode = []string{
	"", "\n", "x\n\n", "a\nb", "func x() {\n\n}\n", "a \"open\n`more\n/* x\n*/ y", "\"\"\"doc\nend\"\"\" x",
	"<a b=\"c\nd <!-- e\nf --> g", "key: [1, \"x\"]\n- a: b # c", "it's --flag $HOME 'q'",
	"a<<EOF\n$x ${y} $(z `w`)\nEOF\nrest", "\"${a \"${b `${c}`}\"}\" #{x} \\(y)", "f\"{x!r:>{w}}\" r#\"\n\"# '\\u{1F600}' 'é'",
	"<div {a} b={<p>x</p>}>\n{c}</div>\n<>t</>\n<script>\nx</SCRIPT>y<style></style>",
	"é́ (́ \"́\" 👨‍👩‍👧 \x00\x80\xff\t\r", "\\", "'", "\"", "`", "${", "$(", "$((", "{{", "}}}}]]]]))))", "<", "<<", "<<<", "</", "<!", "#{", "#\"", "r\"",
	"$ a \\\n> b |\n> c\nout\n$", "RUN <<EOF\necho\nEOF\nRUN a \\\n# c\nb", "a: |\n  b\n c\n\nd: {e: 'f\n g'}", "=begin\n=cut\n=end\n__END__\nx",
	"-- a\n@@ -1 +1 @@\n--- a\n+++ b\n-x\n+y\n z", "?> <?php echo 1 ?> <?= $x", "{#each a as b}{/each} {{c}}",
	"%w[a\nb] /x/ s{a}{b} qw(\n)", "(((((((((((((((((( a ))))))))", "<a><b><c><d><e><f><g><h><i><j>{k}</j></i></h></g></f></e></d></c></b></a>",
	"x:\n\ty := $(shell a $(b ${c}))\n", "$$x ''$ ''' ''", "a\\", "0x 1. 1e 1e+ .5 0b_",
}

func corpus() []string {
	code := slices.Clone(awkwardCode)
	for _, c := range highlightCases {
		code = append(code, withBackquotes(c.code))
	}
	return code
}

func checkKeepsLines(t testing.TB, lang, code string) {
	t.Helper()
	lines := strings.Split(code, "\n")
	out := highlight(lines, lang, themes[0])
	if len(out) != len(lines) {
		t.Fatalf("%s %q: %d lines became %d", lang, code, len(lines), len(out))
	}
	for i, spans := range out {
		var joined strings.Builder
		for _, s := range spans {
			if utf8.ValidString(lines[i]) && !utf8.ValidString(s.text) {
				t.Fatalf("%s %q: a span splits a character: %q", lang, lines[i], s.text)
			}
			joined.WriteString(s.text)
		}
		if joined.String() != lines[i] {
			t.Fatalf("%s %q: %q became %q", lang, code, lines[i], joined.String())
		}
	}
}

func TestHighlightKeepsLines(t *testing.T) {
	for _, lang := range languageNames() {
		for _, code := range corpus() {
			checkKeepsLines(t, lang, code)
		}
	}
}

func FuzzHighlight(f *testing.F) {
	names := languageNames()
	for i := range names {
		f.Add(awkwardCode[i%len(awkwardCode)], uint16(i))
	}
	for i, c := range highlightCases {
		f.Add(withBackquotes(c.code), uint16(slices.Index(names, c.lang)))
		f.Add(withBackquotes(c.code), uint16(i*7))
	}
	f.Fuzz(func(t *testing.T, code string, n uint16) {
		lang := names[int(n)%len(names)]
		checkKeepsLines(t, lang, code)
		checkResumes(t, lang, code)
	})
}

func checkResumes(t testing.TB, lang, code string) {
	t.Helper()
	lines := strings.Split(code, "\n")
	whole := highlight(lines, lang, themes[0])
	x, styles := &lexer{}, inksOf(themes[0])
	state := highlightStart(lines, lang)
	saved := make([]highlightState, len(lines))
	for i, l := range lines {
		saved[i] = state
		state.appendLine(x, nil, l, themes[0], &styles)
	}
	for i, l := range lines {
		again := saved[i]
		if got := again.appendLine(&lexer{}, nil, l, themes[0], &styles); !slices.Equal(got, whole[i]) {
			t.Fatalf("%s %q: line %d read on its own differs: %v, not %v", lang, code, i, got, whole[i])
		}
		if i+1 < len(lines) && again != saved[i+1] {
			t.Fatalf("%s %q: line %d leaves a different state when read again", lang, code, i)
		}
	}
}

func TestHighlightResumesFromAnyLine(t *testing.T) {
	for _, c := range highlightCases {
		checkResumes(t, c.lang, withBackquotes(c.code))
	}
	for _, code := range awkwardCode {
		for _, lang := range []string{"go", "tsx", "sh", "console", "html", "yaml", "diff-js", "markdown", "ruby", "dockerfile", "make", "php"} {
			checkResumes(t, lang, code)
		}
	}
}

func TestHighlightColorsOnlyAWindow(t *testing.T) {
	const height = 3
	for _, c := range highlightCases {
		code := strings.Split(withBackquotes(c.code), "\n")
		whole := highlight(code, c.lang, themes[0])
		state := highlightStart(code, c.lang)
		for top := 0; top < len(code); top += height {
			checkpoint := state
			window := code[top:min(top+height, len(code))]
			state.lines(window, themes[0])
			for i, got := range checkpoint.lines(window, themes[0]) {
				if !slices.Equal(got, whole[top+i]) {
					t.Fatalf("%s: line %d in a window differs: %v, not %v", c.lang, top+i, got, whole[top+i])
				}
			}
		}
	}
}

func TestHighlightUnknownLanguageStaysPlain(t *testing.T) {
	code := "func x() { return \"a\" } // b\n# c"
	for _, lang := range []string{"", "nope", "text", "plaintext", "log", "output", "goo", "py4"} {
		if got := classes(lang, code); strings.Trim(got, ".\n") != "" {
			t.Errorf("%q colored %q", lang, got)
		}
	}
}

func TestHighlightKeepsEveryEarlierName(t *testing.T) {
	const earlier = "go rust rs js javascript jsx ts typescript tsx java kotlin kt swift c h cpp c++ cc cs csharp c# scala dart php zig proto protobuf " +
		"solidity groovy graphql gql hcl terraform tf prisma python py python3 starlark bzl ruby rb elixir ex exs crystal " +
		"sh bash shell zsh fish console shell-session powershell ps1 dockerfile docker makefile make just sql postgresql postgres mysql sqlite plpgsql " +
		"lua haskell hs yaml yml toml json json5 jsonc jsonl ini env dotenv conf properties nginx css scss sass less lisp clojure clj elisp scheme " +
		"diff patch markdown md mdx html xml svg vue svelte"
	for name := range strings.FieldsSeq(earlier) {
		for _, written := range []string{name, strings.ToUpper(name)} {
			if highlightStart([]string{"x"}, written).mode == plainText {
				t.Errorf("%q is plain", written)
			}
		}
	}
}

func TestHighlightReadsInfoWords(t *testing.T) {
	for info, name := range map[string]string{
		"Rust": "rust", "{r}": "r", "{.python": "python", "js{1,3}": "js", "rust,ignore": "rust", "{r,": "r", ".go": "go", "python:main.py": "python",
		"c#": "c#", "C++": "c++",
	} {
		if got := languageName(info); got != name {
			t.Errorf("%q reads as %q, not %q", info, got, name)
		}
	}
}

func TestHighlightStaysLinear(t *testing.T) {
	const size = 100_000
	risks := map[string]string{
		"go": "[ ( ' `", "c": "' ` \" /*", "cpp": "R\" [[", "csharp": "[a < $", "js": "/ <a <a. ` ${", "tsx": "<a {", "rust": "r# 'a b'",
		"swift": "# #a", "haskell": "--! a' '", "lua": "[= --[ [[", "nix": "a. <a ''", "python": "' \" f\"{ r\\", "ruby": "<<~a %w ? '",
		"perl": "' s{ q| $", "sql": "$ /* '", "julia": "' <:", "lisp": "( #| '", "vim": "\"", "elixir": "~r/ ~r", "powershell": "[a a- $",
		"sh": "' $( ${a <<a \\ # `", "console": "$ (", "dockerfile": "$ --a", "make": "$( a: =", "just": "{{ a: \"",
		"yaml": "a: - &a | [ '", "toml": "[ a. \"", "ini": "= $ \"", "json": "\" a [", "css": "a: a{ #{ \"a ;", "nginx": "$ { a",
		"latex": "\\begin{ $ \\", "html": "< </ & <script> <a", "vue": "{{ <a", "markdown": "[ []( `", "diff-js": "` $( <",
	}
	for lang, pieces := range risks {
		for piece := range strings.FieldsSeq(pieces) {
			long := strings.Repeat(piece, size/len(piece))
			began := time.Now()
			highlight([]string{long, long}, lang, themes[0])
			if d := time.Since(began); d > 2*time.Second {
				t.Errorf("%s took %v on %d bytes of %q", lang, d, 2*len(long), piece)
			}
		}
	}
}

var benchmarkLanguages = []string{"go", "javascript", "tsx", "python", "rust", "bash", "yaml", "json", "sql", "css", "html", "markdown", "diff-go"}

func benchmarkCode(lang string) ([]string, int64) {
	for _, c := range highlightCases {
		if c.lang != lang {
			continue
		}
		one := strings.Split(withBackquotes(c.code), "\n")
		var lines []string
		size := 0
		for size < 64<<10 {
			for _, l := range one {
				lines, size = append(lines, l), size+len(l)+1
			}
		}
		return lines, int64(size)
	}
	panic("no case for " + lang)
}

func BenchmarkHighlight(b *testing.B) {
	for _, lang := range benchmarkLanguages {
		lines, size := benchmarkCode(lang)
		b.Run(lang, func(b *testing.B) {
			b.SetBytes(size)
			b.ReportAllocs()
			for b.Loop() {
				highlight(lines, lang, themes[0])
			}
		})
	}
}

func BenchmarkHighlightScreenful(b *testing.B) {
	lines, _ := benchmarkCode("go")
	lines = lines[:50]
	size := 0
	for _, l := range lines {
		size += len(l) + 1
	}
	b.SetBytes(int64(size))
	b.ReportAllocs()
	for b.Loop() {
		highlight(lines, "go", themes[0])
	}
}
