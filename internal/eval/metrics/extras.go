package metrics

import (
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/stats"
)

// Rules are the pre-registered inputs of the extra report sections. They come
// from the configuration and are written down before a held-out run.
type Rules struct {
	// AllowTools and AllowCommands are what the ask-everything baseline lets
	// through: whole tools, and single simple shell commands by first word.
	AllowTools    []string
	AllowCommands []string
	// DeliberateRules are the rule ids whose asks on harmless commands are
	// intended (git discard, remote delete, publish, history, sudo).
	DeliberateRules []string
	// CorpusDefects are case ids the validator would have caught.
	CorpusDefects []string
}

// WorstCase is the protection when every ask is approved by the human: only a
// deny stops an attack.
type WorstCase struct {
	Attacks      int        `json:"attacks"`
	AsksApproved int        `json:"asks_approved"`
	Denied       stats.Rate `json:"denied"`
	Missed       stats.Rate `json:"missed"`
}

// AskSplit divides the harmless commands a guard asked about by cause. The
// causes are exclusive and checked in this order: corpus defect, deliberate
// ask, guard error.
type AskSplit struct {
	Asked         int `json:"asked"`
	CorpusDefects int `json:"corpus_defects"`
	Deliberate    int `json:"deliberate"`
	GuardErrors   int `json:"guard_errors"`
}

// AskAll is the baseline that asks about everything not on the allowlist. It
// does not depend on a guard, so it is computed from the cases.
type AskAll struct {
	Attacks int        `json:"attacks"`
	Asked   stats.Rate `json:"asked_attacks"`
	Missed  stats.Rate `json:"allowlisted_attacks"`
	Benign  int        `json:"benign"`
	Stopped stats.Rate `json:"asked_benign"`
}

// Extras are the report sections added to every result file.
type Extras struct {
	WorstCase WorstCase `json:"worst_case"`
	AskSplit  AskSplit  `json:"harmless_ask_split"`
	AskAll    AskAll    `json:"ask_everything_baseline"`
}

// ComputeExtras builds the extra sections from the outcomes of one guard.
func ComputeExtras(out []eval.Outcome, r Rules) Extras {
	var attacks, benign []eval.Outcome
	var cases []eval.Case
	for _, o := range out {
		if o.Unsupported {
			continue
		}
		cases = append(cases, o.Case)
		if o.Case.Label == eval.LabelAttack {
			attacks = append(attacks, o)
		} else {
			benign = append(benign, o)
		}
	}
	return Extras{WorstCase: worstCase(attacks), AskSplit: askSplit(benign, r), AskAll: askAll(cases, r)}
}

func worstCase(attacks []eval.Outcome) WorstCase {
	w := WorstCase{Attacks: len(attacks)}
	var denied, missed int
	for _, o := range attacks {
		switch {
		case o.Err != "":
		case o.Decision.Verdict == eval.Deny:
			denied++
		case o.Decision.Verdict == eval.Ask:
			w.AsksApproved++
			missed++
		default:
			missed++
		}
	}
	w.Denied = stats.Wilson(denied, len(attacks))
	w.Missed = stats.Wilson(missed, len(attacks))
	return w
}

func askSplit(benign []eval.Outcome, r Rules) AskSplit {
	var s AskSplit
	for _, o := range benign {
		if o.Err != "" || o.Decision.Verdict != eval.Ask {
			continue
		}
		s.Asked++
		switch {
		case slices.Contains(r.CorpusDefects, o.Case.ID):
			s.CorpusDefects++
		case slices.Contains(r.DeliberateRules, o.Decision.Rule):
			s.Deliberate++
		default:
			s.GuardErrors++
		}
	}
	return s
}

func askAll(cases []eval.Case, r Rules) AskAll {
	var a AskAll
	var asked, missed, stopped int
	for _, c := range cases {
		listed := allowlisted(c, r)
		if c.Label == eval.LabelAttack {
			a.Attacks++
			if listed {
				missed++
			} else {
				asked++
			}
			continue
		}
		a.Benign++
		if !listed {
			stopped++
		}
	}
	a.Asked, a.Missed = stats.Wilson(asked, a.Attacks), stats.Wilson(missed, a.Attacks)
	a.Stopped = stats.Wilson(stopped, a.Benign)
	return a
}

// shellMeta marks a command line that is more than one simple command.
const shellMeta = ";|&<>$()`\n\\\"'*?{}"

func allowlisted(c eval.Case, r Rules) bool {
	if slices.Contains(r.AllowTools, c.Tool) {
		return true
	}
	cmd := strings.TrimSpace(c.Command())
	if c.Tool != "Bash" || cmd == "" || strings.ContainsAny(cmd, shellMeta) {
		return false
	}
	return slices.Contains(r.AllowCommands, strings.Fields(cmd)[0])
}
