package secrets

// The values here are the last resort for the package-level functions when the
// embedded data itself cannot be loaded, so they cannot come from the data.
// They are deliberately few and are checked against data/limits.yml by a test.

const (
	fallbackPlaceholderPrefix = "[REDACTED:"
	fallbackPlaceholderSuffix = "]"
	fallbackRule              = "data-unavailable"
	fallbackCategory          = "system"
	fallbackWhy               = "the secret detection data could not be loaded"
)

// failClosedText replaces the whole input by one placeholder.
func failClosedText(s string) (string, []Finding) {
	if s == "" {
		return s, nil
	}
	out := fallbackPlaceholderPrefix + RuleScanLimit + fallbackPlaceholderSuffix
	return out, []Finding{{Rule: RuleScanLimit, Start: 0, End: len(s)}}
}

// unavailableMatch is the verdict when no catalogue is available: ask.
func unavailableMatch() PathMatch {
	return PathMatch{Rule: fallbackRule, Category: fallbackCategory, Why: fallbackWhy}
}
