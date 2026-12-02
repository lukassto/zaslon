package update

import (
	"context"
	"errors"
	"strings"
	"time"
)

// GHVerifier verifies the build provenance attestation of the archive with the
// GitHub CLI: `gh attestation verify <file> --repo <owner/name> ...`. gh does
// the Sigstore work (certificate chain, transparency log, signer workflow
// identity), this package only decides which file and which repository are
// checked. It only runs when gh is installed and logged in.
type GHVerifier struct {
	Finder     PathFinder
	Runner     Runner
	Command    string
	Args       []string
	AuthArgs   []string
	Repository string
	Timeout    time.Duration
	// MaxDetail bounds the gh output that goes into an error message.
	MaxDetail int
}

// NewGHVerifier builds the verifier from the config.
func NewGHVerifier(cfg Config, finder PathFinder, runner Runner) GHVerifier {
	return GHVerifier{
		Finder: finder, Runner: runner, Command: cfg.Attestation.Command, Args: cfg.Attestation.Args, AuthArgs: cfg.Attestation.AuthArgs,
		Repository: cfg.Repository, Timeout: cfg.Timeouts.Attestation, MaxDetail: int(cfg.Limits.CommandOutputBytes),
	}
}

// Verify implements Verifier. A missing or logged-out gh is
// ErrAttestationUnavailable (the error key names the reason), any other
// failure is ErrAttestationFailed.
func (g GHVerifier) Verify(ctx context.Context, file string) error {
	path, err := g.Finder.LookPath(g.Command)
	if err != nil {
		return newErr(ErrAttestationUnavailable, reasonGHMissing, "command", g.Command)
	}
	ctx, cancel := context.WithTimeout(ctx, g.Timeout)
	defer cancel()
	if _, err := g.Runner.Run(ctx, path, g.AuthArgs); err != nil {
		return newErr(ErrAttestationUnavailable, reasonGHLoggedOut, "command", g.Command)
	}
	args := make([]string, len(g.Args))
	for i, a := range g.Args {
		args[i] = expand(a, map[string]string{"file": file, "repository": g.Repository})
	}
	out, err := g.Runner.Run(ctx, path, args)
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			detail = err.Error()
		}
		return newErr(ErrAttestationFailed, "error.attestation_failed", "detail", truncate(detail, g.MaxDetail))
	}
	return nil
}

func truncate(s string, limit int) string {
	if limit > 0 && len(s) > limit {
		return s[:limit]
	}
	return s
}
