package update

import "time"

// StepKind names one step of an update that a person sees.
type StepKind string

// The steps in the order they run.
const (
	StepSignature   StepKind = "signature"
	StepDownload    StepKind = "download"
	StepChecksum    StepKind = "checksum"
	StepAttestation StepKind = "attestation"
	StepInstall     StepKind = "install"
)

// stepOrder is the order of the lines a person sees, and the order the steps
// end in: the downloads come first, then the checks, then the install.
func stepOrder() []StepKind {
	return []StepKind{StepDownload, StepSignature, StepChecksum, StepAttestation, StepInstall}
}

// StepStatus is how a step ended.
type StepStatus int

// A step that passed, one that passed with a note (the attestation that was
// not checked), and one that failed.
const (
	StepOK StepStatus = iota
	StepWarn
	StepFail
)

// Step is the end of one step. Only the fields of its kind are set.
type Step struct {
	Kind   StepKind
	Status StepStatus
	// Size and Elapsed describe the download.
	Size    int64
	Elapsed time.Duration
	// Reason is the text key that says why a check was not run.
	Reason string
	// Target is the installed binary.
	Target string
}

// Reporter hears about the progress of an update. The Updater calls it from
// the goroutine that runs the update.
type Reporter interface {
	// Progress reports the bytes of the archive downloaded so far. total is 0
	// when the size is not known.
	Progress(done, total int64)
	// Step reports that a step ended.
	Step(Step)
}
