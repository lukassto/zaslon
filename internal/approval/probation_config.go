package approval

import (
	"fmt"
	"slices"
	"strings"
)

// Severities of a drift signal.
const (
	SeverityHard = "hard"
	SeveritySoft = "soft"
)

// Classes of approval a signal applies to. A future kind of approval adds a class here
// and in the data, and nothing else of the probation changes.
const (
	ClassTyped   = "typed"
	ClassLearned = "learned"
	ClassDir     = "dir"
	ClassSession = "session"
)

// Drift signals, see [ProbationCfg.Signals].
const (
	SignalOutsideProject   = "outside_project"
	SignalNewRemote        = "new_remote"
	SignalEarlierUntrusted = "earlier_untrusted"
	SignalOtherAgent       = "other_agent"
	SignalNewHost          = "new_host"
	SignalLargerBlast      = "larger_blast"
	SignalTightShape       = "tight_shape"
)

// KnownSignals are the signals the code can detect, in the order they are checked.
func KnownSignals() []string {
	return []string{
		SignalOutsideProject, SignalNewRemote, SignalEarlierUntrusted,
		SignalOtherAgent, SignalNewHost, SignalLargerBlast, SignalTightShape,
	}
}

// ProbationCfg bounds the probation of approvals.
type ProbationCfg struct {
	FileName          string               `yaml:"file_name"`
	Days              int                  `yaml:"days"`
	Calls             int                  `yaml:"calls"`
	MaxBytes          int                  `yaml:"max_bytes"`
	TightShapePercent int                  `yaml:"tight_shape_percent"`
	Signals           map[string]SignalCfg `yaml:"signals"`
}

// SignalCfg says how serious a signal is and which approvals it watches.
type SignalCfg struct {
	Severity string   `yaml:"severity"`
	Classes  []string `yaml:"classes"`
}

func (p ProbationCfg) validate() string {
	switch {
	case p.FileName == "" || strings.ContainsAny(p.FileName, `/\`):
		return "probation.file_name must be a plain name"
	case p.Days < 1 || p.Calls < 1 || p.MaxBytes < 1024:
		return "probation needs positive days and calls and max_bytes of at least 1024"
	case p.TightShapePercent < 1 || p.TightShapePercent > 100:
		return "probation.tight_shape_percent must be 1 to 100"
	}
	return p.validateSignals()
}

func (p ProbationCfg) validateSignals() string {
	for _, name := range KnownSignals() {
		if _, ok := p.Signals[name]; !ok {
			return "probation.signals needs an entry for " + name
		}
	}
	for name, s := range p.Signals {
		if !slices.Contains(KnownSignals(), name) {
			return fmt.Sprintf("probation.signals has the unknown signal %q", name)
		}
		if bad := s.validate(); bad != "" {
			return "probation.signals." + name + ": " + bad
		}
	}
	return ""
}

func (s SignalCfg) validate() string {
	if s.Severity != SeverityHard && s.Severity != SeveritySoft {
		return "severity must be hard or soft"
	}
	if len(s.Classes) == 0 {
		return "needs classes"
	}
	for _, c := range s.Classes {
		if !slices.Contains([]string{ClassTyped, ClassLearned, ClassDir, ClassSession}, c) {
			return fmt.Sprintf("unknown class %q", c)
		}
	}
	return ""
}

// Class names the kind of an approval for the signals: typed, learned, dir or session.
func (a Approval) Class() string {
	switch {
	case a.Kind == KindRelease && a.Release != nil && a.Release.Session != "":
		return ClassSession
	case a.Kind == KindRelease:
		return ClassDir
	case a.Kind == KindLearned:
		return ClassLearned
	}
	return ClassTyped
}
