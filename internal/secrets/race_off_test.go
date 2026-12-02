//go:build !race

package secrets

// raceEnabled is true when the race detector slows every operation, so
// latency budgets are not asserted.
const raceEnabled = false
