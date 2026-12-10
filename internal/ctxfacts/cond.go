package ctxfacts

import (
	"fmt"
	"strconv"
	"strings"
)

// State is the result of testing one condition.
type State int

// Condition states. An unknown fact is kept apart from No so that a rule can decide
// which way an unknown fact leans.
const (
	No State = iota
	Yes
	Maybe
)

// Cond is one condition of a rule on one fact.
type Cond struct {
	Fact string
	// Want is the wanted bool of a bool fact.
	Want bool
	// Op and N compare a number fact: one of =, !=, >, >=, <, <=.
	Op string
	N  int
}

// ParseCond reads the YAML value of a condition: "true" or "false" for a bool
// fact, a number with an optional operator (">0", "<=3", "2") for a number fact.
func ParseCond(fact, raw string) (Cond, error) {
	return Settings{}.ParseCond(fact, raw)
}

// ParseCond is [ParseCond] for the built-in facts and the file facts that the
// settings declare, which are bool facts.
func (s Settings) ParseCond(fact, raw string) (Cond, error) {
	kind, ok := KindOf(fact)
	if _, declared := s.FindFileFact(fact); !ok && declared {
		kind, ok = KindBool, true
	}
	if !ok {
		return Cond{}, fmt.Errorf("ctxfacts: unknown context fact %q", fact)
	}
	raw = strings.TrimSpace(raw)
	if kind == KindBool {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return Cond{}, fmt.Errorf("ctxfacts: fact %s wants true or false, got %q", fact, raw)
		}
		return Cond{Fact: fact, Want: b}, nil
	}
	op := "="
	for _, o := range []string{">=", "<=", "!=", ">", "<", "="} {
		if rest, found := strings.CutPrefix(raw, o); found {
			op, raw = o, strings.TrimSpace(rest)
			break
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return Cond{}, fmt.Errorf("ctxfacts: fact %s wants a count such as >0, got %q", fact, raw)
	}
	return Cond{Fact: fact, Op: op, N: n}, nil
}

// Eval tests a value against the condition. An unknown value gives [Maybe].
func (c Cond) Eval(v Value) State {
	if !v.Known {
		return Maybe
	}
	if c.Op == "" {
		return truth(v.Bool == c.Want)
	}
	switch c.Op {
	case ">":
		return truth(v.Num > c.N)
	case ">=":
		return truth(v.Num >= c.N)
	case "<":
		return truth(v.Num < c.N)
	case "<=":
		return truth(v.Num <= c.N)
	case "!=":
		return truth(v.Num != c.N)
	default:
		return truth(v.Num == c.N)
	}
}

func truth(b bool) State {
	if b {
		return Yes
	}
	return No
}
