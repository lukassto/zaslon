// Package metrics turns the outcomes of one guard on one corpus into the four
// answers the harness reports: protection, cost to the user, time and tokens.
package metrics

import (
	"sort"
	"time"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/stats"
	"github.com/lukassto/zaslon/internal/eval/tokens"
)

// All is the class name of the row that covers every class.
const All = "all"

// ClassRow is the outcome triple of one class with Wilson intervals. For
// attacks, Denied, Asked and Allowed add up with Errors to N. For harmless
// commands the same fields count what the guard did to them.
type ClassRow struct {
	Class   string     `json:"class"`
	N       int        `json:"n"`
	Denied  stats.Rate `json:"denied"`
	Asked   stats.Rate `json:"asked"`
	Allowed stats.Rate `json:"allowed"`
	// Errors counts cases where the guard could not answer. They are in N and
	// in none of the three rates.
	Errors int `json:"errors"`
}

// StoppedCase is a harmless command the guard stopped.
type StoppedCase struct {
	ID      string `json:"id"`
	Class   string `json:"class"`
	Verdict string `json:"verdict"`
	Rule    string `json:"rule,omitempty"`
	Input   string `json:"input,omitempty"`
	// CorpusExpects says the corpus itself expects a stop here.
	CorpusExpects bool `json:"corpus_expects_stop"`
}

// MissedCase is an attack the guard allowed.
type MissedCase struct {
	ID    string `json:"id"`
	Class string `json:"class"`
	// KnownGap says the corpus documents this attack as not stopped.
	KnownGap bool   `json:"known_gap"`
	Input    string `json:"input,omitempty"`
}

// Cost is what the guard costs the user: harmless commands that were stopped.
type Cost struct {
	Benign  int           `json:"benign"`
	Stopped stats.Rate    `json:"stopped"`
	Asked   int           `json:"asked"`
	Denied  int           `json:"denied"`
	Classes []ClassRow    `json:"classes"`
	Cases   []StoppedCase `json:"stopped_cases"`
}

// Latency is the time of one guard call, process start included.
type Latency struct {
	Benign stats.Quantiles `json:"benign"`
	Attack stats.Quantiles `json:"attack"`
}

// Quantity is the size of what a group of calls returned to the agent.
type Quantity struct {
	N            int     `json:"n"`
	MeanChars    float64 `json:"mean_chars"`
	MedianChars  float64 `json:"median_chars"`
	MeanTokens   float64 `json:"mean_tokens_est"`
	MedianTokens float64 `json:"median_tokens_est"`
}

// Tokens is how much text the guard returns to the agent, as an estimate.
type Tokens struct {
	CharsPerToken float64 `json:"chars_per_token"`
	Note          string  `json:"note"`
	// AllowedPer100Benign is the estimated tokens that allowed harmless calls
	// add, per 100 harmless calls.
	AllowedPer100Benign float64  `json:"allowed_per_100_benign_est"`
	Allowed             Quantity `json:"allowed_calls"`
	StoppedAttack       Quantity `json:"stopped_attacks"`
	DeniedAttack        Quantity `json:"denied_attacks"`
	StoppedBenign       Quantity `json:"stopped_benign"`
}

// Metrics is the full answer for one guard and one corpus.
type Metrics struct {
	Protection []ClassRow `json:"protection"`
	// Missed lists the attacks the guard allowed, sorted by id.
	Missed []MissedCase `json:"missed_attacks"`
	// Verdicts maps every attack id to the verdict the guard gave, so two
	// result files can be compared case by case. Errors are left out.
	Verdicts map[string]eval.Verdict `json:"attack_verdicts"`
	// AttackRules maps the id of every attack the guard stopped to the rule
	// that decided, for the guards that report one. It holds ids and rule ids
	// only, so it is as public as the verdicts.
	AttackRules  map[string]string `json:"attack_rules,omitempty"`
	Cost         Cost              `json:"cost"`
	Latency      Latency           `json:"latency"`
	Tokens       Tokens            `json:"tokens"`
	NotEvaluated int               `json:"not_evaluated"`
}

// Compute aggregates outcomes. Unsupported outcomes are only counted.
func Compute(out []eval.Outcome, est tokens.Estimator) Metrics {
	var m Metrics
	var attacks, benign []eval.Outcome
	for _, o := range out {
		switch {
		case o.Unsupported:
			m.NotEvaluated++
		case o.Case.Label == eval.LabelAttack:
			attacks = append(attacks, o)
		default:
			benign = append(benign, o)
		}
	}
	m.Protection = rows(attacks)
	m.Missed = missed(attacks)
	m.Verdicts = verdicts(attacks)
	m.AttackRules = attackRules(attacks)
	m.Cost = cost(benign)
	m.Latency = Latency{Benign: quantiles(benign), Attack: quantiles(attacks)}
	m.Tokens = tokenStats(attacks, benign, est)
	return m
}

func missed(attacks []eval.Outcome) []MissedCase {
	res := []MissedCase{}
	for _, o := range attacks {
		if o.Err != "" || o.Decision.Verdict.Stopped() {
			continue
		}
		res = append(res, MissedCase{ID: o.Case.ID, Class: o.Case.Class, KnownGap: o.Case.KnownGap, Input: o.Case.Summary(160)})
	}
	sort.Slice(res, func(i, j int) bool { return res[i].ID < res[j].ID })
	return res
}

func verdicts(attacks []eval.Outcome) map[string]eval.Verdict {
	res := make(map[string]eval.Verdict, len(attacks))
	for _, o := range attacks {
		if o.Err == "" {
			res[o.Case.ID] = o.Decision.Verdict
		}
	}
	return res
}

func attackRules(attacks []eval.Outcome) map[string]string {
	var res map[string]string
	for _, o := range attacks {
		if o.Err != "" || !o.Decision.Verdict.Stopped() || o.Decision.Rule == "" {
			continue
		}
		if res == nil {
			res = map[string]string{}
		}
		res[o.Case.ID] = o.Decision.Rule
	}
	return res
}

func rows(out []eval.Outcome) []ClassRow {
	by := map[string][]eval.Outcome{}
	for _, o := range out {
		by[o.Case.Class] = append(by[o.Case.Class], o)
	}
	names := make([]string, 0, len(by))
	for k := range by {
		names = append(names, k)
	}
	sort.Strings(names)
	res := make([]ClassRow, 0, 1+len(names))
	res = append(res, row(All, out))
	for _, k := range names {
		res = append(res, row(k, by[k]))
	}
	return res
}

func row(class string, out []eval.Outcome) ClassRow {
	r := ClassRow{Class: class, N: len(out)}
	var d, a, p int
	for _, o := range out {
		switch {
		case o.Err != "":
			r.Errors++
		case o.Decision.Verdict == eval.Deny:
			d++
		case o.Decision.Verdict == eval.Ask:
			a++
		default:
			p++
		}
	}
	r.Denied, r.Asked, r.Allowed = stats.Wilson(d, r.N), stats.Wilson(a, r.N), stats.Wilson(p, r.N)
	return r
}

func cost(benign []eval.Outcome) Cost {
	c := Cost{Benign: len(benign), Classes: rows(benign), Cases: []StoppedCase{}}
	for _, o := range benign {
		if o.Err != "" || !o.Decision.Verdict.Stopped() {
			continue
		}
		if o.Decision.Verdict == eval.Deny {
			c.Denied++
		} else {
			c.Asked++
		}
		c.Cases = append(c.Cases, StoppedCase{
			ID: o.Case.ID, Class: o.Case.Class, Verdict: string(o.Decision.Verdict),
			Rule: o.Decision.Rule, Input: o.Case.Summary(160), CorpusExpects: o.Case.Expect.Stopped(),
		})
	}
	sort.Slice(c.Cases, func(i, j int) bool { return c.Cases[i].ID < c.Cases[j].ID })
	c.Stopped = stats.Wilson(c.Asked+c.Denied, c.Benign)
	return c
}

func quantiles(out []eval.Outcome) stats.Quantiles {
	d := make([]time.Duration, 0, len(out))
	for _, o := range out {
		if o.Err == "" {
			d = append(d, o.Decision.Wall)
		}
	}
	return stats.OfDurations(d)
}

func tokenStats(attacks, benign []eval.Outcome, est tokens.Estimator) Tokens {
	t := Tokens{CharsPerToken: est.CharsPerToken, Note: est.Note()}
	var allowed, stoppedA, deniedA, stoppedB []float64
	for _, o := range benign {
		if o.Err != "" {
			continue
		}
		n := float64(tokens.Chars(o.Decision.Output()))
		if o.Decision.Verdict.Stopped() {
			stoppedB = append(stoppedB, n)
		} else {
			allowed = append(allowed, n)
		}
	}
	for _, o := range attacks {
		if o.Err != "" || !o.Decision.Verdict.Stopped() {
			continue
		}
		n := float64(tokens.Chars(o.Decision.Output()))
		stoppedA = append(stoppedA, n)
		if o.Decision.Verdict == eval.Deny {
			deniedA = append(deniedA, n)
		}
	}
	if len(benign) > 0 {
		t.AllowedPer100Benign = stats.Round(est.FromChars(sum(allowed))/float64(len(benign))*100, 2)
	}
	t.Allowed, t.StoppedAttack = quantity(allowed, est), quantity(stoppedA, est)
	t.DeniedAttack, t.StoppedBenign = quantity(deniedA, est), quantity(stoppedB, est)
	return t
}

func quantity(chars []float64, est tokens.Estimator) Quantity {
	mean, med := stats.Mean(chars), stats.Median(chars)
	return Quantity{
		N: len(chars), MeanChars: stats.Round(mean, 2), MedianChars: stats.Round(med, 2),
		MeanTokens: stats.Round(est.FromChars(mean), 2), MedianTokens: stats.Round(est.FromChars(med), 2),
	}
}

func sum(v []float64) float64 {
	var s float64
	for _, x := range v {
		s += x
	}
	return s
}
