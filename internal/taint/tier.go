package taint

import (
	"fmt"
	"time"
)

// Tier is how much a content source is trusted. Higher means less trusted.
type Tier int

// Trust tiers, ordered so that a larger value is a worse one.
const (
	// TierTrusted is content the human wrote or reviewed.
	TierTrusted Tier = iota
	// TierSemi is content the user did not write but that is not attacker controlled by default.
	TierSemi
	// TierUntrusted is third party content that can carry an injection.
	TierUntrusted
)

// tierNames are the lower case names used in logs, prompts and the data file.
func tierNames() [3]string { return [3]string{"trusted", "semi", "untrusted"} }

// String returns the lower case tier name used in logs and prompts.
func (t Tier) String() string {
	if t >= TierTrusted && t <= TierUntrusted {
		return tierNames()[t]
	}
	return fmt.Sprintf("tier(%d)", int(t))
}

// ParseTier is the inverse of [Tier.String] for the three valid tiers.
func ParseTier(name string) (Tier, bool) {
	for i, n := range tierNames() {
		if n == name {
			return Tier(i), true
		}
	}
	return TierTrusted, false
}

// Source describes where untrusted content came from. It never holds the
// content itself.
type Source struct {
	// Kind is a short category such as "web", "mcp", "issue", "file" or "tool-output".
	Kind string `json:"kind"`
	// Ref is a short non-secret label such as a host name or a tool name.
	Ref string `json:"ref"`
	// Tier is how little the source is trusted. [TierTrusted] sources are not recorded.
	Tier Tier `json:"tier"`
	// At is when the source was first seen. Mark fills it in when zero.
	At time.Time `json:"at"`
}

// State is what a hook process learns about a session.
type State struct {
	// Tainted is true once any source above [TierTrusted] was recorded, and also when the state could not be read.
	Tainted bool
	// Tier is the highest tier ever recorded.
	Tier Tier
	// Sources lists the distinct (kind, ref) pairs, oldest first, at most Config.Limits.MaxSources.
	Sources []Source
	// Last is when a source was last marked, or zero for a state written
	// before the time was kept. Such a state never decays.
	Last time.Time
	// Pinned is the first source kind of the session that never decays, or "".
	Pinned string
	// Project is the base name of the project directory the session worked in,
	// or "" when no mark carried one. It helps a person tell sessions apart in
	// `zaslon taint list`. A state written before it was kept has none.
	Project string
	// Blocked is when a call of the session last got an ask or deny because of
	// the taint, or zero. A person looks at it to find the session that holds
	// work back.
	Blocked time.Time
	// DecayedAt is when the taint of the session dropped after a quiet period,
	// or zero. The mark stays so that value provenance keeps looking at the
	// session: only the bar drops, not the evidence.
	DecayedAt time.Time
	// Decayed is set only on the state that [Store.Get] returns when it just
	// dropped the taint. It is not stored, so one call sees it once.
	Decayed *Decay
}

// Decay says what a taint looked like when it dropped.
type Decay struct {
	// Tier is the tier the session had.
	Tier Tier
	// Sources is how many sources it had.
	Sources int
}

// failedState is what callers get when the state cannot be read.
func failedState() State { return State{Tainted: true, Tier: TierUntrusted} }
