package taint

import (
	"encoding/json"
	"strconv"
	"time"
)

// formatVersion is the version of the on-disk layout below. It belongs to the
// code that reads and writes it, so it is not configuration.
const formatVersion = 1

// fileV1 is the on-disk format. Unknown fields are ignored on read so that a
// newer writer can add fields without breaking an older reader.
type fileV1 struct {
	Version int      `json:"v"`
	Tainted bool     `json:"tainted"`
	Tier    Tier     `json:"tier"`
	Sources []Source `json:"sources"`
	// Last, Pinned and DecayedAt are optional: a file without them is an older
	// one and never decays.
	Last      time.Time `json:"last,omitzero"`
	Pinned    string    `json:"pinned,omitempty"`
	DecayedAt time.Time `json:"decayed_at,omitzero"`
	// Project and Blocked are optional too, see [State].
	Project string    `json:"project,omitempty"`
	Blocked time.Time `json:"blocked,omitzero"`
}

// decode validates raw state file content. Anything surprising is an error,
// because the caller turns an error into taint.
func (s *Store) decode(data []byte) (State, error) {
	lim := s.cfg.Limits
	if int64(len(data)) > lim.MaxFileSize {
		return State{}, corrupt("too_large", "limit", strconv.FormatInt(lim.MaxFileSize, 10))
	}
	var f fileV1
	if err := json.Unmarshal(data, &f); err != nil {
		return State{}, corrupt("bad_json", "detail", err.Error())
	}
	return s.check(f)
}

// check applies the rules a state file must satisfy.
func (s *Store) check(f fileV1) (State, error) {
	lim := s.cfg.Limits
	if f.Version != formatVersion {
		return State{}, corrupt("unknown_version", "version", strconv.Itoa(f.Version))
	}
	if f.Tier < TierTrusted || f.Tier > TierUntrusted || len(f.Sources) > lim.MaxSources {
		return State{}, corrupt("out_of_range")
	}
	tier, err := worstTier(f)
	if err != nil {
		return State{}, err
	}
	// A file that says "clean" but carries a tier or sources contradicts itself.
	if !f.Tainted && (tier != TierTrusted || len(f.Sources) > 0 || f.Pinned != "") || len(f.Pinned) > lim.MaxKind {
		return State{}, corrupt("inconsistent")
	}
	return State{Tainted: f.Tainted, Tier: tier, Sources: f.Sources, Last: f.Last, Pinned: f.Pinned, DecayedAt: f.DecayedAt, Project: f.Project, Blocked: f.Blocked}, nil
}

// worstTier is the highest tier of the file and its sources. A source tier out of range is corrupt.
func worstTier(f fileV1) (Tier, error) {
	tier := f.Tier
	for _, src := range f.Sources {
		if src.Tier < TierTrusted || src.Tier > TierUntrusted {
			return tier, corrupt("source_tier_range")
		}
		tier = max(tier, src.Tier)
	}
	return tier, nil
}

func (s *Store) encode(st State) ([]byte, error) {
	data, err := json.Marshal(fileV1{Version: formatVersion, Tainted: st.Tainted, Tier: st.Tier, Sources: st.Sources, Last: st.Last, Pinned: st.Pinned, DecayedAt: st.DecayedAt, Project: st.Project, Blocked: st.Blocked})
	if err != nil {
		return nil, wrap("encode", err)
	}
	return data, nil
}
