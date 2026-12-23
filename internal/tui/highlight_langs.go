package tui

import (
	"strings"
	"sync/atomic"
)

type lang uint8

const (
	langNone lang = iota
	langGo
	langRust
	langJavaScript
	langTypeScript
	langTSX
	langJava
	langGroovy
	langKotlin
	langSwift
	langC
	langCPP
	langObjC
	langCSharp
	langScala
	langDart
	langPHP
	langZig
	langProto
	langSolidity
	langGraphQL
	langHCL
	langPrisma
	langPython
	langRuby
	langElixir
	langHaskell
	langOCaml
	langLua
	langR
	langJulia
	langPerl
	langSQL
	langMySQL
	langLisp
	langPowerShell
	langNix
	langVim
	langJustExpression
	langArithmetic
	langJSON
	langCSS
	langSCSS
	langShell
	langFish
	langMakeShell
	langJustShell
)

func (l lang) isShell() bool { return l >= langShell }

var builtGrammars [langJSON]atomic.Pointer[grammar]

func (l lang) grammar() *grammar {
	if g := builtGrammars[l].Load(); g != nil {
		return g
	}
	g := buildGrammar(l)
	g.id = l
	g.noteOpeners()
	builtGrammars[l].CompareAndSwap(nil, g)
	return builtGrammars[l].Load()
}

func buildGrammar(l lang) *grammar {
	switch l {
	case langGo:
		return goGrammar()
	case langRust:
		return rustGrammar()
	case langJavaScript:
		return javascriptGrammar()
	case langTypeScript:
		return typescriptGrammar()
	case langTSX:
		g := typescriptGrammar()
		g.jsx = true
		return g
	case langJava:
		return javaGrammar()
	case langGroovy:
		return groovyGrammar()
	case langKotlin:
		return kotlinGrammar()
	case langSwift:
		return swiftGrammar()
	case langC:
		return cGrammar()
	case langCPP:
		return cppGrammar()
	case langObjC:
		return objcGrammar()
	case langCSharp:
		return csharpGrammar()
	case langScala:
		return scalaGrammar()
	case langDart:
		return dartGrammar()
	case langPHP:
		return phpGrammar()
	case langZig:
		return zigGrammar()
	case langProto:
		return protoGrammar()
	case langSolidity:
		return solidityGrammar()
	case langGraphQL:
		return graphqlGrammar()
	case langHCL:
		return hclGrammar()
	case langPrisma:
		return prismaGrammar()
	case langPython:
		return pythonGrammar()
	case langRuby:
		return rubyGrammar()
	case langElixir:
		return elixirGrammar()
	case langHaskell:
		return haskellGrammar()
	case langOCaml:
		return ocamlGrammar()
	case langLua:
		return luaGrammar()
	case langR:
		return rGrammar()
	case langJulia:
		return juliaGrammar()
	case langPerl:
		return perlGrammar()
	case langSQL:
		return sqlGrammar()
	case langMySQL:
		return mysqlGrammar()
	case langLisp:
		return lispGrammar()
	case langPowerShell:
		return powershellGrammar()
	case langNix:
		return nixGrammar()
	case langVim:
		return vimGrammar()
	case langJustExpression:
		return &grammar{words: newVocabulary("if else", "", "true false"), quotes: cQuotes(), innerBytes: "-"}
	case langArithmetic:
		return &grammar{hook: arithmeticHook}
	}
	return &grammar{}
}

type word uint8

const (
	softKeyword word = 1 << (4 + iota)
	namesFunction
	namesType
)

func (w word) ink() ink       { return ink(w & 15) }
func (w word) is(f word) bool { return w&f != 0 }

func (w word) definition() ink {
	switch {
	case w.is(namesFunction):
		return inkFuncName
	case w.is(namesType):
		return inkTypeName
	}
	return inkText
}

type vocabulary map[string]word

func newVocabulary(keywords, types, constants string) vocabulary {
	v := vocabulary{}
	v.add(keywords, word(inkKeyword))
	v.add(types, word(inkType))
	v.add(constants, word(inkConstant))
	return v
}

func (v vocabulary) add(list string, w word) {
	for name := range strings.FieldsSeq(list) {
		v[name] = w
	}
}

func (v vocabulary) flag(list string, f word) {
	for name := range strings.FieldsSeq(list) {
		v[name] |= f
	}
}

func (v vocabulary) soft(list string) vocabulary {
	v.flag(list, softKeyword)
	return v
}

func (v vocabulary) defines(functions, types string) vocabulary {
	v.flag(functions, namesFunction)
	v.flag(types, namesType)
	return v
}

func slashComments() []string { return []string{"//"} }
func hashComments() []string  { return []string{"#"} }

func starComments() []blockComment { return []blockComment{{open: "/*", shut: "*/"}} }

func nestedStarComments() []blockComment {
	return []blockComment{{open: "/*", shut: "*/", nests: true}}
}

func doubleQuote() quote { return quote{open: `"`, shut: `"`, esc: '\\'} }
func charQuote() quote   { return quote{open: "'", shut: "'", esc: '\\', closedOnly: true} }
func singleQuote() quote { return quote{open: "'", shut: "'", esc: '\\'} }
func rawBackquote() quote {
	return quote{open: "`", shut: "`", multi: true}
}
func tripleDouble() quote { return quote{open: `"""`, shut: `"""`, esc: '\\', multi: true} }
func tripleSingle() quote { return quote{open: "'''", shut: "'''", esc: '\\', multi: true} }
func rawTripleDouble() quote {
	return quote{open: `"""`, shut: `"""`, multi: true}
}
func cQuotes() []quote { return []quote{doubleQuote(), charQuote()} }

func (q quote) with(interpolate uint16) quote { q.interpolate = interpolate; return q }

func (q quote) overLines() quote { q.multi = true; return q }

func goGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var",
			"any bool byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr",
			"true false nil iota").defines("func", "type"),
		line: slashComments(), block: starComments(), quotes: []quote{doubleQuote(), charQuote(), rawBackquote()},
		receivers: true, typeAt: goTypePosition,
	}
}

func rustGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"as async await break const continue crate dyn else enum extern fn for if impl in let loop match mod move mut pub ref return static struct super trait type union unsafe use where while yield macro_rules",
			"bool char f32 f64 i8 i16 i32 i64 i128 isize str u8 u16 u32 u64 u128 usize Self",
			"true false self None").soft("union").defines("fn", "struct enum trait type union mod"),
		line: slashComments(), block: nestedStarComments(), quotes: []quote{doubleQuote().overLines()},
		capitalTypes: true, macros: true, hook: rustHook,
	}
}

const (
	javascriptKeywords  = "async await break case catch class const continue debugger default delete do else export extends finally for from function get if import in instanceof let new of return set static switch throw try typeof var void while with yield as"
	javascriptSoft      = "async from of get set static as"
	javascriptConstants = "true false null undefined NaN Infinity this super"
)

func templateQuote() quote {
	return quote{open: "`", shut: "`", esc: '\\', multi: true, interpolate: dollarBrace}
}

func javascriptGrammar() *grammar {
	return &grammar{
		words: newVocabulary(javascriptKeywords, "", javascriptConstants).soft(javascriptSoft).defines("function", "class"),
		line:  slashComments(), block: starComments(), quotes: []quote{doubleQuote(), charQuote(), templateQuote()},
		capitalTypes: true, jsx: true, keywordKeys: true, hook: javascriptHook,
	}
}

func typescriptGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			javascriptKeywords+" abstract asserts declare enum implements infer interface is keyof module namespace override private protected public readonly satisfies type unique",
			"any bigint boolean never number object string symbol unknown void",
			javascriptConstants).
			soft(javascriptSoft+" abstract asserts declare infer is keyof module namespace override readonly satisfies type unique").
			defines("function", "class interface type enum namespace"),
		line: slashComments(), block: starComments(), quotes: []quote{doubleQuote(), charQuote(), templateQuote()},
		capitalTypes: true, keywordKeys: true, hook: javascriptHook,
	}
}

func javaGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"abstract assert break case catch class const continue default do else enum extends final finally for goto if implements import instanceof interface native new non-sealed package permits private protected public record return sealed static strictfp switch synchronized throw throws transient try var volatile while yield",
			"boolean byte char double float int long short void URL URI UUID",
			"true false null this super").soft("record var yield sealed permits").defines("", "class interface enum record"),
		line: slashComments(), block: starComments(), quotes: []quote{tripleDouble(), doubleQuote(), charQuote()},
		capitalTypes: true, typeFirst: true, hook: annotationHook,
	}
}

func groovyGrammar() *grammar {
	interpolated := uint16(dollarName | dollarBrace)
	return &grammar{
		words: newVocabulary(
			"abstract as assert break case catch class continue def default do else enum extends final finally for if implements import in instanceof interface new package private protected public return static switch throw throws trait try var while",
			"boolean byte char double float int long short void String",
			"true false null this super it").defines("", "class interface enum trait"),
		line: slashComments(), block: starComments(),
		quotes:       []quote{tripleDouble().with(interpolated), tripleSingle(), doubleQuote().with(interpolated), charQuote()},
		capitalTypes: true, hook: annotationHook,
	}
}

func kotlinGrammar() *grammar {
	interpolated := uint16(dollarName | dollarBrace)
	return &grammar{
		words: newVocabulary(
			"abstract actual annotation as break by catch class companion const constructor continue crossinline data do else enum expect external final finally for fun get if import in infix init inline inner interface internal is lateinit noinline object open operator out override package private protected public reified return sealed set suspend tailrec throw try typealias val var vararg value when where while",
			"Int Long Short Byte Float Double Boolean Char String Unit Nothing Any",
			"true false null this super").
			soft("actual annotation by companion data expect get init open out set value").
			defines("fun", "class interface object typealias"),
		line: slashComments(), block: nestedStarComments(),
		quotes:       []quote{rawTripleDouble().with(interpolated), doubleQuote().with(interpolated), charQuote()},
		capitalTypes: true, hook: annotationHook,
	}
}

func swiftGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"actor any as associatedtype async await break case catch class continue convenience default defer deinit didSet do else enum extension fallthrough fileprivate final for func get guard if import in indirect infix init inout internal is lazy let mutating nonisolated nonmutating open operator override postfix prefix private protocol public repeat required rethrows return set some static struct subscript switch throw throws try typealias unowned var weak where while willSet",
			"Int String Double Float Bool Character Void Any AnyObject",
			"true false nil self Self super").
			soft("any didSet get set some willSet").
			defines("func", "class struct enum protocol actor typealias extension"),
		line: slashComments(), block: nestedStarComments(),
		quotes:       []quote{tripleDouble().with(backslashParen), doubleQuote().with(backslashParen)},
		capitalTypes: true, hook: swiftHook,
	}
}

const (
	cKeywords = "auto break case const continue default do else enum extern for goto if inline register restrict return sizeof static struct switch typedef union volatile while _Alignas _Alignof _Atomic _Generic _Noreturn _Static_assert _Thread_local alignas alignof constexpr static_assert thread_local"
	cTypes    = "bool char double float int long short signed unsigned void FILE"
	cppExtra  = " and asm bitand bitor catch class co_await co_return co_yield compl concept consteval constinit const_cast decltype delete dynamic_cast explicit export final friend mutable namespace new noexcept not operator or override private protected public reinterpret_cast requires static_cast template throw try typeid typename using virtual xor"
)

func cFamily(words vocabulary) *grammar {
	return &grammar{
		words: words, line: slashComments(), block: starComments(), quotes: cQuotes(),
		typeFirst: true, tagNames: true, typeAt: cTypeName, hook: cHook,
	}
}

func cGrammar() *grammar {
	return cFamily(newVocabulary(cKeywords, cTypes, "true false NULL nullptr").defines("", "struct union enum"))
}

func cppGrammar() *grammar {
	g := cFamily(newVocabulary(cKeywords+cppExtra, cTypes+" wchar_t char8_t char16_t char32_t", "true false NULL nullptr this").
		defines("", "struct union enum class namespace concept"))
	g.capitalTypes = true
	return g
}

func objcGrammar() *grammar {
	g := cFamily(newVocabulary(cKeywords+" in", cTypes+" BOOL id instancetype NSString NSArray NSDictionary", "true false YES NO nil NULL self super").
		defines("", "struct union enum"))
	g.capitalTypes, g.pascalCalls, g.hook = true, true, objcHook
	return g
}

func csharpGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"abstract add as ascending async await base break by case catch checked class const continue default delegate descending do else enum equals event explicit extern finally fixed for foreach from get global goto group if implicit in init interface internal into is join let lock nameof namespace new on operator orderby out override params partial private protected public readonly record ref remove required return sealed select set sizeof stackalloc static struct switch throw try typeof unchecked unsafe using var virtual volatile when where while with yield",
			"bool byte sbyte char decimal double dynamic float int uint nint nuint long ulong object short ushort string void",
			"true false null this").
			soft("add ascending async await by descending equals from get global group init into join let nameof on orderby partial record remove required select set var when where yield").
			defines("", "class struct interface enum record namespace"),
		line: slashComments(), block: starComments(), quotes: []quote{rawTripleDouble(), doubleQuote(), charQuote()},
		capitalTypes: true, pascalCalls: true, pascalNames: true, typeFirst: true, hook: csharpHook,
	}
}

func scalaGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"abstract case catch class def derives do else end enum export extends extension final finally for forSome given if implicit import inline lazy match new object opaque open override package private protected return sealed then throw trait transparent try type using val var while with yield",
			"Int Long Short Byte Float Double Boolean Char String Unit Any AnyRef Nothing",
			"true false null this super Nil None").
			soft("derives end inline opaque open transparent using").
			defines("def", "class trait object type enum"),
		line: slashComments(), block: nestedStarComments(), quotes: []quote{rawTripleDouble(), doubleQuote(), charQuote()},
		capitalTypes: true, hook: scalaHook,
	}
}

func dartGrammar() *grammar {
	interpolated := uint16(dollarName | dollarBrace)
	return &grammar{
		words: newVocabulary(
			"abstract as assert async await base break case catch class const continue covariant default deferred do else enum export extends extension external factory final finally for get hide if implements import in interface is late library mixin new of on operator part required rethrow return sealed set show static switch sync throw try typedef var when while with yield",
			"int double num bool dynamic void String",
			"true false null this super").
			soft("base get hide of on part set show sync").
			defines("", "class mixin enum extension typedef"),
		line: slashComments(), block: nestedStarComments(),
		quotes: []quote{
			tripleDouble().with(interpolated), tripleSingle().with(interpolated),
			doubleQuote().with(interpolated), singleQuote().with(interpolated),
		},
		capitalTypes: true, typeFirst: true, hook: dartHook,
	}
}

func phpGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"abstract and array as break callable case catch class clone const continue declare default do echo else elseif empty enddeclare endfor endforeach endif endswitch endwhile enum eval exit extends final finally fn for foreach function global goto if implements include include_once instanceof insteadof interface isset list match namespace new or print private protected public readonly require require_once return static switch throw trait try unset use var while xor yield",
			"bool int float string object mixed void iterable never self parent",
			"true false null").defines("function", "class interface trait enum"),
		foldCase: true, line: []string{"//", "#"}, block: starComments(),
		quotes:       []quote{doubleQuote().overLines().with(dollarName | dollarBrace), singleQuote().overLines()},
		capitalTypes: true, hook: phpHook,
	}
}

func zigGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"addrspace align allowzero and anyframe asm async await break callconv catch comptime const continue defer else enum errdefer error export extern fn for if inline linksection noalias noinline nosuspend opaque or orelse packed pub resume return struct suspend switch test threadlocal try union unreachable usingnamespace var volatile while",
			"anyopaque anytype anyerror bool c_char c_int c_long c_longlong c_short c_uint c_ulong comptime_float comptime_int f16 f32 f64 f80 f128 isize noreturn type usize void",
			"true false null undefined").defines("fn", ""),
		line: slashComments(), quotes: cQuotes(), capitalTypes: true, hook: zigHook,
	}
}

func protoGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"edition enum extend extensions group import map message oneof option optional package public repeated required reserved returns rpc service stream syntax to weak",
			"double float int32 int64 uint32 uint64 sint32 sint64 fixed32 fixed64 sfixed32 sfixed64 bool string bytes",
			"true false").defines("rpc", "message enum service"),
		line: slashComments(), block: starComments(), quotes: cQuotes(), capitalTypes: true,
	}
}

func solidityGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"abstract anonymous as assembly break calldata catch constant constructor continue contract delete do else emit enum error event external fallback for from function if immutable import indexed interface internal is library mapping memory modifier new override payable pragma private public pure receive return returns storage struct throw try type unchecked using view virtual while",
			"address bool string bytes bytes1 bytes4 bytes20 bytes32 int int8 int128 int256 uint uint8 uint16 uint32 uint64 uint96 uint128 uint160 uint256 fixed ufixed",
			"true false this super wei gwei ether seconds minutes hours days weeks").
			soft("from error").
			defines("function modifier event error", "contract interface library struct enum"),
		line: slashComments(), block: starComments(), quotes: cQuotes(), capitalTypes: true,
	}
}

func graphqlGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"directive enum extend fragment implements input interface mutation on query repeatable scalar schema subscription type union",
			"Int Float String Boolean ID", "true false null").
			defines("query mutation subscription fragment", "type interface union enum input scalar"),
		line: hashComments(), quotes: []quote{tripleDouble(), doubleQuote()}, capitalTypes: true, hook: graphqlHook,
	}
}

func hclGrammar() *grammar {
	return &grammar{
		words: newVocabulary("for in if else endif endfor", "string number bool list map set object tuple any", "true false null"),
		line:  []string{"#", "//"}, block: starComments(), quotes: []quote{doubleQuote().with(dollarBrace)},
		innerBytes: "-", hook: hclHook,
	}
}

func prismaGrammar() *grammar {
	return &grammar{
		words: newVocabulary("", "String Boolean Int BigInt Float Decimal DateTime Json Bytes", "true false null"),
		line:  slashComments(), quotes: cQuotes(), capitalTypes: true, hook: prismaHook,
	}
}

func pythonGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"and as assert async await break case class continue def del elif else except finally for from global if import in is lambda match nonlocal not or pass raise return try type while with yield",
			"bool bytes complex dict float frozenset int list object set str tuple",
			"True False None self cls").soft("case match type").defines("def", "class"),
		line: hashComments(), quotes: []quote{tripleDouble(), tripleSingle(), doubleQuote(), singleQuote()},
		capitalTypes: true, hook: pythonHook,
	}
}

func rubyGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"alias and attr_accessor attr_reader attr_writer begin BEGIN break case class def defined do else elsif end END ensure extend for if in include module next not or private protected public raise redo require require_relative rescue retry return then undef unless until when while yield",
			"", "true false nil self super").defines("def", "class module"),
		line: hashComments(), finalBytes: "?!",
		quotes: []quote{
			doubleQuote().overLines().with(hashBrace), singleQuote().overLines(),
			{open: "`", shut: "`", esc: '\\', interpolate: hashBrace},
		},
		capitalTypes: true, hook: rubyHook,
	}
}

func elixirGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"after alias and case catch cond def defdelegate defexception defguard defimpl defmacro defmacrop defmodule defp defprotocol defstruct do else end fn for if import in not or quote raise receive require rescue try unless unquote use when with",
			"", "true false nil").
			defines("def defp defmacro defmacrop defdelegate defguard", "defmodule defprotocol defimpl"),
		line: hashComments(), finalBytes: "?!",
		quotes: []quote{
			tripleDouble().with(hashBrace), tripleSingle().with(hashBrace),
			doubleQuote().overLines().with(hashBrace), charQuote(),
		},
		capitalTypes: true, hook: elixirHook,
	}
}

func haskellGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"as case class data default deriving do else family forall foreign hiding if import in infix infixl infixr instance let mdo module newtype of proc qualified rec then type where",
			"", "").soft("as family hiding qualified").defines("", "data newtype class type"),
		block: []blockComment{{open: "{-", shut: "-}", nests: true}}, quotes: []quote{doubleQuote()},
		innerBytes: "'", capitalTypes: true, juxtaposes: true, hook: haskellHook,
	}
}

func ocamlGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"and as assert asr begin class constraint do done downto else end exception external for fun function functor if in include inherit initializer land lazy let lor lsl lsr lxor match method mod module mutable new nonrec object of open or private rec sig struct then to try type val virtual when while with",
			"array bool bytes char exn float int int32 int64 list option ref string unit",
			"true false").defines("", "type module"),
		block:      []blockComment{{open: "(*", shut: "*)", nests: true}},
		quotes:     []quote{doubleQuote().overLines()},
		innerBytes: "'", capitalTypes: true, juxtaposes: true, hook: ocamlHook,
	}
}

func luaGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"and break do else elseif end for function goto if in local not or repeat return then until while",
			"", "true false nil self").defines("function", ""),
		line: []string{"--"}, quotes: cQuotes(), hook: luaHook,
	}
}

func rGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"break else for function if in library next repeat require return source while",
			"", "TRUE FALSE NULL NA Inf NaN NA_integer_ NA_real_ NA_character_ T F"),
		line: hashComments(), quotes: []quote{doubleQuote().overLines(), singleQuote().overLines()},
		innerBytes: ".", hook: rHook,
	}
}

func juliaGrammar() *grammar {
	interpolated := uint16(dollarName | dollarParen)
	return &grammar{
		words: newVocabulary(
			"abstract baremodule begin break catch const continue do else elseif end export finally for function global if import in isa let local macro module mutable primitive quote return struct try type using where while",
			"Int Int8 Int16 Int32 Int64 UInt8 UInt16 UInt32 UInt64 Float16 Float32 Float64 Bool Char String Symbol Any Nothing",
			"true false nothing missing NaN Inf pi").
			soft("abstract mutable primitive type").
			defines("function macro", "struct module type"),
		line: hashComments(), block: []blockComment{{open: "#=", shut: "=#", nests: true}},
		quotes: []quote{
			tripleDouble().with(interpolated), doubleQuote().with(interpolated),
			{open: "`", shut: "`", interpolate: interpolated},
		},
		finalBytes: "!", capitalTypes: true, hook: juliaHook,
	}
}

func perlGrammar() *grammar {
	interpolated := uint16(dollarName | dollarBrace)
	return &grammar{
		words: newVocabulary(
			"cmp continue do else elsif eq for foreach ge gt if last le local lt my ne next no not or and our package redo require return state sub unless until use while x xor",
			"", "").defines("sub", "package"),
		line: hashComments(),
		quotes: []quote{
			doubleQuote().overLines().with(interpolated), charQuote(),
			{open: "`", shut: "`", esc: '\\', interpolate: interpolated},
		},
		hook: perlHook,
	}
}

const (
	sqlKeywords = "add all alter analyze and any array as asc begin between by cascade case check column commit conflict constraint create cross current database declare default delete desc describe disable distinct do drop else elsif enable end except exception exclude execute exists explain extension false fetch filter first following for foreign from full function grant group having if ilike in index inner insert intersect into is join key language last lateral left like limit lock loop materialized merge natural not notice nothing null nulls of offset on or order outer over partition perform preceding primary procedure raise range recursive references rename replace restrict return returning returns revoke right rollback row rows savepoint schema select sequence set show similar some table temp temporary then to transaction trigger truncate type unbounded union unique unlogged update use using vacuum values view when where while window with within"
	sqlTypes    = "bigint bigserial blob bool boolean bytea char character clob date datetime decimal double enum float int integer interval json jsonb money numeric precision real serial smallint text time timestamp timestamptz tinyint uuid varchar varying"
)

func sqlGrammar() *grammar {
	return &grammar{
		words: newVocabulary(sqlKeywords, sqlTypes, "true false null").
			defines("function procedure trigger", "table view type"),
		foldCase: true, line: []string{"--"}, block: starComments(),
		quotes: []quote{
			{open: "'", shut: "'", multi: true, doubled: true},
			{open: `"`, shut: `"`, doubled: true},
			{open: "`", shut: "`"},
		},
		hook: sqlHook,
	}
}

func mysqlGrammar() *grammar {
	g := sqlGrammar()
	g.line = []string{"--", "#"}
	g.quotes = []quote{
		{open: "'", shut: "'", esc: '\\', multi: true, doubled: true},
		{open: `"`, shut: `"`, esc: '\\', doubled: true},
		{open: "`", shut: "`"},
	}
	return g
}

const (
	lispForms         = "and as-> assert binding case catch comment cond condp cons declare do doseq dotimes dynamic-wind else finally flet fn for if if-let if-not in-package interactive labels lambda let let* letfn letrec loop ns or progn quote recur require set! setf setq some-> some->> throw try unless use-package when when-first when-let when-not while -> ->>"
	lispFunctionForms = "define defmacro defmethod defmulti defn defn- defun defgeneric"
	lispTypeForms     = "defclass defrecord deftype defprotocol defstruct"
	lispValueForms    = "def defconstant defcustom defonce defpackage defparameter defvar define-syntax"
)

func lispGrammar() *grammar {
	forms := strings.Join([]string{lispForms, lispFunctionForms, lispTypeForms, lispValueForms}, " ")
	return &grammar{
		words: newVocabulary(forms, "", "nil t true false").
			defines(lispFunctionForms+" "+lispValueForms, lispTypeForms),
		line: []string{";"}, block: []blockComment{{open: "#|", shut: "|#", nests: true}},
		quotes: []quote{doubleQuote().overLines()}, hook: lispHook,
	}
}

func powershellGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"begin break catch class continue data do dynamicparam else elseif end enum exit filter finally for foreach from function hidden if in param process return static switch throw trap try until using while",
			"", "").soft("data from").defines("function filter", "class enum"),
		foldCase: true, line: hashComments(), block: []blockComment{{open: "<#", shut: "#>"}},
		quotes: []quote{
			{open: `"`, shut: `"`, esc: '`', multi: true, doubled: true, interpolate: dollarName | dollarBrace | dollarParen},
			{open: "'", shut: "'", multi: true, doubled: true},
		},
		innerBytes: "-", hook: powershellHook,
	}
}

func nixGrammar() *grammar {
	return &grammar{
		words: newVocabulary("assert else if import in inherit let or rec then with", "", "true false null builtins"),
		line:  hashComments(), block: starComments(), quotes: []quote{doubleQuote().overLines().with(dollarBrace)},
		innerBytes: "-'", juxtaposes: true, hook: nixHook,
	}
}

func vimGrammar() *grammar {
	return &grammar{
		words: newVocabulary(
			"abbreviate augroup au autocmd break call catch cmap cnoremap colorscheme command const continue def echo echom echomsg else elseif endfor endfunction endif endtry endwhile enddef execute exe filetype finally for function hi highlight if imap inoremap let lua map nmap nnoremap noremap nunmap omap onoremap plug return set setlocal silent source syn syntax throw tmap tnoremap try unlet var vmap vnoremap while xmap xnoremap Plug",
			"", "").defines("function def", ""),
		quotes: []quote{{open: "'", shut: "'", closedOnly: true, doubled: true}}, hook: vimHook,
	}
}
