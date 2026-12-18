package diagram

import (
	"cmp"
	"slices"
)

func within(c, of *cluster) bool {
	for ; c != nil; c = c.parent {
		if c == of {
			return true
		}
	}
	return false
}

func common(a, b *cluster) *cluster {
	for ; a != nil; a = a.parent {
		if within(b, a) {
			return a
		}
	}
	return nil
}

func (l *layout) order() {
	index := func() {
		for _, r := range l.ranks {
			for i, s := range r {
				s.bary = float64(i)
			}
		}
	}
	seen := map[*slot]int{}
	var walk func(*slot)
	walk = func(s *slot) {
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = len(seen)
		for _, k := range s.out {
			walk(k.to)
		}
	}
	for _, r := range l.ranks {
		for _, s := range r {
			walk(s)
		}
	}
	for _, r := range l.ranks {
		slices.SortStableFunc(r, func(a, b *slot) int { return seen[a] - seen[b] })
	}
	index()
	l.group()
	best, bestN := l.snapshot(), l.crossings()
	passes := 16
	if len(l.links) > 300 {
		passes = 4
	}
	for pass := 0; pass < passes && bestN > 0; pass++ {
		for i := range l.ranks {
			r := l.ranks[i]
			if pass%2 == 1 {
				r = l.ranks[len(l.ranks)-1-i]
			}
			next := make([]float64, len(r))
			for j, s := range r {
				ks := s.in
				if pass%2 == 1 {
					ks = s.out
				}
				next[j] = s.bary
				if len(ks) > 0 {
					sum := 0.0
					for _, k := range ks {
						if pass%2 == 1 {
							sum += k.to.bary
						} else {
							sum += k.from.bary
						}
					}
					next[j] = sum / float64(len(ks))
				}
			}
			for j, s := range r {
				s.bary = next[j]
			}
			slices.SortStableFunc(r, func(a, b *slot) int { return cmp.Compare(a.bary, b.bary) })
			for j, s := range r {
				s.bary = float64(j)
			}
		}
		l.group()
		if n := l.crossings(); n < bestN {
			best, bestN = l.snapshot(), n
		}
	}
	l.ranks = best
	index()
	if len(l.links) <= 300 {
		l.swap()
	}
}

func (l *layout) snapshot() [][]*slot {
	out := make([][]*slot, len(l.ranks))
	for i, r := range l.ranks {
		out[i] = slices.Clone(r)
	}
	return out
}

func (l *layout) group() {
	mean := map[*cluster]float64{}
	count := map[*cluster]float64{}
	for _, r := range l.ranks {
		for i, s := range r {
			at := (float64(i) + 0.5) / float64(len(r))
			for c := s.cl; c != nil; c = c.parent {
				mean[c] += at
				count[c]++
			}
		}
	}
	for c := range mean {
		mean[c] /= count[c]
	}
	for _, r := range l.ranks {
		at := map[*slot]float64{}
		for i, s := range r {
			at[s] = (float64(i) + 0.5) / float64(len(r))
		}
		slices.SortStableFunc(r, func(a, b *slot) int {
			top := common(a.cl, b.cl)
			ka, kb := at[a], at[b]
			ca, cb := below(a.cl, top), below(b.cl, top)
			if ca != nil {
				ka = mean[ca]
			}
			if cb != nil {
				kb = mean[cb]
			}
			if d := cmp.Compare(ka, kb); d != 0 || ca == cb {
				return d
			}
			return cmp.Compare(clusterIndex(l.g, ca), clusterIndex(l.g, cb))
		})
		for i, s := range r {
			s.bary = float64(i)
		}
	}
}

func below(c, top *cluster) *cluster {
	for c != nil && c.parent != top {
		c = c.parent
	}
	return c
}

func clusterIndex(g *graph, c *cluster) int { return slices.Index(g.clusters, c) }

func (l *layout) crossings() int {
	n := 0
	for i := 1; i < len(l.ranks); i++ {
		n += crossingsInto(l.ranks[i])
	}
	return n
}

func crossingsInto(r []*slot) int {
	var ends []float64
	n := 0
	for _, s := range r {
		from := len(ends)
		for _, k := range s.in {
			for _, e := range ends[:from] {
				if e > k.from.bary {
					n++
				}
			}
			ends = append(ends, k.from.bary)
		}
	}
	return n
}

func (l *layout) swap() {
	around := func(i int) int {
		n := crossingsInto(l.ranks[i])
		if i+1 < len(l.ranks) {
			n += crossingsInto(l.ranks[i+1])
		}
		return n
	}
	for range 4 {
		better := false
		for i, r := range l.ranks {
			for j := 0; j+1 < len(r); j++ {
				if r[j].cl != r[j+1].cl {
					continue
				}
				before := around(i)
				flip := func() {
					r[j], r[j+1] = r[j+1], r[j]
					r[j].bary, r[j+1].bary = float64(j), float64(j+1)
				}
				if flip(); around(i) < before {
					better = true
				} else {
					flip()
				}
			}
		}
		if !better {
			return
		}
	}
}
