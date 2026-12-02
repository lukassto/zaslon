package update

import (
	"io"
	"strings"
)

// Extractor copies the one binary out of an archive into dst. It never writes
// anything else, never creates paths from entry names and fails on the first
// unsafe entry anywhere in the archive, even after the binary was found.
type Extractor interface {
	Extract(dst io.Writer, src io.ReaderAt, size int64) error
}

// ExtractLimits bound what an archive may cost.
type ExtractLimits struct {
	// BinaryBytes caps the extracted binary and the total of decompressed
	// bytes read, which stops decompression bombs.
	BinaryBytes int64
	// Entries caps the number of archive entries.
	Entries int
}

// NewExtractor returns the extractor for a format ("tar.gz" or "zip") that
// looks for binaryName.
func NewExtractor(format, binaryName string, lim ExtractLimits) (Extractor, error) {
	switch format {
	case formatTarGz:
		return tarGzExtractor{name: binaryName, lim: lim}, nil
	case formatZip:
		return zipExtractor{name: binaryName, lim: lim}, nil
	}
	return nil, newErr(ErrUnsafeArchive, "error.unsafe_archive", "detail", "unknown archive format")
}

// cleanEntryName validates an archive entry name and returns it without a
// trailing slash. It rejects every shape a path traversal needs: absolute
// paths, drive letters and streams (":"), backslashes, NUL, and "." or ".."
// segments.
func cleanEntryName(name string) (string, bool) {
	if name == "" || strings.ContainsAny(name, "\\\x00:") || strings.HasPrefix(name, "/") {
		return "", false
	}
	name = strings.TrimSuffix(name, "/")
	for _, seg := range strings.Split(name, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", false
		}
	}
	return name, true
}

func unsafeArchive(detail string) error {
	return newErr(ErrUnsafeArchive, "error.unsafe_archive", "detail", detail)
}

// capReader fails with ErrTooLarge once more than left bytes were read.
type capReader struct {
	r    io.Reader
	left int64
}

func (c *capReader) Read(p []byte) (int, error) {
	if c.left <= 0 {
		return 0, newErr(ErrTooLarge, "error.archive_too_large")
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	return n, err //nolint:wrapcheck // Pass-through reader, the error is the underlying one.
}

// copyBinary writes the entry to dst with a hard cap, independent of the size
// the archive header claims.
func copyBinary(dst io.Writer, src io.Reader, limit int64) error {
	n, err := io.Copy(dst, io.LimitReader(src, limit+1))
	if err != nil {
		return unsafeArchiveErr(err)
	}
	if n > limit {
		return newErr(ErrTooLarge, "error.archive_too_large")
	}
	return nil
}

func unsafeArchiveErr(err error) error {
	if e, ok := err.(*Error); ok { //nolint:errorlint // Only a direct *Error from capReader is meant, a wrapped one is a different failure.
		return e
	}
	return newErr(ErrUnsafeArchive, "error.unsafe_archive", "detail", "archive cannot be read")
}
