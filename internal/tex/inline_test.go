package tex

import "testing"

func TestInline(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"small powers", `x^2 + x_i^{n-1} + A^T`, "x² + xᵢⁿ⁻¹ + Aᵀ"},
		{"powers without small letters", `e^{i\pi} + x^\alpha + x^\infty`, "e^(iπ) + xᵅ + x^∞"},
		{"a power that touches what follows", `e^\pi x`, "e^(π)x"},
		{"a power of a power", `{x^2}^3 + x^{y^z}`, "(x²)³ + x^(yᶻ)"},
		{"a subscript before a bracket", `p_\theta(x|z)`, "p_θ(x|z)"},
		{"subscripts without small letters", `x_{i,j}^2 + L_\theta`, "x_(i,j)² + L_θ"},
		{"primes", `f'(x) + f''_i + x'^2`, "f′(x) + f″ᵢ + x′²"},
		{"degrees, daggers and stars", `90^\circ + A^\dagger + x^*`, "90° + A† + x*"},
		{"fraction", `\frac{a+b}{c}`, "(a+b)/c"},
		{"fraction with a product below", `\frac{1}{2a}`, "1/(2a)"},
		{"fraction beside a factor", `\frac{a}{b}x + 3\frac{5}{7}`, "(a/b)x + 3(5/7)"},
		{"fraction that is one character", `\frac12 mv^2`, "½mv²"},
		{"derivatives", `\frac{dy}{dx} = \frac{\partial^2 f}{\partial x \partial y}`, "dy/dx = ∂²f/∂x∂y"},
		{"Bayes", `P(A|B) = \frac{P(B|A)P(A)}{P(B)}`, "P(A|B) = P(B|A)P(A)/P(B)"},
		{"nested fractions", `\frac{\frac{a}{b}}{c}`, "(a/b)/c"},
		{"negative fraction", `-\frac{a}{b}`, "−a/b"},
		{"roots", `\sqrt{x+1} + \sqrt2 + \sqrt[3]{x} + \sqrt{\hat{v}_t}`, "√(x+1) + √2 + ³√x + √v̂ₜ"},
		{"a root before a factor", `\sqrt{2}x`, "√(2)x"},
		{"sum", `\sum_{i=1}^n x_i`, "∑ᵢ₌₁ⁿ xᵢ"},
		{"sum with plain limits", `\sum_{c=1}^M p_c`, "∑_(c=1)^M p_c"},
		{"sum over several lines", `\sum_{\substack{i<m\\j<n}} a`, "∑_(i<m, j<n) a"},
		{"integral", `\int_0^\infty e^{-x}\,dx`, "∫₀^∞ e⁻ˣ dx"},
		{"limit", `\lim_{x \to 0} \frac{\sin x}{x}`, "lim_(x→0) (sin x)/x"},
		{"binomial", `\binom{n}{k}`, "(n choose k)"},
		{"accents", `\hat{y} + \bar{x} + \vec{v} + \overline{AB}`, "ŷ + x̄ + v⃗ + A̅B̅"},
		{"matrix", `\begin{pmatrix} 1 & 2 \\ 3 & 4 \end{pmatrix}`, "(1, 2; 3, 4)"},
		{"augmented matrix", `\left[\begin{array}{c|c} a & b \end{array}\right]`, "[a | b]"},
		{"cases", `|x| = \begin{cases} x & \text{if } x \ge 0 \\ -x & x < 0 \end{cases}`, "|x| = {x if x ≥ 0; −x, x < 0}"},
		{"aligned equations", `\begin{aligned} a &= b \\ &= c \end{aligned}`, "a = b; = c"},
		{"arrows with text", `X \xrightarrow{f} Y`, "X ─f─→ Y"},
		{"frame", `\boxed{42}`, "▏42▕"},
		{"crossed out", `\cancel{x} \not= y`, "x̸ ≠ y"},
		{"tag", `a = b \tag{7}`, "a = b  (7)"},
		{"water", `\ce{H2O}`, "H₂O"},
		{"reaction", `\ce{2H2 + O2 -> 2H2O}`, "2 H₂ + O₂ ──→ 2 H₂O"},
		{"ions, isotopes and bonds", `\ce{SO4^2-}, \ce{^{227}_{90}Th+}, \ce{CH2=CH2}`, "SO₄²⁻, ²²⁷₉₀Th⁺, CH₂=CH₂"},
		{"hydrate", `\ce{CuSO4*5H2O}`, "CuSO₄·5H₂O"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := Inline(c.src)
			if err != nil || got != c.want {
				t.Errorf("%s\n got %q, %v\nwant %q", c.src, got, err, c.want)
			}
		})
	}
}

func TestSpacing(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"operators and relations", `a+b=c`, "a + b = c"},
		{"unary minus", `-x = -(-y)`, "−x = −(−y)"},
		{"unary minus before a function", `(-\sin x, -\sum_i x_i)`, "(−sin x, −∑ᵢ xᵢ)"},
		{"unary minus after a comma", `(-1,-2)`, "(−1, −2)"},
		{"calls", `f(x,y)`, "f(x, y)"},
		{"calls with growing brackets", `f\left(x\right)`, "f(x)"},
		{"functions", `\sin x + \log(y) + \max(a,b)`, "sin x + log(y) + max(a, b)"},
		{"map", `f\colon X\to Y`, "f: X → Y"},
		{"dots", `x_1,\dots,x_n; x_1+\dots+x_n`, "x₁, …, xₙ; x₁ + ⋯ + xₙ"},
		{"thousands", `1,000 + 1{,}000 + (1,2)`, "1,000 + 1,000 + (1, 2)"},
		{"explicit spaces", `a\,b\;c\quad d\qquad e\!f`, "a b c  d    ef"},
		{"a space beside a relation", `a\;=\;b`, "a = b"},
		{"words", `x \text{ if } y`, "x if y"},
		{"formula inside words", `\text{so $x^2$ is even}`, "so x² is even"},
		{"modulus", `a \equiv b \pmod n`, "a ≡ b (mod n)"},
		{"sets", `\{x \mid x > 0\}`, "{x | x > 0}"},
		{"comments", "a % ignored\n + b", "a + b"},
		{"typed symbols", `∀x∈ℝ: x≤∞`, "∀x ∈ ℝ : x ≤ ∞"},
		{"braces hide an operator", `a{=}b`, "a=b"},
		{"colours", `\color{red}a \textcolor{blue}{+} \colorbox{red}{b c}`, "a + b c"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := Inline(c.src)
			if err != nil || got != c.want {
				t.Errorf("%s\n got %q, %v\nwant %q", c.src, got, err, c.want)
			}
		})
	}
}

func TestAlphabets(t *testing.T) {
	for src, want := range map[string]string{
		`\mathbb{RNZQCE}`:              "ℝℕℤℚℂ𝔼",
		`\mathbb{1}`:                   "𝟙",
		`\mathcal{LHA}`:                "ℒℋ𝒜",
		`\mathfrak{gRH}`:               "𝔤ℜℌ",
		`{\cal L} L`:                   "ℒL",
		`\mathbf{x}\boldsymbol{\beta}`: "xβ",
		`\text{caf\'e na\"{i}ve}`:      "café naïve",
		"\\text{``a'' -- b---c}":       "“a” – b—c",
	} {
		if got, err := Inline(src); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", src, got, err, want)
		}
	}
}

func TestMacros(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"plain", `\def\R{\mathbb{R}} x \in \R`, "x ∈ ℝ"},
		{"with arguments", `\newcommand{\pair}[2]{\langle #1, #2\rangle} \pair{a}{b}`, "⟨a, b⟩"},
		{"with a default", `\newcommand{\p}[2][2]{#2^{#1}} \p{x} + \p[3]{x}`, "x² + x³"},
		{"over an old one", `\let\old\vec \renewcommand{\vec}[1]{\old{#1}'} \vec{x}`, "x⃗′"},
		{"kept to its group", `\def\a{x} {\def\a{y} \a} \a`, "yx"},
		{"an operator", `\DeclareMathOperator{\tr}{tr} \tr A`, "tr A"},
		{"only when missing", `\def\a{x} \providecommand{\a}{y} \a`, "x"},
		{"keeping a space at the end", `\newcommand{\w}[1]{\text{#1}} \w{if }x`, "if x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := Inline(c.src)
			if err != nil || got != c.want {
				t.Errorf("%s\n got %q, %v\nwant %q", c.src, got, err, c.want)
			}
		})
	}
}
