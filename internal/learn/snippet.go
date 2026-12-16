package learn

import (
	"strconv"
	"strings"
	"time"
)

// shapeTool is the prefix of the shape of a shell command.
const shapeTool = "Bash "

// idPrefix starts the id of every rule that [Snippet] writes.
const idPrefix = "user.allow-learned-"

// Snippet renders the suggestion as an `allow_exact` rule for the user
// policy, with the evidence as a comment. It returns false when the shape
// cannot be written as one exact argument vector: a shape with a placeholder
// stands for many commands, and an exact rule names one. The rule applies in
// every project, while the evidence came from one, which the comment says.
// The rule expires with the lifetime of the suggestion.
func Snippet(s Suggestion, now time.Time) (string, bool) {
	words, ok := ExactWords(s.Shape)
	if !ok || s.Class != "" {
		return "", false
	}
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = strconv.Quote(w)
	}
	command := strings.Join(words, " ")
	var b strings.Builder
	b.WriteString("  # Evidence: asked and then ran " + strconv.Itoa(s.Ran) + " times on " + strconv.Itoa(s.Days) +
		" days (" + s.First.UTC().Format(time.DateOnly) + " to " + s.Last.UTC().Format(time.DateOnly) + ") in " + s.Project + ".\n")
	b.WriteString("  # The count is runs after an ask. If the host auto-approves, it is no proof of your decision.\n")
	b.WriteString("  # An allow_exact rule applies in every project, not only the one above.\n")
	b.WriteString("  - id: " + idPrefix + s.ID + "\n")
	b.WriteString("    verdict: allow\n")
	b.WriteString("    exact: [" + strings.Join(quoted, ", ") + "]\n")
	b.WriteString("    reason: " + strconv.Quote("Learned from the audit log: it ran after an ask "+strconv.Itoa(s.Ran)+" times.") + "\n")
	b.WriteString("    expires: " + strconv.Quote(now.Add(s.TTL).UTC().Format(time.RFC3339)) + "\n")
	b.WriteString("    examples:\n      match:\n        - " + strconv.Quote(command) + "\n")
	b.WriteString("      not_match:\n        - " + strconv.Quote(command+" zaslon-extra-argument") + "\n")
	return b.String(), true
}

// ExactWords returns the words of a shell shape when every one is literal. A
// rule that names one exact argument vector, here and in the dashboard's
// drafts, can only be written from such a shape.
func ExactWords(shape string) ([]string, bool) {
	rest, ok := strings.CutPrefix(shape, shapeTool)
	if !ok || strings.ContainsAny(rest, "<>") {
		return nil, false
	}
	words := strings.Fields(rest)
	return words, len(words) > 0
}
