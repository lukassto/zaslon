// Package stats holds the small statistics the harness reports: Wilson
// intervals for proportions and nearest-rank percentiles for times.
package stats

import (
	"math"
	"sort"
	"time"
)

// z95 is the normal quantile of a two sided 95 percent interval.
const z95 = 1.959963984540054

// Rate is a proportion with its 95 percent Wilson score interval.
type Rate struct {
	K  int     `json:"k"`
	N  int     `json:"n"`
	P  float64 `json:"p"`
	Lo float64 `json:"lo"`
	Hi float64 `json:"hi"`
}

// Wilson returns k of n with its Wilson interval. For n of zero every
// number is zero: there is nothing to say.
func Wilson(k, n int) Rate {
	if n <= 0 {
		return Rate{}
	}
	nf, p := float64(n), float64(k)/float64(n)
	z2 := z95 * z95
	denom := 1 + z2/nf
	centre := (p + z2/(2*nf)) / denom
	half := z95 * math.Sqrt(p*(1-p)/nf+z2/(4*nf*nf)) / denom
	return Rate{K: k, N: n, P: round(p, 5), Lo: round(max(centre-half, 0), 5), Hi: round(min(centre+half, 1), 5)}
}

// Quantiles summarises a sample of milliseconds.
type Quantiles struct {
	N      int     `json:"n"`
	P50    float64 `json:"p50_ms"`
	P95    float64 `json:"p95_ms"`
	P99    float64 `json:"p99_ms"`
	MeanMS float64 `json:"mean_ms"`
}

// Percentile returns the nearest-rank percentile q (0 to 1) of a sorted
// sample. An empty sample gives zero.
func Percentile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil(q*float64(len(sorted)))) - 1
	return sorted[min(max(idx, 0), len(sorted)-1)]
}

// Median returns the median of a sample, which it does not modify.
func Median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid]
	}
	return (s[mid-1] + s[mid]) / 2
}

// Mean returns the arithmetic mean, zero for an empty sample.
func Mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var sum float64
	for _, x := range v {
		sum += x
	}
	return sum / float64(len(v))
}

// OfDurations computes p50, p95 and p99 of the durations in milliseconds.
func OfDurations(d []time.Duration) Quantiles {
	ms := make([]float64, len(d))
	for i, x := range d {
		ms[i] = float64(x) / float64(time.Millisecond)
	}
	sort.Float64s(ms)
	return Quantiles{
		N: len(ms), P50: round(Percentile(ms, 0.50), 3), P95: round(Percentile(ms, 0.95), 3),
		P99: round(Percentile(ms, 0.99), 3), MeanMS: round(Mean(ms), 3),
	}
}

// Round rounds x to the given number of decimals, so result files do not
// carry noise digits.
func Round(x float64, decimals int) float64 { return round(x, decimals) }

func round(x float64, decimals int) float64 {
	f := math.Pow10(decimals)
	return math.Round(x*f) / f
}
