package anchor

import "time"

// Level is how strongly the audit log is protected against a rewrite.
type Level string

// The levels, weakest first.
const (
	LevelNone     Level = "none"       // no audit log
	LevelChain    Level = "chain-only" // hash chain, no anchor
	LevelAnchored Level = "anchored"   // anchors match the chain
	LevelSigned   Level = "signed"     // anchors match and carry valid signatures
	LevelBroken   Level = "broken"     // anchors exist and disagree with the chain
)

// Assessment is what doctor reports.
type Assessment struct {
	Level Level
	// Stale is true when the newest anchor is older than the configured age.
	Stale bool
	// Age is the age of the newest anchor, zero without one.
	Age time.Duration
}

// Assess derives the protection level. logExists says whether an audit log
// is there at all, res is the check of the anchor store (zero Result for no
// anchors), now and maxAge decide staleness.
func Assess(cfg Config, logExists bool, res Result, now time.Time) Assessment {
	switch {
	case !logExists:
		return Assessment{Level: LevelNone}
	case res.Anchors == 0:
		return Assessment{Level: LevelChain}
	case !res.OK():
		return Assessment{Level: LevelBroken}
	}
	a := Assessment{Level: LevelAnchored}
	if res.Signed == res.Anchors {
		a.Level = LevelSigned
	}
	if t, err := time.Parse(cfg.TimeLayout, res.Latest.Time); err == nil {
		a.Age = now.Sub(t)
		a.Stale = a.Age > cfg.MaxAge
	}
	return a
}
