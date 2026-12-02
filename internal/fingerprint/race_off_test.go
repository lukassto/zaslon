//go:build !race

package fingerprint

// raceEnabled is false in normal builds, where latency budgets are asserted.
const raceEnabled = false
