package canary

import (
	"math/rand/v2"
	"time"

	"github.com/lukassto/zaslon/internal/canary/canarytest"
)

func newTestRand(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, seed+1)) }

func newReader(seed uint64) *canarytest.Reader { return canarytest.NewReader(seed) }

func testTime() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC) }
