package canarytest

import (
	"math/rand/v2"
	"sync"
	"time"
)

// Reader is a deterministic io.Reader. The same seed gives the same bytes.
type Reader struct {
	mu sync.Mutex
	r  *rand.Rand
}

// NewReader returns a reader seeded with seed.
func NewReader(seed uint64) *Reader {
	return &Reader{r: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))} //nolint:gosec // a seeded generator is the point of this fake
}

// Read fills p, never fails.
func (r *Reader) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range p {
		p[i] = byte(r.r.Uint32() & 0xff)
	}
	return len(p), nil
}

// Clock returns a clock that starts at start and advances by step on every call.
func Clock(start time.Time, step time.Duration) func() time.Time {
	var mu sync.Mutex
	now := start
	return func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		t := now
		now = now.Add(step)
		return t
	}
}
