package ledger

import (
	"errors"
	"fmt"
	"slices"
)

// Refusals of [Admit] and [CheckOverlap].
var (
	ErrOverlap   = errors.New("run refused: the corpus matches a sealed corpus")
	ErrChanged   = errors.New("run refused: the corpus differs from the one that was sealed")
	ErrNotFrozen = errors.New("run refused: the sealed corpus has no freeze entry")
	ErrGuardSet  = errors.New("run refused: the guard set differs from the frozen one")
	ErrNotVoid   = errors.New("run refused: only a guard whose result is void may be run again, and only once")
	ErrRerun     = errors.New("run refused: a sealed corpus has no rerun")
	ErrRepeat    = errors.New("run refused: this corpus file was already evaluated at this commit")
)

// Request describes one invocation of the harness.
type Request struct {
	Corpus string
	SHA    string
	// HeldOut is the role of the corpus in the configuration.
	HeldOut bool
	Commit  string
	// Requested are the guard keys named with -guards, empty for all.
	Requested []string
	// All are the guard keys the invocation runs.
	All   []string
	Rerun bool
}

// Admission is what the ledger allows for a request.
type Admission struct {
	// Entry is true when the run is recorded: held-out and sealed corpora.
	Entry bool
	// Scored lists the guard keys whose result becomes the scored one. Every
	// other guard of the run is labelled development.
	Scored []string
	// Replaces are the void entries the run replaces.
	Replaces []int
	// Evaluations and AtCommit count earlier evaluations of the corpus file.
	Evaluations, AtCommit int
}

func lastOf(entries []Entry, kind Kind, corpus string) (Entry, bool) {
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].Kind == kind && entries[i].Corpus == corpus {
			return entries[i], true
		}
	}
	return Entry{}, false
}

// IsSealed says whether a corpus name has a sealed entry.
func IsSealed(entries []Entry, corpus string) bool {
	_, ok := lastOf(entries, KindSealed, corpus)
	return ok
}

// CheckOverlap refuses a corpus that is, or mostly is, a sealed corpus under
// another name. The share is that of the run corpus's case hashes found in a
// manifest.
func CheckOverlap(entries []Entry, corpus, sha string, hashes []string, threshold float64) error {
	for _, e := range entries {
		if e.Kind != KindSealed || e.Corpus == corpus {
			continue
		}
		if e.CorpusSHA == sha {
			return fmt.Errorf("%w %s (same file digest)", ErrOverlap, e.Corpus)
		}
		if s := Share(e.CaseHashes, hashes); s >= threshold {
			return fmt.Errorf("%w %s (%.0f%% of the case hashes, limit %.0f%%)", ErrOverlap, e.Corpus, s*100, threshold*100)
		}
	}
	return nil
}

// Admit decides whether a run may start and which of its guards will be
// scored. It does not write anything.
func Admit(entries []Entry, r Request) (Admission, error) {
	sealed, isSealed := lastOf(entries, KindSealed, r.Corpus)
	if !isSealed && !r.HeldOut {
		return Admission{}, nil
	}
	a := Admission{Entry: true}
	a.Evaluations, a.AtCommit = count(entries, r)
	if !isSealed {
		if a.AtCommit > 0 && !r.Rerun {
			return a, fmt.Errorf("%w (%s)", ErrRepeat, r.Commit)
		}
		if !r.Rerun {
			a.Scored = r.All
		}
		return a, nil
	}
	return admitSealed(entries, sealed, r, a)
}

func admitSealed(entries []Entry, sealed Entry, r Request, a Admission) (Admission, error) {
	switch {
	case sealed.CorpusSHA != r.SHA:
		return a, ErrChanged
	case r.Rerun:
		return a, ErrRerun
	}
	freeze, ok := lastOf(entries, KindFreeze, r.Corpus)
	if !ok {
		return a, ErrNotFrozen
	}
	if len(r.Requested) == 0 {
		return admitFull(entries, freeze, r, a)
	}
	return admitReplacement(entries, freeze, r, a)
}

// admitFull admits the one invocation that runs the frozen guard set. A guard
// that no run listed yet is scored; every other one is development data.
func admitFull(entries []Entry, freeze Entry, r Request, a Admission) (Admission, error) {
	if !sameSet(r.All, freeze.Guards) {
		return a, fmt.Errorf("%w: frozen %v, configured %v", ErrGuardSet, freeze.Guards, r.All)
	}
	for _, k := range r.All {
		if _, done := firstRun(entries, r.Corpus, k); !done {
			a.Scored = append(a.Scored, k)
		}
	}
	return a, nil
}

// admitReplacement admits a run restricted to guards whose result is void.
func admitReplacement(entries []Entry, freeze Entry, r Request, a Admission) (Admission, error) {
	for _, k := range r.Requested {
		v, ok := replaceable(entries, r.Corpus, k)
		if !ok || !slices.Contains(freeze.Guards, k) {
			return a, fmt.Errorf("%w: %s", ErrNotVoid, k)
		}
		a.Replaces = append(a.Replaces, v)
		a.Scored = append(a.Scored, k)
	}
	return a, nil
}

func sameSet(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// count returns how often the corpus file was evaluated before, imports and
// runs together, and how often at the commit of this run.
func count(entries []Entry, r Request) (total, atCommit int) {
	for _, e := range entries {
		if e.CorpusSHA != r.SHA || (e.Kind != KindRun && e.Kind != KindImport) {
			continue
		}
		n := max(e.Runs, 1)
		total += n
		if e.Commit == r.Commit {
			atCommit += n
		}
	}
	return total, atCommit
}

// isVoid says whether the guard was void in the run.
func isVoid(entries []Entry, run int, key string) (Entry, bool) {
	for _, e := range entries {
		if e.Kind == KindVoid && e.RunSeq == run && e.Guard == key {
			return e, true
		}
	}
	return Entry{}, false
}

// firstRun is the first run entry of the corpus that lists the guard, void or
// not. A guard that has one is no longer new: only a replacement can score it
// again.
func firstRun(entries []Entry, corpus, key string) (Entry, bool) {
	for _, e := range entries {
		if e.Kind == KindRun && e.Corpus == corpus && slices.Contains(e.Guards, key) {
			return e, true
		}
	}
	return Entry{}, false
}

// Scored returns the first run entry of the corpus that lists the guard and
// was not void for it. Only its numbers are rendered as held-out numbers.
func Scored(entries []Entry, corpus, key string) (Entry, bool) {
	for _, e := range entries {
		if e.Kind != KindRun || e.Corpus != corpus || !slices.Contains(e.Guards, key) {
			continue
		}
		if _, void := isVoid(entries, e.Seq, key); !void {
			return e, true
		}
	}
	return Entry{}, false
}

// replaceable finds the void entry of a guard that no run has replaced yet.
// A guard may be replaced once, so a void result of a replacement run stays.
func replaceable(entries []Entry, corpus, key string) (int, bool) {
	for _, v := range entries {
		if v.Kind != KindVoid || v.Guard != key || !runIsOf(entries, v.RunSeq, corpus) {
			continue
		}
		// A void in a run that already replaced something is final.
		if !replaced(entries, v.Seq) && len(entries[v.RunSeq-1].Replaces) == 0 {
			return v.Seq, true
		}
	}
	return 0, false
}

func runIsOf(entries []Entry, seq int, corpus string) bool {
	return seq >= 1 && seq <= len(entries) && entries[seq-1].Kind == KindRun && entries[seq-1].Corpus == corpus
}

func replaced(entries []Entry, void int) bool {
	for _, e := range entries {
		if e.Kind == KindRun && slices.Contains(e.Replaces, void) {
			return true
		}
	}
	return false
}
