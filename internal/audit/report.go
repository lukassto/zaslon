package audit

// Report is the result of [Verify].
type Report struct {
	// OK is true when every complete line is a valid entry and the chain is unbroken.
	OK bool
	// Entries counts the valid entries that were walked.
	Entries int
	// BadLine is the 1-based number of the first broken line, 0 when OK.
	BadLine int
	// Problem says what is wrong with BadLine, empty when OK.
	Problem string
	// Truncated flags a final line without newline, the trace of a crash or a
	// cut. It does not fail the check, but a caller should look at it.
	Truncated bool
	// StartsChain is true when the first entry has [Genesis] as prev. A file
	// that follows a rotation starts with the last hash of the previous file
	// instead, see FirstPrev.
	StartsChain bool
	// FirstPrev is the prev of the first entry, to compare with LastHash of the older file.
	FirstPrev string
	// Files is how many files the walk read: the live log and the rotated
	// files before it.
	Files int
	// BadFile is the file of BadLine when more than one file was read.
	BadFile string
	// LastHash is the hash of the last valid entry. Keep a copy elsewhere to
	// detect truncation of the tail later.
	LastHash string
}

func broken(r Report, line int, problem string) Report {
	r.OK = false
	r.BadLine = line
	r.Problem = problem
	return r
}
