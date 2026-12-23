package tex

import "testing"

func BenchmarkDisplay(b *testing.B) {
	for name, src := range map[string]string{
		"quadratic": `x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}`,
		"attention": `\text{Attention}(Q, K, V) = \text{softmax}\left(\frac{QK^T}{\sqrt{d_k}}\right)V`,
		"taylor":    `f(x) = \sum_{n=0}^\infty \frac{f^{(n)}(a)}{n!}(x-a)^n`,
		"matrix":    `A = \begin{pmatrix} a_{11} & a_{12} & a_{13} \\ a_{21} & a_{22} & a_{23} \\ a_{31} & a_{32} & a_{33} \end{pmatrix}`,
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Display(src, 80); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkInline(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Inline(`\sum_{i=1}^{n} \frac{x_i^2}{2\sigma^2} \le \alpha`); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSymbolIndex(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		indexByName()
	}
}
