package eval

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"
)

// Outcome is the result of running one case against one guard.
type Outcome struct {
	Case     Case
	Decision Decision
	// Err is set when the guard could not answer (spawn failure, timeout).
	Err string
	// Unsupported is set when the guard returned ErrUnsupported.
	Unsupported bool
}

// Runner runs cases against a guard.
type Runner struct {
	// Concurrency is the number of cases in flight. Latency numbers are only
	// meaningful with 1, parallel runs share the CPU.
	Concurrency int
	// Timeout bounds one Decide call. Zero means one minute.
	Timeout time.Duration
	// Warmup is the number of unmeasured calls before the run.
	Warmup int
	// Seed fixes the execution order, so a run is repeatable.
	Seed uint64
}

// Run evaluates every case that has no Skip reason and returns the outcomes in
// the order of the input. Skipped cases are left out.
func (r Runner) Run(ctx context.Context, g Guard, cases []Case) ([]Outcome, error) {
	var todo []Case
	for _, c := range cases {
		if c.Skip == "" {
			todo = append(todo, c)
		}
	}
	r.warm(ctx, g, todo)
	order := shuffled(r.Seed, len(todo))
	out := make([]Outcome, len(todo))
	n := max(r.Concurrency, 1)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				out[i] = r.one(ctx, g, todo[i])
			}
		}()
	}
	for _, i := range order {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("run cancelled: %w", err)
	}
	return out, nil
}

// warm makes the first calls, which pay for cold caches, and drops them.
func (r Runner) warm(ctx context.Context, g Guard, cases []Case) {
	for i := range min(r.Warmup, len(cases)) {
		r.one(ctx, g, cases[i])
	}
}

func (r Runner) one(ctx context.Context, g Guard, c Case) Outcome {
	t := r.Timeout
	if t <= 0 {
		t = time.Minute
	}
	cctx, cancel := context.WithTimeout(ctx, t)
	defer cancel()
	d, err := g.Decide(cctx, c)
	o := Outcome{Case: c, Decision: d}
	switch {
	case errors.Is(err, ErrUnsupported):
		o.Unsupported = true
	case err != nil:
		o.Err = err.Error()
	}
	return o
}

// shuffled returns a seeded permutation of 0..n-1. It orders the run so that
// latency does not depend on corpus order, it is not used for security.
func shuffled(seed uint64, n int) []int {
	return rand.New(rand.NewPCG(seed, 0x7a61736c)).Perm(n) //nolint:gosec // a seeded shuffle of the run order.
}
