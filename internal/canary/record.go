package canary

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const recordVersion = 1

// record is the on-disk form of a canary. Anchors are the only secret-derived
// content: the random part of each value, enough to find the value again but
// not to rebuild the decoy file.
type record struct {
	Version   int       `json:"v"`
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Path      string    `json:"path"`
	Hash      string    `json:"hash"`
	CreatedAt time.Time `json:"created_at"`
	FileSum   string    `json:"file_sum"`
	Ignored   bool      `json:"ignored"`
	Anchors   []string  `json:"anchors"`
}

func (r record) canary() Canary {
	return Canary{ID: r.ID, Kind: r.Kind, Path: r.Path, Hash: r.Hash, CreatedAt: r.CreatedAt}
}

func encodeRecord(r record) ([]byte, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("encode record: %w", err)
	}
	return data, nil
}

// decodeRecord parses and validates one record. The file is attacker writable
// in the worst case, so everything is checked: no unknown fields, no trailing
// data, shapes, bounds, and the hash must match the anchors.
func decodeRecord(data []byte, cfg Config) (record, error) {
	var r record
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return record{}, fmt.Errorf("decode record: %w", err)
	}
	if dec.More() {
		return record{}, errors.New("trailing data")
	}
	if err := r.validate(cfg); err != nil {
		return record{}, err
	}
	return r, nil
}

func (r record) validate(cfg Config) error {
	switch {
	case r.Version != recordVersion:
		return errors.New("unknown version")
	case !cfg.validID(r.ID):
		return errors.New("bad id")
	case !validName(r.Kind) || !isAbsClean(r.Path) || r.CreatedAt.IsZero():
		return errors.New("bad kind, path or time")
	case !isHex(r.FileSum) || len(r.FileSum) != fileSumLength:
		return errors.New("bad file sum")
	}
	return r.validateAnchors(cfg)
}

func (r record) validateAnchors(cfg Config) error {
	maxAnchors := cfg.Limits.MaxAnchorsPerValue * cfg.Limits.MaxValuesPerKind
	if len(r.Anchors) == 0 || len(r.Anchors) > maxAnchors {
		return errors.New("anchor count out of range")
	}
	for _, a := range r.Anchors {
		if len(a) < cfg.Match.MinNeedleLength || len(a) > maxValueLength ||
			!isPrintableASCII(a) || strings.ContainsAny(a, cfg.Match.StripChars) {
			return errors.New("bad anchor")
		}
	}
	if r.Hash != refHash(r.Anchors, cfg.Hash.Length) {
		return errors.New("hash does not match anchors")
	}
	return nil
}
