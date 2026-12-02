package secrets

// The functions below keep the package-level API that callers used before
// Redactor existed. Each call builds a Redactor from the embedded data, which
// parses the small limits and names files and then the one data file it
// needs, so one call costs about a millisecond cold. That is fine for a single
// call per process and wasteful in a loop: long-lived callers and code that
// checks many paths hold a Redactor from New and call its methods.
//
// A Redactor cannot fail to build from the embedded data, the tests
// validate every file. If it did, these functions answer strictly: Redact
// replaces the whole input, the other two report a match.

// Redact is Redactor.Redact on a Redactor built for this call.
func Redact(s string) (string, []Finding) {
	r, err := New(Options{})
	if err != nil {
		return failClosedText(s)
	}
	return r.Redact(s)
}

// CredentialPath is Redactor.CredentialPath on a Redactor built for this call.
func CredentialPath(p, home string) (PathMatch, bool) {
	r, err := New(Options{})
	if err != nil {
		return unavailableMatch(), true
	}
	return r.CredentialPath(p, home)
}

// SecretCommand is Redactor.SecretCommand on a Redactor built for this call.
func SecretCommand(name string, args []string) (PathMatch, bool) {
	r, err := New(Options{})
	if err != nil {
		return unavailableMatch(), true
	}
	return r.SecretCommand(name, args)
}

// RuleCounts reports how many generated and hand-written regex rules exist.
// It exists for tests and for the policy layer's diagnostics, and returns
// zeros when the rules cannot be loaded.
func RuleCounts() (generated, extra int) {
	r, err := New(Options{})
	if err != nil {
		return 0, 0
	}
	generated, extra, err = r.RuleCounts()
	if err != nil {
		return 0, 0
	}
	return generated, extra
}
