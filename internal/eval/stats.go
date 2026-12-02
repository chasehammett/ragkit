package eval

import (
	"math"
	"math/rand/v2"
	"sort"
)

// Mean of xs (0 for empty).
func Mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// BootstrapCI returns a percentile bootstrap confidence interval for the
// mean of xs at the given level (e.g. 0.95).
func BootstrapCI(xs []float64, level float64, resamples int, seed uint64) (lo, hi float64) {
	if len(xs) == 0 {
		return 0, 0
	}
	r := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
	means := make([]float64, resamples)
	n := len(xs)
	for b := range resamples {
		var s float64
		for range n {
			s += xs[r.IntN(n)]
		}
		means[b] = s / float64(n)
	}
	sort.Float64s(means)
	alpha := (1 - level) / 2
	return quantile(means, alpha), quantile(means, 1-alpha)
}

func quantile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	pos := q * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	frac := pos - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

// PairedRandomization is a two-sided paired sign-flip permutation test on
// the mean difference a-b. It is the standard significance test for IR
// system comparisons (Smucker et al., CIKM 2007). Returns the observed mean
// difference and its p-value.
func PairedRandomization(a, b []float64, permutations int, seed uint64) (diff, p float64) {
	n := min(len(a), len(b))
	if n == 0 {
		return 0, 1
	}
	d := make([]float64, n)
	for i := range n {
		d[i] = a[i] - b[i]
	}
	obs := Mean(d)
	r := rand.New(rand.NewPCG(seed, 0x2545f4914f6cdd1d))
	extreme := 0
	const eps = 1e-12
	for range permutations {
		var s float64
		for _, x := range d {
			if r.IntN(2) == 0 {
				s += x
			} else {
				s -= x
			}
		}
		if math.Abs(s/float64(n)) >= math.Abs(obs)-eps {
			extreme++
		}
	}
	return obs, float64(extreme+1) / float64(permutations+1)
}

// Percentile of xs at q in [0,1] (linear interpolation). Does not modify xs.
func Percentile(xs []float64, q float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return quantile(s, q)
}

// Holm applies the Holm-Bonferroni step-down correction to a family of
// p-values, controlling the family-wise error rate when several configs
// are each compared against the same baseline. Output is aligned with input.
func Holm(p []float64) []float64 {
	m := len(p)
	idx := make([]int, m)
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return p[idx[a]] < p[idx[b]] })
	out := make([]float64, m)
	running := 0.0
	for rank, i := range idx {
		adj := math.Min(1, float64(m-rank)*p[i])
		running = math.Max(running, adj)
		out[i] = running
	}
	return out
}
