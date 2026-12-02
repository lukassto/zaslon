package migrate

import "fmt"

// NewerError means a file was written by a newer Zaslon than this build. The
// caller adds the version of the binary when it tells a person, because this
// package knows only formats.
type NewerError struct {
	Format string
	// File is the path of the document, empty when it has none.
	File string
	// Found is the version the document declares, Known the newest this build reads.
	Found, Known int
}

// Error implements error. The text is complete so that a log line alone is enough.
func (e *NewerError) Error() string {
	return fmt.Sprintf("%s is %s format version %d, this build reads up to version %d",
		fileName(e.File), e.Format, e.Found, e.Known)
}

// VersionError means the version of a document cannot be determined or is not
// supported for another reason than being newer.
type VersionError struct {
	Format string
	File   string
	Detail string
}

// Error implements error.
func (e *VersionError) Error() string {
	return fmt.Sprintf("%s (%s format): %s", fileName(e.File), e.Format, e.Detail)
}

// CheckKnown returns a NewerError when found is above known and nil
// otherwise. It serves the JSON formats, which carry their version in a field
// the owner decodes itself and which are never rewritten by a step.
func CheckKnown(format, file string, found, known int) error {
	if found > known {
		return &NewerError{Format: format, File: file, Found: found, Known: known}
	}
	return nil
}

func fileName(f string) string {
	if f == "" {
		return "the document"
	}
	return f
}
