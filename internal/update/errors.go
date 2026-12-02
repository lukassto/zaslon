package update

import "errors"

// Sentinel errors let callers and tests branch on the class of a failure.
var (
	ErrAgentSession           = errors.New("update refused: an agent session is active")
	ErrInsecureURL            = errors.New("update refused: URL is not https")
	ErrHostNotAllowed         = errors.New("update refused: host is not allowed")
	ErrTooLarge               = errors.New("update refused: content is larger than the limit")
	ErrTooManyRedirects       = errors.New("update refused: too many redirects")
	ErrHTTPStatus             = errors.New("update failed: unexpected HTTP status")
	ErrNoRelease              = errors.New("update failed: release not found")
	ErrBadRelease             = errors.New("update failed: release data is invalid")
	ErrNoAsset                = errors.New("update failed: release asset is missing")
	ErrUnsupportedPlatform    = errors.New("update failed: platform is not built")
	ErrBadChecksums           = errors.New("update refused: checksums file is invalid")
	ErrChecksumMissing        = errors.New("update refused: no checksum for the archive")
	ErrChecksumMismatch       = errors.New("update refused: checksum mismatch")
	ErrSignatureUnavailable   = errors.New("update refused: signature verifier is unavailable")
	ErrSignatureMissing       = errors.New("update refused: release has no signature bundle")
	ErrSignatureFailed        = errors.New("update refused: signature verification failed")
	ErrAttestationUnavailable = errors.New("attestation verifier is unavailable")
	ErrAttestationFailed      = errors.New("update refused: attestation verification failed")
	ErrUnsafeArchive          = errors.New("update refused: unsafe archive")
	ErrBinaryMissing          = errors.New("update refused: archive has no binary")
	ErrVersionCheck           = errors.New("update failed: new binary does not report the expected version")
	ErrDowngrade              = errors.New("update refused: not a newer version")
	ErrUnknownVersion         = errors.New("update refused: running version is unknown")
	ErrTargetUnsafe           = errors.New("update refused: binary location is not safe")
	ErrTargetNotWritable      = errors.New("update failed: target directory is not writable")
	ErrLocked                 = errors.New("update refused: another update is running")
	ErrNotConfirmed           = errors.New("update cancelled")
	ErrNotInteractive         = errors.New("update refused: not a terminal, pass the yes flag")
	ErrUsage                  = errors.New("update: invalid arguments")
	ErrPostCheck              = errors.New("update rolled back: the new binary reports a failure the old one did not have")
)

// Error is a failure with a catalogue key. Err is the class (a sentinel above or
// the underlying cause) and the key renders the sentence people read.
type Error struct {
	Key    string
	Params []string
	Err    error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return e.Key
	}
	return e.Key + ": " + e.Err.Error()
}

// Unwrap exposes the class for errors.Is and errors.As.
func (e *Error) Unwrap() error { return e.Err }

func newErr(class error, key string, kv ...string) *Error {
	return &Error{Key: key, Params: kv, Err: class}
}
