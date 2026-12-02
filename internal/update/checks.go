package update

import (
	"context"
	"errors"
)

// Text keys of the reasons why the GitHub attestation was not checked.
const (
	reasonGHMissing   = "reason.gh_missing"
	reasonGHLoggedOut = "reason.gh_logged_out"
	reasonSkipped     = "reason.skipped"
)

// Attestation outcomes. The signature and the checksum are never skipped, so
// only the attestation has more than one outcome.
const (
	attestationVerified    = "verified"
	attestationSkipped     = "skipped"
	attestationUnavailable = "unavailable"
)

// Checks reports which of the three checks passed. The cosign signature of
// checksums.txt and the SHA-256 of the archive are always true on success.
type Checks struct {
	Signature bool
	Checksum  bool
	// Attestation is "verified", "skipped" or "unavailable".
	Attestation string
	// Reason is the text key that says why the attestation was not checked.
	Reason string
}

// attest runs the attestation check on the archive. gh missing or logged out
// is reported in the result and does not fail, because the signature already
// carries the chain. A gh that runs and rejects the archive fails.
func (u Updater) attest(ctx context.Context, file string, skip bool) (state, reason string, err error) {
	if skip {
		return attestationSkipped, reasonSkipped, nil
	}
	err = u.Verifier.Verify(ctx, file)
	var e *Error
	switch {
	case err == nil:
		return attestationVerified, "", nil
	case errors.Is(err, ErrAttestationUnavailable) && errors.As(err, &e):
		return attestationUnavailable, e.Key, nil
	}
	return "", "", err
}
