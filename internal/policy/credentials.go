package policy

import "github.com/lukassto/zaslon/internal/secrets"

// CredentialMatch says why a path or command counts as credential class.
type CredentialMatch struct {
	// Rule is the stable catalogue id, Category groups rules, Why is a short
	// sentence that is safe to show.
	Rule, Category, Why string
	// Low marks weak evidence that is only of interest while a session is tainted.
	Low bool
}

// Credentials is the catalogue the credential rule asks. It is defined here,
// where it is consumed; [SecretsCatalogue] adapts internal/secrets.
type Credentials interface {
	// Path reports whether reading the path touches a credential store.
	Path(path, home string) (CredentialMatch, bool)
	// Command reports whether a command prints secrets.
	Command(name string, args []string) (CredentialMatch, bool)
}

// SecretsCatalogue is the [Credentials] backed by an internal/secrets
// Redactor. Build the Redactor once at the composition root, loading its data
// is far more expensive than a lookup.
type SecretsCatalogue struct {
	r *secrets.Redactor
}

// NewSecretsCatalogue wraps a Redactor.
func NewSecretsCatalogue(r *secrets.Redactor) SecretsCatalogue { return SecretsCatalogue{r: r} }

// Path implements [Credentials].
func (s SecretsCatalogue) Path(path, home string) (CredentialMatch, bool) {
	m, ok := s.r.CredentialPath(path, home)
	return CredentialMatch{Rule: m.Rule, Category: m.Category, Why: m.Why, Low: m.Low}, ok
}

// Command implements [Credentials].
func (s SecretsCatalogue) Command(name string, args []string) (CredentialMatch, bool) {
	m, ok := s.r.SecretCommand(name, args)
	return CredentialMatch{Rule: m.Rule, Category: m.Category, Why: m.Why, Low: m.Low}, ok
}

// Dirs lists the directories below home that hold credential files, as the
// catalogue knows them. The command line uses it to refuse planting a decoy
// there, so the list stays data in internal/secrets.
func (s SecretsCatalogue) Dirs(home string) []string { return s.r.CredentialDirs(home) }
