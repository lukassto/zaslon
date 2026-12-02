package stats

import (
	"math"
	"testing"
	"time"
)

func TestWilson(t *testing.T) {
	r := Wilson(0, 10)
	if r.Lo != 0 || math.Abs(r.Hi-0.27753) > 1e-4 {
		t.Fatalf("%+v", r)
	}
	r = Wilson(50, 100)
	if math.Abs(r.Lo-0.40383) > 1e-4 || math.Abs(r.Hi-0.59617) > 1e-4 || r.P != 0.5 {
		t.Fatalf("%+v", r)
	}
	if r = Wilson(10, 10); r.Hi != 1 || r.Lo < 0.69 {
		t.Fatalf("%+v", r)
	}
	if (Wilson(1, 0) != Rate{}) {
		t.Fatal("n=0")
	}
}

func TestPercentilesAndMedian(t *testing.T) {
	s := make([]float64, 100)
	for i := range s {
		s[i] = float64(i + 1)
	}
	if Percentile(s, 0.5) != 50 || Percentile(s, 0.95) != 95 || Percentile(s, 0.99) != 99 || Percentile(s, 1) != 100 || Percentile(s, 0) != 1 {
		t.Fatal("nearest rank")
	}
	if Percentile(nil, 0.5) != 0 || Median(nil) != 0 || Mean(nil) != 0 {
		t.Fatal("empty")
	}
	if Median([]float64{3, 1, 2}) != 2 || Median([]float64{4, 1, 2, 3}) != 2.5 || Mean([]float64{1, 3}) != 2 {
		t.Fatal("median")
	}
}

func TestOfDurations(t *testing.T) {
	q := OfDurations([]time.Duration{time.Millisecond, 3 * time.Millisecond, 2 * time.Millisecond})
	if q.N != 3 || q.P50 != 2 || q.P99 != 3 || q.MeanMS != 2 {
		t.Fatalf("%+v", q)
	}
}
