package update

import (
	"context"
	"io"
	"io/fs"
	"net/http"
	"time"
)

// HTTPClient is the part of *http.Client the package uses. The client must not
// follow redirects itself: NewHTTPClient builds one that does not, and the
// fetcher follows them under its own rules. A client that does follow is still
// safe, because the final URL is checked again.
type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// Clock tells the time. Only the lock and the check result use it.
type Clock interface {
	Now() time.Time
}

// Runner runs an external program and returns its combined output. The
// context carries the timeout. Implementations must bound the kept output.
type Runner interface {
	Run(ctx context.Context, path string, args []string) ([]byte, error)
}

// PathFinder resolves a command name to an absolute path, like exec.LookPath.
type PathFinder interface {
	LookPath(name string) (string, error)
}

// File is a readable file. Zip needs random access.
type File interface {
	io.Reader
	io.ReaderAt
	io.Closer
}

// FS is the file system the installer needs. Create must fail when the file
// exists (O_EXCL), which the lock and the private stage directory rely on.
type FS interface {
	MkdirTemp(dir, pattern string) (string, error)
	Create(name string, perm fs.FileMode) (io.WriteCloser, error)
	Open(name string) (File, error)
	Stat(name string) (fs.FileInfo, error)
	Rename(oldPath, newPath string) error
	Remove(name string) error
	RemoveAll(name string) error
	Chmod(name string, mode fs.FileMode) error
	EvalSymlinks(name string) (string, error)
}

// BinaryValidator decides whether a binary may be replaced.
type BinaryValidator interface {
	Validate(path, projectDir string) error
}

// Prompter asks the person. Interactive reports whether a person can answer.
// Confirm takes the answer of an empty line (Enter) from defaultYes.
type Prompter interface {
	Interactive() bool
	Confirm(question string, defaultYes bool) (bool, error)
}

// SignatureVerifier checks the cosign signature of checksums.txt against its
// bundle. It returns an error that matches ErrSignatureUnavailable when it
// cannot run and ErrSignatureFailed when the signature is wrong.
type SignatureVerifier interface {
	VerifySignature(ctx context.Context, file, bundle string) error
}

// Verifier checks the build provenance of the archive, see doc.go. It returns
// an error that matches ErrAttestationUnavailable when it cannot run (gh is
// missing or not logged in), which is reported but not fatal, and
// ErrAttestationFailed when the attestation is wrong or missing.
type Verifier interface {
	Verify(ctx context.Context, file string) error
}

// Downloader fetches one URL into w and fails with ErrTooLarge above limit bytes.
type Downloader interface {
	Download(ctx context.Context, rawURL string, w io.Writer, limit int64) error
}

// ReleaseSource looks up releases.
type ReleaseSource interface {
	Latest(ctx context.Context) (Release, error)
	ByVersion(ctx context.Context, v Version) (Release, error)
}
