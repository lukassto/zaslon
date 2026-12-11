package ledger

import "fmt"

// VoidReason applies the pre-registered void criteria to one guard of a run:
// errors on more than maxShare of the cases, or no result at all. It returns
// the empty string when the result stands. Nothing else voids a result,
// including bad numbers.
func VoidReason(errs, total, notEvaluated int, maxShare float64) string {
	if total == 0 || notEvaluated >= total {
		return "no results"
	}
	if float64(errs) > maxShare*float64(total) {
		return fmt.Sprintf("errors on %d of %d cases", errs, total)
	}
	return ""
}
