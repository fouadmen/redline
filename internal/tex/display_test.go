package tex

import (
	"strings"
	"testing"
)

var drawings = []struct {
	name, src string
	base      int
	want      string
}{
	{"quadratic formula", `x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}`, 2, `
           ________
     −b ± √b² − 4ac
x = ────────────────
           2a
`},
	{"Gaussian integral", `\int_{-\infty}^{\infty} e^{-x^2}\,dx = \sqrt{\pi}`, 1, `
⌠∞   −x²       _
⎮   e    dx = √π
⌡−∞
`},
	{"Euler", `e^{i\pi} + 1 = 0`, 1, `
 iπ
e   + 1 = 0
`},
	{"Taylor series", `f(x) = \sum_{n=0}^{\infty} \frac{f^{(n)}(a)}{n!}(x-a)^n`, 1, `
        ∞   f⁽ⁿ⁾(a)
f(x) =  ∑  ───────── (x − a)ⁿ
       n=0    n!
`},
	{"derivative as a limit", `f'(x) = \lim_{h \to 0} \frac{f(x+h) - f(x)}{h}`, 1, `
             f(x + h) − f(x)
f′(x) = lim ─────────────────
        h→0         h
`},
	{"two by two matrix", `A = \begin{pmatrix} a & b \\ c & d \end{pmatrix}, \quad \det A = ad - bc`, 1, `
    ⎛ a  b ⎞
A = ⎜      ⎟,  det A = ad − bc
    ⎝ c  d ⎠
`},
	{"matrix with dots", `I_n = \begin{bmatrix} 1 & 0 & \cdots & 0 \\ 0 & 1 & \cdots & 0 \\ \vdots & \vdots & \ddots & \vdots \\ 0 & 0 & \cdots & 1 \end{bmatrix}`, 1, `
     ⎡ 1  0  ⋯  0 ⎤
Iₙ = ⎢ 0  1  ⋯  0 ⎥
     ⎢ ⋮  ⋮  ⋱  ⋮ ⎥
     ⎣ 0  0  ⋯  1 ⎦
`},
	{"matrix with tall cells", `\begin{bmatrix} \frac{1}{2} & 0 \\ 0 & -1 \end{bmatrix}`, 2, `
⎡  1      ⎤
⎢ ───   0 ⎥
⎢  2      ⎥
⎢         ⎥
⎣  0   −1 ⎦
`},
	{"augmented matrix", `\left[\begin{array}{cc|c} 1 & 2 & 3 \\ 4 & 5 & 6 \end{array}\right]`, 1, `
⎡ 1  2 │ 3 ⎤
⎢      │   ⎥
⎣ 4  5 │ 6 ⎦
`},
	{"ruled array", `\begin{array}{|c|c|} \hline a & b \\ \hline c & d \\ \hline \end{array}`, 2, `
┌───┬───┐
│ a │ b │
├───┼───┤
│ c │ d │
└───┴───┘
`},
	{"truth table", `\begin{array}{c|c} p & \neg p \\ \hline 1 & 0 \\ 0 & 1 \end{array}`, 1, `
p │ ¬p
──┼───
1 │  0
0 │  1
`},
	{"cases", `|x| = \begin{cases} x & \text{if } x \geq 0 \\ -x & \text{if } x < 0 \end{cases}`, 1, `
      ⎧ x   if x ≥ 0
|x| = ⎨
      ⎩ −x  if x < 0
`},
	{"recurrence with a tall case", `T(n) = \begin{cases} O(1) & n \le 1 \\ 2T\left(\frac{n}{2}\right) + O(n) & \text{otherwise} \end{cases}`, 2, `
       ⎧ O(1)            n ≤ 1
       ⎪
T(n) = ⎨   ⎛ n ⎞
       ⎪ 2T⎜───⎟ + O(n)  otherwise
       ⎩   ⎝ 2 ⎠
`},
	{"system of three equations", `\begin{cases} \dot{x} = \sigma(y - x) \\ \dot{y} = x(\rho - z) - y \\ \dot{z} = xy - \beta z \end{cases}`, 1, `
⎧ ẋ = σ(y − x)
⎨ ẏ = x(ρ − z) − y
⎩ ż = xy − βz
`},
	{"aligned equations", `\begin{aligned} (a+b)^2 &= (a+b)(a+b) \\ &= a^2 + 2ab + b^2 \end{aligned}`, 0, `
(a + b)² = (a + b)(a + b)
         = a² + 2ab + b²
`},
	{"two pairs of columns", `\begin{align*} x &= 1 & y &= 2 \\ z &= 33 & w &= 4 \end{align*}`, 0, `
x = 1     y = 2
z = 33    w = 4
`},
	{"columns that line up terms", `\begin{alignat}{2} 10&x+ &3&y = 2 \\ 3&x+&13&y = 4 \end{alignat}`, 0, `
10x +  3y = 2
 3x + 13y = 4
`},
	{"tagged equations", `\begin{align} a &= b + c \tag{1} \\ d &= \frac{e}{f} \tag{2} \end{align}`, 2, `
a = b + c    (1)

     e
d = ───      (2)
     f
`},
	{"nested fractions", `\frac{\frac{a}{b}}{1 + \frac{c}{d}}`, 3, `
    a
   ───
    b
─────────
      c
 1 + ───
      d
`},
	{"continued fraction", `\varphi = 1 + \cfrac{1}{1 + \cfrac{1}{1 + \cfrac{1}{1 + \ddots}}}`, 1, `
                 1
φ = 1 + ───────────────────
                   1
         1 + ─────────────
                     1
              1 + ───────
                   1 + ⋱
`},
	{"nested roots", `\sqrt{1 + \sqrt{1 + \sqrt{1 + x}}}`, 3, `
    _________________
   ╱       __________
  ╱       ╱     _____
╲╱  1 + ╲╱ 1 + √1 + x
`},
	{"roots with an index", `\sqrt[3]{x} + \sqrt[n]{\frac{a}{b}}`, 2, `
          ___
  _      ╱ a
³√x + ⁿ ╱ ───
      ╲╱   b
`},
	{"Maxwell", `\begin{aligned} \nabla \cdot \mathbf{E} &= \frac{\rho}{\varepsilon_0} \\ \nabla \cdot \mathbf{B} &= 0 \\ \nabla \times \mathbf{E} &= -\frac{\partial \mathbf{B}}{\partial t} \\ \nabla \times \mathbf{B} &= \mu_0 \mathbf{J} + \mu_0\varepsilon_0 \frac{\partial \mathbf{E}}{\partial t} \end{aligned}`, 6, `
         ρ
∇ · E = ────
         ε₀

∇ · B = 0

           ∂B
∇ × E = − ────
           ∂t

                    ∂E
∇ × B = μ₀J + μ₀ε₀ ────
                    ∂t
`},
	{"Schrödinger", `i\hbar\frac{\partial}{\partial t}\Psi(\mathbf{r},t) = \left[ -\frac{\hbar^2}{2m}\nabla^2 + V(\mathbf{r},t) \right] \Psi(\mathbf{r},t)`, 1, `
    ∂             ⎡   ℏ²              ⎤
iℏ ──── Ψ(r, t) = ⎢− ──── ∇² + V(r, t)⎥ Ψ(r, t)
    ∂t            ⎣   2m              ⎦
`},
	{"Stokes", `\oint_{\partial\Sigma} \mathbf{F}\cdot d\mathbf{r} = \iint_{\Sigma} (\nabla\times\mathbf{F})\cdot d\mathbf{S}`, 0, `
∮   F · dr = ∬  (∇ × F) · dS
 ∂Σ           Σ
`},
	{"Bayes", `P(A \mid B) = \frac{P(B \mid A)\,P(A)}{P(B)}`, 1, `
            P(B | A) P(A)
P(A | B) = ───────────────
                P(B)
`},
	{"softmax", `\text{softmax}(z)_i = \frac{e^{z_i}}{\sum_{j=1}^{K} e^{z_j}}`, 2, `
                   zᵢ
                  e
softmax(z)ᵢ = ───────────
                      zⱼ
               ∑ⱼ₌₁ᴷ e
`},
	{"attention", `\text{Attention}(Q, K, V) = \text{softmax}\left(\frac{QK^T}{\sqrt{d_k}}\right)V`, 1, `
                            ⎛ QKᵀ ⎞
Attention(Q, K, V) = softmax⎜─────⎟ V
                            ⎜  __ ⎟
                            ⎝ √dₖ ⎠
`},
	{"normal density", `f(x) = \frac{1}{\sigma\sqrt{2\pi}} e^{-\frac{(x-\mu)^2}{2\sigma^2}}`, 1, `
         1     −(x−μ)²/(2σ²)
f(x) = ────── e
          __
        σ√2π
`},
	{"standard deviation", `\sigma = \sqrt{\frac{1}{N}\sum_{i=1}^N (x_i - \mu)^2}`, 2, `
        ___________________
       ╱ 1
σ =   ╱ ─── ∑ᵢ₌₁ᴺ (xᵢ − μ)²
    ╲╱   N
`},
	{"binomial theorem", `(x+y)^n = \sum_{k=0}^{n} \binom{n}{k} x^k y^{n-k}`, 1, `
            n  ⎛n⎞
(x + y)ⁿ =  ∑  ⎜ ⎟ xᵏyⁿ⁻ᵏ
           k=0 ⎝k⎠
`},
	{"compound interest limit", `\lim_{n\to\infty}\left(1+\frac{1}{n}\right)^n = e`, 1, `
    ⎛     1 ⎞ⁿ
lim ⎜1 + ───⎟  = e
n→∞ ⎝     n ⎠
`},
	{"Cauchy and Schwarz", `\Big(\sum_{k=1}^n a_k b_k\Big)^2 \leq \Big(\sum_{k=1}^n a_k^2\Big) \Big(\sum_{k=1}^n b_k^2\Big)`, 1, `
⎛ n      ⎞²   ⎛ n     ⎞ ⎛ n     ⎞
⎜ ∑  aₖbₖ⎟  ≤ ⎜ ∑  aₖ²⎟ ⎜ ∑  bₖ²⎟
⎝k=1     ⎠    ⎝k=1    ⎠ ⎝k=1    ⎠
`},
	{"limits on several lines", `\sum_{\substack{0<i<m\\0<j<n}} P(i,j)`, 0, `
  ∑   P(i, j)
0<i<m
0<j<n
`},
	{"expectation under a distribution", `\max_{\theta} \mathbb{E}_{x \sim p}\left[\log D_\theta(x)\right]`, 0, `
max 𝔼   ⎡log D (x)⎤
 θ   x∼p⎣     θ   ⎦
`},
	{"integral of a tall term", `\int \frac{1}{x}\,dx = \ln|x| + C`, 1, `
⌠  1
⎮ ─── dx = ln |x| + C
⌡  x
`},
	{"evaluated at a point", `\left.\frac{df}{dx}\right|_{x=0}`, 1, `
 df │
────│
 dx │ₓ₌₀
`},
	{"labelled braces", `\overbrace{x + \cdots + x}^{n \text{ terms}} = \underbrace{a+b+c}_{\text{note}}`, 2, `
 n terms
╭───┴───╮
x + ⋯ + x = a + b + c
            ╰───┬───╯
              note
`},
	{"labelled arrows", `X \xrightarrow{f} Y \xrightarrow[g]{\text{long label}} Z`, 1, `
   f     long label
X ──→ Y ───────────→ Z
             g
`},
	{"vectors and lines", `\vec{F} = m\vec{a}, \quad \overline{AB} \parallel \underline{CD}, \quad \overrightarrow{PQ}, \quad \hat{x} + \bar{y}`, 1, `
→    →   __        ─→
F = ma,  AB ∥ CD,  PQ,  x̂ + ȳ
              ‾‾
`},
	{"frame", `\boxed{E = mc^2}`, 1, `
┌─────────┐
│ E = mc² │
└─────────┘
`},
	{"bra and ket", `\left\langle \psi \middle| \frac{\partial^2}{\partial x^2} \middle| \psi \right\rangle`, 1, `
 ╱ │ ∂²  │ ╲
⟨ ψ│─────│ψ ⟩
 ╲ │ ∂x² │ ╱
`},
	{"floor and ceiling", `\left\lfloor \frac{n}{2} \right\rfloor + \left\lceil \frac{n}{2} \right\rceil = n`, 1, `
⎢ n ⎥   ⎡ n ⎤
⎢───⎥ + ⎢───⎥ = n
⎣ 2 ⎦   ⎢ 2 ⎥
`},
	{"powers of a bracket", `\left(\frac{a}{b}\right)^2 + \left(\frac{a}{b}\right)^{i\pi} + \left(\frac{a}{b}\right)_n^2`, 1, `
⎛ a ⎞²   ⎛ a ⎞iπ   ⎛ a ⎞²
⎜───⎟  + ⎜───⎟   + ⎜───⎟
⎝ b ⎠    ⎝ b ⎠     ⎝ b ⎠ₙ
`},
	{"scripts without small letters", `x_{i,j}^2 + W_i^Q + {x^2}^3 + x^{y^z}`, 1, `
        Q     3    yᶻ
x²   + Wᵢ + x²  + x
 i,j
`},
	{"chemical reaction", `\ce{SO4^2- + Ba^2+ ->[\Delta] BaSO4 v}`, 1, `
              Δ
SO₄²⁻ + Ba²⁺ ──→ BaSO₄ ↓
`},
}

func TestDisplay(t *testing.T) {
	for _, c := range drawings {
		t.Run(c.name, func(t *testing.T) {
			b, err := Display(c.src, 80)
			if err != nil {
				t.Fatal(err)
			}
			if got := drawingOf(b); got != strings.Trim(c.want, "\n") || b.Base != c.base {
				t.Errorf("%s\non base row %d:\n%s\nwant base row %d:%s", c.src, b.Base, got, c.base, c.want)
			}
		})
	}
}

func drawingOf(b *Box) string {
	rows := make([]string, len(b.Rows))
	for i, row := range b.Rows {
		rows[i] = strings.TrimRight(row, " ")
	}
	return strings.Join(rows, "\n")
}

func TestLongFormulasBreak(t *testing.T) {
	const polynomial = `f(x) = a_0 + a_1 x + a_2 x^2 + a_3 x^3 + (a_4 + b_4) x^4 = \frac{p(x)}{q(x)} = r`
	for _, c := range []struct {
		name     string
		maxWidth int
		want     string
	}{
		{"nowhere when it fits", 80, `
                                               p(x)
f(x) = a₀ + a₁x + a₂x² + a₃x³ + (a₄ + b₄)x⁴ = ────── = r
                                               q(x)
`},
		{"before a relation first", 50, `
f(x) = a₀ + a₁x + a₂x² + a₃x³ + (a₄ + b₄)x⁴

        p(x)
     = ────── = r
        q(x)
`},
		{"before an operator inside a long side", 30, `
f(x) = a₀ + a₁x + a₂x² + a₃x³
       + (a₄ + b₄)x⁴

        p(x)
     = ────── = r
        q(x)
`},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, err := Display(polynomial, c.maxWidth)
			if err != nil {
				t.Fatal(err)
			}
			if got := drawingOf(b); got != strings.Trim(c.want, "\n") {
				t.Errorf("at %d:\n%s\nwant:%s", c.maxWidth, got, c.want)
			}
			if b.W > c.maxWidth {
				t.Errorf("%d wide, over %d", b.W, c.maxWidth)
			}
		})
	}
}

func TestWrappedFormulasBreakToo(t *testing.T) {
	const want = "y = a + b + c + d\n    + e + f + g + h"
	for _, src := range []string{
		`y = a + b + c + d + e + f + g + h`,
		`\begin{equation} y = a + b + c + d + e + f + g + h \end{equation}`,
		`\begin{gather*} y = a + b + c + d + e + f + g + h \end{gather*}`,
		`\begin{align} y &= a + b + c + d + e + f + g + h \end{align}`,
		`\begin{equation}\begin{split} y &= a + b + c + d + e + f + g + h \end{split}\end{equation}`,
	} {
		b, err := Display(src, 20)
		if err != nil {
			t.Fatal(err)
		}
		if got := drawingOf(b); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", src, got, want)
		}
	}
}
