package taint

import (
	"errors"
	"io/fs"
	"slices"
)

// Mark records that content from src entered the session. It is idempotent per
// (kind, ref): a repeat does not add an entry and only ever raises the stored
// tier. At most Config.Limits.MaxSources sources are kept, then a new source
// replaces the oldest entry of the lowest tier, but only if it ranks higher
// than that entry. The session tier never drops, whatever is evicted. A
// trusted source is ignored.
//
// A [MarkOption] adds what the mark knows besides the source.
func (s *Store) Mark(session string, src Source, opts ...MarkOption) error {
	mo := applyOptions(opts)
	if src.Kind == "" {
		return fail("need_kind")
	}
	if src.Tier == TierTrusted {
		return nil
	}
	src.Tier = min(src.Tier, TierUntrusted) // an out of range tier is the worst one
	src.Kind = truncate(src.Kind, s.cfg.Limits.MaxKind)
	src.Ref = truncate(src.Ref, s.cfg.Limits.MaxRef)

	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()

	path := s.path(session)
	st, err := s.baseState(path)
	if err != nil {
		return err
	}
	now := s.deps.Clock.Now()
	prev := st.Last
	changed := merge(&st, src, now.UTC(), s.cfg.Limits.MaxSources)
	changed = s.pin(&st, src.Kind) || changed
	changed = s.setProject(&st, mo.project) || changed
	if !changed && !prev.IsZero() && now.Sub(prev) < s.cfg.Limits.LastMarkGap {
		// Nothing changed. Refresh the modification time so that Prune keeps
		// the state of a session that is still active.
		return wrap("write", s.deps.FS.Touch(path, now))
	}
	// Every mark restarts the quiet period of the decay.
	st.Last = now.UTC()
	return s.write(path, st)
}

// pin records the first source kind that never decays and reports whether it
// changed st. The kind is kept apart from the source list because a full
// list evicts sources, and eviction must not make a taint decay.
func (s *Store) pin(st *State, kind string) bool {
	if st.Pinned != "" || !slices.Contains(s.cfg.Decay.NeverKinds, kind) {
		return false
	}
	st.Pinned = kind
	return true
}

// baseState is the state a Mark builds on: the stored one, a clean one for a
// new session, or the pessimistic one for a damaged file, so damage never lowers the tier.
func (s *Store) baseState(path string) (State, error) {
	st, err := s.read(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return State{}, nil
	case errors.Is(err, ErrCorrupt):
		return failedState(), nil
	case err != nil:
		return State{}, wrap("read", err)
	}
	return st, nil
}

// write stores st atomically.
func (s *Store) write(path string, st State) error {
	data, err := s.encode(st)
	if err != nil {
		return err
	}
	if err := s.deps.FS.ReplaceFile(s.dir, s.cfg.Files.TmpPrefix, path, data); err != nil {
		return wrap("write", err)
	}
	return nil
}

type markOptions struct{ project string }

// ProjectOf returns the project name that opts carry, or "". A fake store of a
// test reads it, the real [Store.Mark] applies it.
func ProjectOf(opts ...MarkOption) string {
	return applyOptions(opts).project
}

// MarkOption changes what [Store.Mark] records.
type MarkOption func(*markOptions)

// WithProject records the base name of the project directory of the session,
// so a person can tell sessions apart. An empty name leaves a stored one as it is.
func WithProject(name string) MarkOption {
	return func(o *markOptions) { o.project = name }
}

// setProject stores the project name on st and reports whether it changed. An
// empty name leaves the stored one.
func (s *Store) setProject(st *State, name string) bool {
	p := truncate(name, s.cfg.Limits.MaxRef)
	if p == "" || p == st.Project {
		return false
	}
	st.Project = p
	return true
}

func applyOptions(opts []MarkOption) markOptions {
	var mo markOptions
	for _, o := range opts {
		o(&mo)
	}
	return mo
}
