package mcp

import (
	"testing"
	"time"
)

func TestEvaluateTrust(t *testing.T) {
	active := func(scope, digest string, classes ...string) TrustRecord {
		r := rec("gh", scope, digest, classes...)
		r.ID, r.State, r.Expires = "t-00000001", StateActive, t0.Add(time.Hour).Format(time.RFC3339)
		return r
	}
	with := func(r TrustRecord, state string) TrustRecord { r.State = state; return r }
	idUser := &Identity{Scope: "user", Digest: "d1"}
	tests := []struct {
		name    string
		records []TrustRecord
		id      *Identity
		now     time.Time
		rule    string
		active  bool
		mark    string
		marks   int
	}{
		{"no record: nothing changes", nil, idUser, t0, "", false, "", 0},
		{"no record, no identity: still nothing", nil, nil, t0, "", false, "", 0},
		{"match", []TrustRecord{active("user", "d1", "read")}, idUser, t0, "", true, "", 0},
		{"identity unavailable", []TrustRecord{active("user", "d1", "read")}, nil, t0, RuleTrustIdentityUnavailable, false, "", 0},
		{"digest changed suspends", []TrustRecord{active("user", "d0", "read")}, idUser, t0, RuleTrustIdentityChanged, false, StateSuspended, 1},
		{"a shadowing scope asks but does not suspend", []TrustRecord{active("user", "d1", "read")}, &Identity{Scope: "project", Digest: "d1"}, t0, RuleTrustIdentityChanged, false, "", 0},
		{"expired record is marked once", []TrustRecord{active("user", "d1", "read")}, idUser, t0.Add(2 * time.Hour), RuleTrustExpired, false, StateExpired, 1},
		{"expired state keeps asking", []TrustRecord{with(active("user", "d1", "read"), StateExpired)}, idUser, t0, RuleTrustExpired, false, "", 0},
		{"suspended record keeps asking", []TrustRecord{with(active("user", "d1", "read"), StateSuspended)}, idUser, t0, RuleTrustIdentityChanged, false, "", 0},
		{"one matching record is enough", []TrustRecord{active("user", "d0", "read"), active("user", "d1", "write")}, idUser, t0, "", true, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := EvaluateTrust(tt.records, tt.id, tt.now)
			if o.Rule != tt.rule || (o.Active != nil) != tt.active || o.Mark != tt.mark || len(o.Marks) != tt.marks {
				t.Errorf("got %+v", o)
			}
		})
	}
}

func TestOutcomeLiftsOnlyGrantedClasses(t *testing.T) {
	r := rec("gh", "user", "d", "read")
	o := TrustOutcome{Active: &r}
	for c, want := range map[Class]bool{ClassRead: true, ClassWrite: false, ClassDanger: false, ClassUnknown: false} {
		if o.Lifts(c) != want {
			t.Errorf("class %s: %v", c, !want)
		}
	}
	if (TrustOutcome{}).Lifts(ClassRead) {
		t.Error("no record lifts nothing")
	}
}

func TestTrustSettingsLayers(t *testing.T) {
	user := "version: 1\ntrust:\n  default_expiry: 24h\n  max_expiry: 48h\n"
	p := policyOf(t, Layer{Name: "u", Data: []byte(user)})
	if got := p.Trust(); got.DefaultExpiry != 24*time.Hour || got.MaxExpiry != 48*time.Hour || !got.On() {
		t.Errorf("user layer: %+v", got)
	}
	loose := "version: 1\ntrust:\n  max_expiry: 9000h\n  enabled: true\n"
	p = policyOf(t, Layer{Name: "u", Data: []byte(user)}, Layer{Name: "p", Data: []byte(loose), Tighten: true})
	if got := p.Trust(); got.MaxExpiry != 48*time.Hour {
		t.Errorf("a project file must not lengthen the expiry: %+v", got)
	}
	tight := "version: 1\ntrust:\n  max_expiry: 12h\n  enabled: false\n"
	p = policyOf(t, Layer{Name: "u", Data: []byte(user)}, Layer{Name: "p", Data: []byte(tight), Tighten: true})
	if got := p.Trust(); got.On() || got.MaxExpiry != 12*time.Hour || got.DefaultExpiry != 12*time.Hour {
		t.Errorf("a project file can shorten and switch off: %+v", got)
	}
	for _, bad := range []string{"trust:\n  default_expiry: -1h\n", "trust:\n  default_expiry: 9000h\n", "trust:\n  unknown: 1\n", "trust:\n  max_config_bytes: -5\n"} {
		if _, err := Load(catalog(t), Layer{Name: "u", Data: []byte("version: 1\n" + bad)}); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}
