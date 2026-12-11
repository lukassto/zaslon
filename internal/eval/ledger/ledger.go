package ledger

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Kind says what an entry records.
type Kind string

// The entry kinds.
const (
	KindInit   Kind = "init"
	KindImport Kind = "import"
	KindSealed Kind = "sealed"
	KindFreeze Kind = "freeze"
	KindRun    Kind = "run"
	KindVoid   Kind = "void"
)

// genesis is the Prev of the first entry.
const genesis = "genesis"

// Errors a caller can tell apart.
var (
	// ErrMissing means the ledger file does not exist.
	ErrMissing = errors.New("ledger not found: run the harness with -init-ledger on a new machine")
	// ErrCorrupt means the file is damaged or was edited.
	ErrCorrupt = errors.New("ledger is damaged")
	// ErrExists means -init-ledger would overwrite a ledger.
	ErrExists = errors.New("ledger already exists")
)

// Entry is one line of the ledger. Which fields are set depends on Kind; the
// others stay empty and are left out of the file.
type Entry struct {
	Seq  int    `json:"seq"`
	Kind Kind   `json:"kind"`
	Time string `json:"time"`
	Prev string `json:"prev"`

	Corpus    string `json:"corpus,omitempty"`
	CorpusSHA string `json:"corpus_sha256,omitempty"`
	Commit    string `json:"commit,omitempty"`

	// Guards are the guard keys of a run or a freeze, see [GuardKey].
	Guards      []string `json:"guards,omitempty"`
	ImageDigest string   `json:"image_digest,omitempty"`
	// Runs is the evaluation count of an imported counter entry.
	Runs int `json:"runs,omitempty"`

	// CaseHashes is the manifest of a sealed corpus.
	CaseHashes []string       `json:"case_hashes,omitempty"`
	Rounds     int            `json:"validation_rounds,omitempty"`
	Defects    map[string]int `json:"defects,omitempty"`

	// Replaces lists the void entries a restricted run replaces.
	Replaces []int `json:"replaces,omitempty"`
	// RunSeq and Guard name the run and the guard a void entry is about.
	RunSeq int    `json:"run,omitempty"`
	Guard  string `json:"guard,omitempty"`
	Reason string `json:"reason,omitempty"`
	Notes  string `json:"notes,omitempty"`

	Hash string `json:"hash"`
}

// GuardKey names a guard in a profile. The default profile is the bare id.
func GuardKey(id, profile string) string {
	if profile == "" || profile == "default" {
		return id
	}
	return id + "@" + profile
}

// seal computes the hash of an entry over every field but Hash.
func seal(e Entry) string {
	e.Hash = ""
	data, err := json.Marshal(e)
	if err != nil {
		return "" // unreachable: the struct holds plain values.
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Store is the file the ledger lives in.
type Store struct {
	Path   string
	Read   func(path string) ([]byte, error)
	Exists func(path string) bool
	// Append adds data to the end of the file and creates it, with its
	// directory, when missing.
	Append func(path string, data []byte) error
}

// Ledger is a verified ledger held in memory.
type Ledger struct {
	store   Store
	clock   func() time.Time
	entries []Entry
}

// Open reads and verifies the ledger. A missing file is [ErrMissing].
func Open(s Store, clock func() time.Time) (*Ledger, error) {
	if !s.Exists(s.Path) {
		return nil, ErrMissing
	}
	data, err := s.Read(s.Path)
	if err != nil {
		return nil, fmt.Errorf("reading ledger: %w", err)
	}
	entries, err := Verify(data)
	if err != nil {
		return nil, err
	}
	return &Ledger{store: s, clock: clock, entries: entries}, nil
}

// Init creates the ledger with its init entry followed by the imports, which
// are appended with fresh sequence numbers and hashes.
func Init(s Store, clock func() time.Time, imports []Entry) (*Ledger, error) {
	if s.Exists(s.Path) {
		return nil, ErrExists
	}
	l := &Ledger{store: s, clock: clock}
	if _, err := l.Append(Entry{Kind: KindInit, Notes: "the ledger records its own creation"}); err != nil {
		return nil, err
	}
	for _, e := range imports {
		e.Kind = KindImport
		if _, err := l.Append(e); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// Append chains an entry to the end of the ledger and writes it.
func (l *Ledger) Append(e Entry) (Entry, error) {
	e.Seq = len(l.entries) + 1
	e.Time = l.clock().UTC().Format(time.RFC3339)
	e.Prev = l.Head()
	e.Hash = seal(e)
	line, err := json.Marshal(e)
	if err != nil {
		return Entry{}, fmt.Errorf("encoding ledger entry: %w", err)
	}
	if err := l.store.Append(l.store.Path, append(line, '\n')); err != nil {
		return Entry{}, fmt.Errorf("writing ledger: %w", err)
	}
	l.entries = append(l.entries, e)
	return e, nil
}

// Entries returns a copy of the verified entries.
func (l *Ledger) Entries() []Entry { return append([]Entry(nil), l.entries...) }

// Head is the hash of the last entry, the value the evidence page prints.
func (l *Ledger) Head() string {
	if len(l.entries) == 0 {
		return genesis
	}
	return l.entries[len(l.entries)-1].Hash
}

// Verify parses a ledger file and checks the chain: consecutive numbers, a
// leading init entry, every Prev equal to the hash before it and every hash
// equal to the recomputed one. Any edit, deletion or reordering of an entry
// breaks it.
func Verify(data []byte) ([]Entry, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: empty file", ErrCorrupt)
	}
	if data[len(data)-1] != '\n' {
		return nil, fmt.Errorf("%w: last line is cut off", ErrCorrupt)
	}
	var out []Entry
	prev := genesis
	for i, line := range bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
		var e Entry
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&e); err != nil {
			return nil, fmt.Errorf("%w: line %d is not an entry", ErrCorrupt, i+1)
		}
		if err := checkLink(e, i+1, prev); err != nil {
			return nil, err
		}
		prev = e.Hash
		out = append(out, e)
	}
	if out[0].Kind != KindInit {
		return nil, fmt.Errorf("%w: the first entry is not init", ErrCorrupt)
	}
	return out, nil
}

func checkLink(e Entry, want int, prev string) error {
	switch {
	case e.Seq != want:
		return fmt.Errorf("%w: entry %d has number %d", ErrCorrupt, want, e.Seq)
	case e.Prev != prev:
		return fmt.Errorf("%w: entry %d does not follow entry %d", ErrCorrupt, want, want-1)
	case e.Hash != seal(e):
		return fmt.Errorf("%w: entry %d was changed", ErrCorrupt, want)
	}
	return nil
}
