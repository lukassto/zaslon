package mcp

import "time"

// Rule ids of the answers that trust adds. They are verdict rule ids, so they
// use the dash style of the pin rules.
const (
	// RuleTrust asks about a tool whose class the record does not grant.
	RuleTrust                    = "mcp.trust"
	RuleTrustExpired             = "mcp.trust-expired"
	RuleTrustIdentityChanged     = "mcp.trust-identity-changed"
	RuleTrustIdentityUnavailable = "mcp.trust-identity-unavailable"
)

// Identity is the definition the host starts a server from, as far as a trust
// record cares: where it came from and its keyed digest.
type Identity struct {
	Scope  string
	Source string
	Digest string
	// Summary is the launch line, for messages.
	Summary string
}

// TrustOutcome is what the records say about one server for one call.
type TrustOutcome struct {
	// Rule is empty when no record applies to the call (the policy decides as
	// it did before) or when Active is set. Otherwise it is the rule id of the
	// ask that a record causes.
	Rule string
	// Active is the record that matches the identity and has not expired.
	Active *TrustRecord
	// Marks are the records the hook moves to a state it does not honour, to
	// the state Mark, so the change is audited once.
	Marks []TrustRecord
	Mark  string
	// Old is the record behind an identity change, for the message.
	Old *TrustRecord
}

// EvaluateTrust compares the live records of a server with the identity the
// host config gives it now. id is nil when the identity could not be read.
// Records are those of [TrustFile.ForServer]. With no record the answer is
// empty, so a server nobody trusted costs nothing.
func EvaluateTrust(records []TrustRecord, id *Identity, now time.Time) TrustOutcome {
	if len(records) == 0 {
		return TrustOutcome{}
	}
	if id == nil {
		return TrustOutcome{Rule: RuleTrustIdentityUnavailable}
	}
	live, suspended, expired := splitByState(records)
	for i, r := range live {
		if r.Identity.Scope != id.Scope || r.Identity.Digest != id.Digest {
			continue
		}
		if r.Expired(now) {
			return TrustOutcome{Rule: RuleTrustExpired, Old: &live[i], Marks: []TrustRecord{r}, Mark: StateExpired}
		}
		return TrustOutcome{Active: &live[i]}
	}
	return withoutMatch(live, suspended, expired, id)
}

func splitByState(records []TrustRecord) (live, suspended, expired []TrustRecord) {
	for _, r := range records {
		switch r.State {
		case StateActive:
			live = append(live, r)
		case StateSuspended:
			suspended = append(suspended, r)
		case StateExpired:
			expired = append(expired, r)
		}
	}
	return live, suspended, expired
}

// withoutMatch answers for records of which none matches the identity.
func withoutMatch(live, suspended, expired []TrustRecord, id *Identity) TrustOutcome {
	switch {
	case len(live) > 0:
		// Only a changed definition of the same scope suspends. A server that a
		// repository file now shadows asks in that project but must not end the
		// trust of the user's own definition for every other project.
		out := TrustOutcome{Rule: RuleTrustIdentityChanged, Old: &live[0]}
		for _, r := range live {
			if r.Identity.Scope == id.Scope {
				out.Marks, out.Mark = append(out.Marks, r), StateSuspended
			}
		}
		return out
	case len(suspended) > 0:
		return TrustOutcome{Rule: RuleTrustIdentityChanged, Old: &suspended[0]}
	case len(expired) > 0:
		return TrustOutcome{Rule: RuleTrustExpired, Old: &expired[0]}
	}
	return TrustOutcome{}
}

// Lifts reports whether the outcome turns the default verdict of the server
// into allow for a tool class: an active record that grants the class. The
// classes danger and unknown are never granted, so they never lift.
func (o TrustOutcome) Lifts(c Class) bool {
	return o.Active != nil && o.Active.Covers(c)
}
