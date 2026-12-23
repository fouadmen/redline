package tex

import (
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

var symbols = [...]struct {
	class class
	sign  sign
	text  string
}{
	{ordinary, notSign, `
alpha α  beta β  gamma γ  delta δ  epsilon ϵ  varepsilon ε  zeta ζ  eta η  theta θ  vartheta ϑ  thetasym ϑ
iota ι  kappa κ  varkappa ϰ  lambda λ  mu μ  nu ν  xi ξ  omicron ο  pi π  varpi ϖ  rho ρ  varrho ϱ
sigma σ  varsigma ς  tau τ  upsilon υ  phi ϕ  varphi φ  chi χ  psi ψ  omega ω  digamma ϝ
Alpha A  Beta B  Gamma Γ  Delta Δ  Epsilon E  Zeta Z  Eta H  Theta Θ  Iota I  Kappa K  Lambda Λ  Mu M  Nu N
Xi Ξ  Omicron O  Pi Π  Rho P  Sigma Σ  Tau T  Upsilon Υ  Phi Φ  Chi X  Psi Ψ  Omega Ω
varGamma Γ  varDelta Δ  varTheta Θ  varLambda Λ  varXi Ξ  varPi Π  varSigma Σ  varUpsilon Υ  varPhi Φ
varPsi Ψ  varOmega Ω
R ℝ  Reals ℝ  reals ℝ  N ℕ  natnums ℕ  Z ℤ  cnums ℂ  Complex ℂ  Bbbk 𝕜
aleph ℵ  alef ℵ  alefsym ℵ  beth ℶ  gimel ℷ  daleth ℸ  ell ℓ  hbar ℏ  hslash ℏ  wp ℘  weierp ℘  eth ð
Re ℜ  real ℜ  Im ℑ  image ℑ  imath ı  jmath ȷ  mho ℧  Finv Ⅎ  Game ⅁  partial ∂  nabla ∇  infty ∞  infin ∞
forall ∀  exists ∃  exist ∃  nexists ∄  neg ¬  lnot ¬  top ⊤  bot ⊥  emptyset ∅  empty ∅  varnothing ∅
complement ∁  surd √  prime ′  backprime ‵  angle ∠  measuredangle ∡  sphericalangle ∢
triangle △  triangledown ▽  square □  Box □  Diamond ◊  lozenge ◊  blacklozenge ⧫  blacksquare ■  bigstar ★
blacktriangle ▲  blacktriangledown ▼  diagup ╱  diagdown ╲  checkmark ✓  maltese ✠
clubsuit ♣  clubs ♣  diamondsuit ♢  diamonds ♢  heartsuit ♡  hearts ♡  spadesuit ♠  spades ♠
flat ♭  natural ♮  sharp ♯  S §  sect §  P ¶  dag †  ddag ‡  circledS Ⓢ  circledR ®  copyright ©
pounds £  mathsterling £  yen ¥  degree °  vert |  Vert ‖  | ‖  backslash \  vdots ⋮  varvdots ⋮
# #  $ $  % %  & &  _ _  lq ‘  rq ’
textdagger †  textdaggerdbl ‡  textregistered ®  textcopyright ©  textdollar $  textunderscore _
textless <  textgreater >  textbar |  textbardbl ‖  textasciitilde ~  textasciicircum ^  textbackslash \
textbraceleft {  textbraceright }  textendash –  textemdash —  textquoteleft ‘  textquoteright ’
textquotedblleft “  textquotedblright ”  textdegree °  textsterling £
i ı  j ȷ  ss ß  ae æ  oe œ  o ø  aa å  AE Æ  OE Œ  O Ø  AA Å`},
	{binary, notSign, `
pm ±  plusmn ±  mp ∓  times ×  div ÷  cdot ·  sdot ·  centerdot ·  ast ∗  star ⋆  circ ∘  bullet •  bull •
cap ∩  cup ∪  Cap ⋒  Cup ⋓  doublecap ⋒  doublecup ⋓  uplus ⊎  sqcap ⊓  sqcup ⊔  land ∧  wedge ∧  lor ∨  vee ∨
barwedge ⊼  doublebarwedge ⩞  veebar ⊻  curlywedge ⋏  curlyvee ⋎  setminus ∖  smallsetminus ∖  wr ≀  amalg ⨿
oplus ⊕  ominus ⊖  otimes ⊗  oslash ⊘  odot ⊙  circledcirc ⊚  circledast ⊛  circleddash ⊝  bigcirc ◯
boxplus ⊞  boxminus ⊟  boxtimes ⊠  boxdot ⊡  dagger †  ddagger ‡  Dagger ‡  diamond ⋄  minuso ⦵
bigtriangleup △  bigtriangledown ▽  triangleleft ◃  triangleright ▹  lhd ⊲  rhd ⊳  unlhd ⊴  unrhd ⊵
lessdot ⋖  gtrdot ⋗  dotplus ∔  divideontimes ⋇  ltimes ⋉  rtimes ⋊  leftthreetimes ⋋  rightthreetimes ⋌
intercal ⊺  And &`},
	{relation, notSign, `
lt <  gt >  le ≤  leq ≤  ge ≥  geq ≥  ne ≠  neq ≠  equiv ≡  approx ≈  cong ≅  sim ∼  simeq ≃  asymp ≍  propto ∝
varpropto ∝  doteq ≐  Doteq ≑  doteqdot ≑  triangleq ≜  circeq ≗  eqcirc ≖  bumpeq ≏  Bumpeq ≎  eqsim ≂
risingdotseq ≓  fallingdotseq ≒  backsim ∽  backsimeq ⋍  approxeq ≊  thicksim ∼  thickapprox ≈
ll ≪  gg ≫  lll ⋘  llless ⋘  ggg ⋙  gggtr ⋙  leqq ≦  geqq ≧  leqslant ⩽  geqslant ⩾  eqslantless ⪕  eqslantgtr ⪖
lesssim ≲  gtrsim ≳  lessapprox ⪅  gtrapprox ⪆  lessgtr ≶  gtrless ≷  lesseqgtr ⋚  gtreqless ⋛
lesseqqgtr ⪋  gtreqqless ⪌
prec ≺  succ ≻  preceq ⪯  succeq ⪰  preccurlyeq ≼  succcurlyeq ≽  curlyeqprec ⋞  curlyeqsucc ⋟
precsim ≾  succsim ≿  precapprox ⪷  succapprox ⪸
in ∈  isin ∈  ni ∋  owns ∋  notin ∉  notni ∌  subset ⊂  sub ⊂  supset ⊃  subseteq ⊆  sube ⊆  supseteq ⊇  supe ⊇
subseteqq ⫅  supseteqq ⫆  Subset ⋐  Supset ⋑  sqsubset ⊏  sqsupset ⊐  sqsubseteq ⊑  sqsupseteq ⊒
mid |  shortmid ∣  parallel ∥  shortparallel ∥  perp ⊥  vdash ⊢  dashv ⊣  vDash ⊨  models ⊨  Vdash ⊩  Vvdash ⊪
bowtie ⋈  Join ⋈  smile ⌣  smallsmile ⌣  frown ⌢  smallfrown ⌢  between ≬  pitchfork ⋔  backepsilon ∍
therefore ∴  because ∵  multimap ⊸  origof ⊶  imageof ⊷
vartriangle △  vartriangleleft ⊲  vartriangleright ⊳  trianglelefteq ⊴  trianglerighteq ⊵
blacktriangleleft ◀  blacktriangleright ▶
nless ≮  ngtr ≯  nleq ≰  ngeq ≱  nleqq ≰  ngeqq ≱  nleqslant ≰  ngeqslant ≱  lneq ⪇  gneq ⪈  lneqq ≨  gneqq ≩
lvertneqq ≨  gvertneqq ≩  lnsim ⋦  gnsim ⋧  lnapprox ⪉  gnapprox ⪊  nprec ⊀  nsucc ⊁  npreceq ⋠  nsucceq ⋡
precneqq ⪵  succneqq ⪶  precnsim ⋨  succnsim ⋩  precnapprox ⪹  succnapprox ⪺  nsim ≁  ncong ≆
nmid ∤  nshortmid ∤  nparallel ∦  nshortparallel ∦  nvdash ⊬  nvDash ⊭  nVdash ⊮  nVDash ⊯
nsubseteq ⊈  nsupseteq ⊉  nsubseteqq ⊈  nsupseteqq ⊉  subsetneq ⊊  supsetneq ⊋  varsubsetneq ⊊  varsupsetneq ⊋
subsetneqq ⫋  supsetneqq ⫌  varsubsetneqq ⫋  varsupsetneqq ⫌
ntriangleleft ⋪  ntriangleright ⋫  ntrianglelefteq ⋬  ntrianglerighteq ⋭
to →  gets ←  rightarrow →  rarr →  leftarrow ←  larr ←  leftrightarrow ↔  harr ↔  lrarr ↔
Rightarrow ⇒  rArr ⇒  Rarr ⇒  Leftarrow ⇐  lArr ⇐  Larr ⇐  Leftrightarrow ⇔  hArr ⇔  Harr ⇔  lrArr ⇔  Lrarr ⇔
uparrow ↑  uarr ↑  downarrow ↓  darr ↓  updownarrow ↕  Uparrow ⇑  uArr ⇑  Uarr ⇑  Downarrow ⇓  dArr ⇓  Darr ⇓
Updownarrow ⇕  longrightarrow ⟶  longleftarrow ⟵  longleftrightarrow ⟷  Longrightarrow ⟹  implies ⟹
Longleftarrow ⟸  impliedby ⟸  Longleftrightarrow ⟺  iff ⟺  mapsto ↦  longmapsto ⟼  mapsfrom ↤
nearrow ↗  searrow ↘  swarrow ↙  nwarrow ↖  hookleftarrow ↩  hookrightarrow ↪
leftharpoonup ↼  leftharpoondown ↽  rightharpoonup ⇀  rightharpoondown ⇁  rightleftharpoons ⇌  leftrightharpoons ⇋
upharpoonleft ↿  upharpoonright ↾  restriction ↾  downharpoonleft ⇃  downharpoonright ⇂
leftleftarrows ⇇  rightrightarrows ⇉  upuparrows ⇈  downdownarrows ⇊  leftrightarrows ⇆  rightleftarrows ⇄
twoheadleftarrow ↞  twoheadrightarrow ↠  leftarrowtail ↢  rightarrowtail ↣  looparrowleft ↫  looparrowright ↬
curvearrowleft ↶  curvearrowright ↷  circlearrowleft ↺  circlearrowright ↻  Lsh ↰  Rsh ↱
rightsquigarrow ⇝  leadsto ⇝  leftrightsquigarrow ↭  dashrightarrow ⇢  dashleftarrow ⇠
Lleftarrow ⇚  Rrightarrow ⇛
nleftarrow ↚  nrightarrow ↛  nleftrightarrow ↮  nLeftarrow ⇍  nRightarrow ⇏  nLeftrightarrow ⇎
vcentcolon :  ratio :  dblcolon ∷  coloncolon ∷  coloneqq ≔  colonequals ≔  eqqcolon ≕  equalscolon ≕
Coloneqq ⩴  coloncolonequals ⩴  Eqqcolon =∷  equalscoloncolon =∷  coloneq :−  colonminus :−  Coloneq ∷−
coloncolonminus ∷−  eqcolon −:  minuscolon −:  Eqcolon −∷  minuscoloncolon −∷  colonapprox :≈  Colonapprox ∷≈
coloncolonapprox ∷≈  colonsim :∼  Colonsim ∷∼  coloncolonsim ∷∼  approxcolon ≈:  approxcoloncolon ≈∷
simcolon ∼:  simcoloncolon ∼∷`},
	{opening, notSign, `
{ {  lbrace {  lbrack [  lparen (  langle ⟨  lang ⟨  lfloor ⌊  lceil ⌈  lvert |  lVert ‖  llbracket ⟦
lgroup ⟮  lmoustache ⎰  lBrace ⦃  ulcorner ⌜  llcorner ⌞`},
	{closing, notSign, `
} }  rbrace }  rbrack ]  rparen )  rangle ⟩  rang ⟩  rfloor ⌋  rceil ⌉  rvert |  rVert ‖  rrbracket ⟧
rgroup ⟯  rmoustache ⎱  rBrace ⦄  urcorner ⌝  lrcorner ⌟`},
	{punctuation, notSign, `ldotp .  cdotp ·  colon :`},
	{inner, notSign, `ldots …  mathellipsis …  textellipsis …  dotsc …  dotso …  dotsx …  cdots ⋯  dotsb ⋯  dotsm ⋯  dotsi ⋯  ddots ⋱`},
	{operator, bigSign, `
sum ∑  prod ∏  coprod ∐  bigcup ⋃  bigcap ⋂  bigsqcup ⨆  biguplus ⨄  bigvee ⋁  bigwedge ⋀
bigoplus ⨁  bigotimes ⨂  bigodot ⨀`},
	{operator, integral, `
int ∫  intop ∫  smallint ∫  iint ∬  iiint ∭  iiiint ⨌  oint ∮  oiint ∯  oiiint ∰`},
	{operator, function, `
arccos arccos  arcsin arcsin  arctan arctan  arctg arctg  arcctg arcctg  arg arg  ch ch  cos cos  cosec cosec
cosh cosh  cot cot  cotg cotg  coth coth  csc csc  ctg ctg  cth cth  deg deg  dim dim  exp exp  hom hom  ker ker
lg lg  ln ln  log log  sec sec  sin sin  sinh sinh  sh sh  tan tan  tanh tanh  tg tg  th th`},
	{operator, limitFunction, `
det det  gcd gcd  inf inf  lim lim  max max  min min  Pr Pr  sup sup  plim plim
argmax arg_max  argmin arg_min  limsup lim_sup  liminf lim_inf  injlim inj_lim  projlim proj_lim`},
}

type pairPosition uint32

func positionOf(group, offset int) pairPosition { return pairPosition(group<<16 | offset) }

func (p pairPosition) group() int { return int(p >> 16) }

func (p pairPosition) offset() int { return int(p & 0xffff) }

func (p pairPosition) name() string {
	rest := symbols[p.group()].text[p.offset():]
	return rest[:strings.IndexByte(rest, ' ')]
}

func (p pairPosition) text() string {
	rest := symbols[p.group()].text[p.offset():]
	rest = rest[strings.IndexByte(rest, ' ')+1:]
	for i := range len(rest) {
		if rest[i] == ' ' || rest[i] == '\n' {
			return rest[:i]
		}
	}
	return rest
}

func (p pairPosition) character() rune {
	r, _ := utf8.DecodeRuneInString(p.text())
	return r
}

func (p pairPosition) node() node {
	g := &symbols[p.group()]
	text := p.text()
	if g.sign == limitFunction {
		text = strings.ReplaceAll(text, "_", " ")
	}
	return node{kind: symbol, class: g.class, sign: g.sign, text: text}
}

var (
	positionsByName      = sync.OnceValue(indexByName)
	positionsByCharacter = sync.OnceValue(indexByCharacter)
)

func indexByName() []pairPosition {
	index := make([]pairPosition, 0, 700)
	for g := range symbols {
		text := symbols[g].text
		inName, blank := false, true
		for i := range len(text) {
			was := blank
			blank = text[i] == ' ' || text[i] == '\n'
			if was && !blank {
				if inName = !inName; inName {
					index = append(index, positionOf(g, i))
				}
			}
		}
	}
	sort.Slice(index, func(i, j int) bool { return index[i].name() < index[j].name() })
	return index
}

func indexByCharacter() []pairPosition {
	index := slices.Clone(positionsByName())
	index = slices.DeleteFunc(index, func(p pairPosition) bool {
		text := p.text()
		r, size := utf8.DecodeRuneInString(text)
		return size != len(text) || r < utf8.RuneSelf
	})
	sort.Slice(index, func(i, j int) bool {
		a, b := index[i].character(), index[j].character()
		return a < b || a == b && index[i] < index[j]
	})
	return slices.CompactFunc(index, func(a, b pairPosition) bool { return a.character() == b.character() })
}

func symbolNamed(name string) (node, bool) {
	index := positionsByName()
	i := sort.Search(len(index), func(i int) bool { return index[i].name() >= name })
	if i == len(index) || index[i].name() != name {
		return node{}, false
	}
	return index[i].node(), true
}

func symbolTyped(text string) node {
	n := node{kind: symbol, class: ordinary, text: text}
	if len(text) > 1 {
		r, size := utf8.DecodeRuneInString(text)
		switch {
		case size != len(text):
			return n
		case r == '−':
			n.class = binary
			return n
		case r == '⊥':
			n.class = relation
			return n
		}
		index := positionsByCharacter()
		i := sort.Search(len(index), func(i int) bool { return index[i].character() >= r })
		if i < len(index) && index[i].character() == r {
			return index[i].node()
		}
		return n
	}
	switch text[0] {
	case '+':
		n.class = binary
	case '-':
		n.text, n.class = "−", binary
	case '*':
		n.text, n.class = "∗", binary
	case '=', '<', '>', ':':
		n.class = relation
	case ',', ';':
		n.class = punctuation
	case '(', '[', '{':
		n.class = opening
	case ')', ']', '}', '!', '?':
		n.class = closing
	case '`':
		n.text = "‘"
	}
	return n
}

func negatedForm(r rune) (rune, bool) {
	return counterpart(r,
		"=∈∋∃⊂⊃⊆⊇≡∼≈≃≅<>≤≥∣|∥⊢⊨⊩→←↔⇒⇐⇔≺≻≼≽⪯⪰⊑⊒⊲⊳⊴⊵≍≲≳≶≷",
		"≠∉∌∄⊄⊅⊈⊉≢≁≉≄≇≮≯≰≱∤∤∦⊬⊭⊮↛↚↮⇏⇍⇎⊀⊁⋠⋡⋠⋡⋢⋣⋪⋫⋬⋭≭≴≵≸≹")
}

func counterpart(r rune, from, to string) (rune, bool) {
	for _, f := range from {
		t, size := utf8.DecodeRuneInString(to)
		if f == r {
			return t, true
		}
		to = to[size:]
	}
	return 0, false
}
