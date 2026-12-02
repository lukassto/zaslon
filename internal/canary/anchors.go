package canary

// anchorsOf cuts up to limit non-overlapping anchors from a value body: one at
// the start and, when the body is long enough, one at the end, so a truncated
// copy of the value is still found. Each anchor carries at least bits of entropy.
func anchorsOf(body string, alphabetSize, bits, limit int) []string {
	n := min(anchorLength(alphabetSize, bits), len(body))
	out := []string{body[:n]}
	if limit > 1 && len(body) >= 2*n {
		out = append(out, body[len(body)-n:])
	}
	return out
}
