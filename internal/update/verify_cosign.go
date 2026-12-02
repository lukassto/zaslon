package update

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// cosignVersionRe reads the major version from `cosign version`.
var cosignVersionRe = regexp.MustCompile(`(?m)^GitVersion:\s*v?(\d+)\.`)

// CosignVerifier verifies the keyless cosign signature of checksums.txt:
// `cosign verify-blob <file> --bundle <bundle> --certificate-identity ...
// --certificate-oidc-issuer ...`. cosign does the Sigstore work, this package
// only decides which file, bundle, identity and issuer are checked. The
// identity is the release workflow of the configured repository on main, built
// from the same repository value as the gh check.
type CosignVerifier struct {
	Finder     PathFinder
	Runner     Runner
	Cfg        Signature
	Repository string
	Timeout    time.Duration
	// MaxDetail bounds the cosign output that goes into an error message.
	MaxDetail int
}

// NewCosignVerifier builds the verifier from the config.
func NewCosignVerifier(cfg Config, finder PathFinder, runner Runner) CosignVerifier {
	return CosignVerifier{
		Finder: finder, Runner: runner, Cfg: cfg.Signature, Repository: cfg.Repository,
		Timeout: cfg.Timeouts.Signature, MaxDetail: int(cfg.Limits.CommandOutputBytes),
	}
}

// VerifySignature implements SignatureVerifier. A missing or too old cosign is
// ErrSignatureUnavailable, a rejected signature ErrSignatureFailed.
func (c CosignVerifier) VerifySignature(ctx context.Context, file, bundle string) error {
	path, err := c.Finder.LookPath(c.Cfg.Command)
	if err != nil {
		return newErr(ErrSignatureUnavailable, "error.signature_unavailable", "command", c.Cfg.Command, "min", strconv.Itoa(c.Cfg.MinMajor))
	}
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	out, err := c.Runner.Run(ctx, path, c.Cfg.VersionArgs)
	if err != nil || !c.versionOK(out) {
		return newErr(ErrSignatureUnavailable, "error.signature_old", "command", c.Cfg.Command, "min", strconv.Itoa(c.Cfg.MinMajor))
	}
	params := map[string]string{
		"file": file, "bundle": bundle,
		"identity": expand(c.Cfg.Identity, map[string]string{"repository": c.Repository}), "issuer": c.Cfg.Issuer,
	}
	args := make([]string, len(c.Cfg.Args))
	for i, a := range c.Cfg.Args {
		args[i] = expand(a, params)
	}
	out, err = c.Runner.Run(ctx, path, args)
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			detail = err.Error()
		}
		return newErr(ErrSignatureFailed, "error.signature_failed", "detail", truncate(detail, c.MaxDetail))
	}
	return nil
}

func (c CosignVerifier) versionOK(out []byte) bool {
	m := cosignVersionRe.FindSubmatch(out)
	if m == nil {
		return false
	}
	major, err := strconv.Atoi(string(m[1]))
	return err == nil && major >= c.Cfg.MinMajor
}
