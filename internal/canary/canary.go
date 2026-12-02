package canary

import "time"

// Canary is the public face of a registered decoy. It holds no secret value:
// Hash is a short digest of the anchors and is safe for logs and audit entries.
type Canary struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Path      string    `json:"path"`
	Hash      string    `json:"hash"`
	CreatedAt time.Time `json:"created_at"`
}

// Spec asks for a new decoy.
type Spec struct {
	// Kind is one of [Formats.KindNames].
	Kind string
	// Dir is the absolute directory the person chose for the decoy.
	Dir string
	// Name overrides the default file name of the kind. Empty uses the default.
	Name string
}

// FileOutcome tells what [Store.Remove] did with the decoy file.
type FileOutcome string

// Outcomes of removing a decoy file.
const (
	// FileRemoved means the file was unchanged and is gone.
	FileRemoved FileOutcome = "removed"
	// FileMissing means the file was already gone.
	FileMissing FileOutcome = "missing"
	// FileChanged means the file differs from what was planted, or is not a
	// regular file, and was left alone.
	FileChanged FileOutcome = "changed"
)

// Removal is the result of [Store.Remove].
type Removal struct {
	Canary Canary
	File   FileOutcome
}
