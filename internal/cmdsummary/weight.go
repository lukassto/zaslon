package cmdsummary

import (
	"slices"
	"strings"
)

// Weight says how much attention a segment deserves.
type Weight int

// The weights, lowest first.
const (
	// Routine steps (cd, git add, ls, output plumbing) may be cut first.
	Routine Weight = iota
	// Notable steps write a file, reach a host or run a script.
	Notable
	// Danger steps delete, rewrite history, write to sensitive paths, upload,
	// pipe into a shell, skip a check or run as another user. They are never cut.
	Danger
)

// String names the weight as routine, notable or danger.
func (w Weight) String() string {
	switch w {
	case Routine:
		return "routine"
	case Notable:
		return "notable"
	case Danger:
		return "danger"
	}
	return "routine"
}

// Segment is one part of a summary with its weight.
type Segment struct {
	Text   string
	Weight Weight
}

// weightOf ranks an ordinary command with the table of summary.yml: an
// elevated command, one that switches a check off and one that uploads are
// always dangerous.
func (r *run) weightOf(cl *call) Weight {
	if len(cl.bypass)+len(cl.env) > 0 || cl.sudo != "" || (r.isNetwork(cl.prog) && r.hasUpload(cl.p.flags)) {
		return Danger
	}
	rank := r.d.Rank[cl.prog]
	if v, ok := r.d.Rank[cl.key]; ok {
		rank = v
	}
	return r.rankWeight(rank)
}

func (r *run) rankWeight(rank int) Weight {
	switch {
	case rank >= r.d.Weights.Danger:
		return Danger
	case rank >= r.d.Weights.Notable:
		return Notable
	}
	return Routine
}

func (r *run) isNetwork(prog string) bool { return slices.Contains(r.d.NetworkPrograms, prog) }

func (r *run) hasUpload(flags []string) bool {
	for _, f := range flags {
		name, _, _ := strings.Cut(f, "=")
		if slices.Contains(r.d.UploadFlags, name) {
			return true
		}
	}
	return false
}

// pathWeight is the weight of a step that writes (or reads) a file: a file
// of the sensitive list is dangerous to write and notable to read.
func (r *run) pathWeight(path string, write bool) Weight {
	sensitive := r.sensitive(path)
	switch {
	case sensitive && write:
		return Danger
	case sensitive || write:
		return Notable
	}
	return Routine
}

func (r *run) sensitive(path string) bool {
	return slices.ContainsFunc(r.d.SensitivePaths, func(part string) bool { return strings.Contains(path, part) })
}

// listWeight is the highest weight of the paths.
func (r *run) listWeight(paths []string, write bool) Weight {
	w := Routine
	for _, p := range paths {
		w = max(w, r.pathWeight(p, write))
	}
	return w
}
