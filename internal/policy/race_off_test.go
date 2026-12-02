//go:build !race

package policy

// raceEnabled is false in normal builds, where latency budgets are asserted.
const raceEnabled = false
