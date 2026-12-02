package app

import (
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/decode"
	"github.com/lukassto/zaslon/internal/fingerprint"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/slashpath"
)

// Names the session secret fingerprints use in the policy, the taint state
// and the audit log.
const (
	// ruleSessionSecretEgress is the rule id of an outbound call that carries a
	// value the session has read.
	ruleSessionSecretEgress = "secrets.session-secret-egress"
	// ruleFingerprintUnavailable is the rule id of the ask for a call that
	// could not be checked because the stored fingerprints cannot be read.
	ruleFingerprintUnavailable = "secrets.session-fingerprint-unavailable"
	// sourceKindSessionSecret is the taint source kind of a session that tried
	// to send a value it had read.
	sourceKindSessionSecret = "session-secret"
	// eventFingerprint is the audit event of a fingerprint hit or store.
	eventFingerprint = "fingerprint"
	// reasonEgress and reasonStored are the audit reason codes.
	reasonEgress = "session-secret-egress"
	reasonStored = "fingerprinted"
	// maxAuditIDs bounds the fingerprint ids of one audit entry.
	maxAuditIDs = 8
)

// SessionFiles is the per-session file the fingerprints live in. [taint.Store]
// satisfies it, which also makes the session cleanup remove the file.
type SessionFiles interface {
	// ReadSidecar returns the content, or nil when there is none.
	ReadSidecar(session, suffix string) ([]byte, error)
	// UpdateSidecar replaces the content with the result of fn under a lock.
	UpdateSidecar(session, suffix string, fn func(old []byte) ([]byte, error)) error
}

// Fingerprints records the secrets a session has read and finds them again in
// outbound calls. The zero value is not usable, build it with [NewFingerprints].
type Fingerprints struct {
	cfg   fingerprint.Config
	files SessionFiles
	rand  io.Reader
	dec   *decode.Decoder
}

// NewFingerprints builds the fingerprint guard from the embedded thresholds.
// rnd supplies the random key of a new session.
func NewFingerprints(files SessionFiles, rnd io.Reader) (*Fingerprints, error) {
	if files == nil || rnd == nil {
		return nil, errors.New("app: fingerprints need session files and a random source")
	}
	cfg, err := fingerprint.DefaultConfig()
	if err != nil {
		return nil, err
	}
	dec, err := decode.Default()
	if err != nil {
		return nil, err
	}
	return &Fingerprints{cfg: cfg, files: files, rand: rnd, dec: dec}, nil
}

// Suffix is the file suffix of the fingerprint file, which the taint store
// must list as a sidecar suffix.
func (f *Fingerprints) Suffix() string { return f.cfg.FileSuffix }

// outbound reports whether the call can carry a value out of the session. File
// writers count when the path is outside the project.
func (f *Fingerprints) outbound(in hook.Input, paths []string, project string) bool {
	t := f.cfg.Tools
	if slices.Contains(t.Outbound, in.ToolName) {
		return true
	}
	for _, p := range t.OutboundPrefixes {
		if strings.HasPrefix(in.ToolName, p) {
			return true
		}
	}
	if !slices.Contains(t.FileWriters, in.ToolName) {
		return false
	}
	return len(paths) == 0 || !insideDir(paths[0], project)
}

func (f *Fingerprints) readsFiles(tool string) bool {
	return slices.Contains(f.cfg.Tools.FileReaders, tool)
}

// insideDir reports whether p is dir or below it. An empty dir contains nothing.
func insideDir(p, dir string) bool { return slashpath.Inside(p, dir) }

// collectStrings appends every string inside v, values only.
func collectStrings(v any, out *[]string) {
	switch t := v.(type) {
	case string:
		*out = append(*out, t)
	case []any:
		for _, item := range t {
			collectStrings(item, out)
		}
	case map[string]any:
		for _, item := range t {
			collectStrings(item, out)
		}
	}
}
