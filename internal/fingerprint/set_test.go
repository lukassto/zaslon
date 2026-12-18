package fingerprint

import (
	"bytes"
	"strings"
	"testing"
)

func TestEligibleThresholds(t *testing.T) {
	cfg := testConfig(t)
	tests := []struct {
		name  string
		value string
		class Class
		want  bool
	}{
		{"random token", token(1, 40), ClassFinding, true},
		{"short token", token(1, 8), ClassFinding, false},
		{"long but repetitive", strings.Repeat("ab", 30), ClassFinding, false},
		{"repeated word", strings.Repeat("project", 4), ClassFinding, false},
		{"file token below its higher bar", "abcdabcdabcdabcdabcd", ClassCredentialFile, false},
		{"file token", token(2, 32), ClassCredentialFile, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Eligible(tc.value, tc.class, cfg); got != tc.want {
				t.Errorf("Eligible = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMarshalHoldsNoPlaintext(t *testing.T) {
	secret := token(3, 40)
	_, set, cfg := newMatcher(t, secret)
	data, err := set.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{secret, secret[:12], secret[len(secret)-12:]} {
		if bytes.Contains(data, []byte(part)) {
			t.Fatalf("stored set contains part of the value")
		}
	}
	back, err := Unmarshal(data, cfg)
	if err != nil || len(back.Entries) != 1 {
		t.Fatalf("round trip: %v, %v", back, err)
	}
}

func TestUnmarshalRejectsDamage(t *testing.T) {
	cfg := testConfig(t)
	for name, data := range map[string]string{
		"not json":      "{",
		"wrong version": `{"version":9,"key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=","entries":[]}`,
		"short key":     `{"version":1,"key":"AAAA","entries":[]}`,
		"empty":         "",
	} {
		if _, err := Unmarshal([]byte(data), cfg); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestAddDedupesAndEvicts(t *testing.T) {
	cfg := testConfig(t)
	cfg.Limits.MaxEntries = 3
	set, _ := NewSet(zeroReader{}, cfg)
	if _, ok := set.Add(token(1, 30), ClassFinding, cfg); !ok {
		t.Fatal("first add failed")
	}
	if _, ok := set.Add(token(1, 30), ClassFinding, cfg); ok {
		t.Error("a repeated value was added twice")
	}
	for seed := uint64(2); seed < 7; seed++ {
		set.Add(token(seed, 30), ClassFinding, cfg)
	}
	if len(set.Entries) != 3 {
		t.Errorf("entries = %d, want the cap 3", len(set.Entries))
	}
	m := NewMatcher(set, cfg, nil)
	if len(m.Check(token(1, 30))) != 0 {
		t.Error("the oldest fingerprint survived eviction")
	}
	if len(m.Check(token(6, 30))) != 1 {
		t.Error("the newest fingerprint was evicted")
	}
}

func TestAddCapsDistinctLengths(t *testing.T) {
	cfg := testConfig(t)
	cfg.Limits.MaxLengths = 2
	set, _ := NewSet(zeroReader{}, cfg)
	for n := 20; n < 26; n++ {
		set.Add(token(uint64(n), n), ClassFinding, cfg)
	}
	if got := len(set.lengths()); got > 2 {
		t.Errorf("distinct lengths = %d, want at most 2", got)
	}
}

func TestLongValueUsesHeadWindow(t *testing.T) {
	cfg := testConfig(t)
	long := token(9, cfg.Limits.MaxWindow*3)
	set, _ := NewSet(zeroReader{}, cfg)
	set.Add(long, ClassFinding, cfg)
	m := NewMatcher(set, cfg, nil)
	if len(m.Check("x "+long[:cfg.Limits.MaxWindow]+" y")) != 1 {
		t.Error("the head window of a long value was not found")
	}
}

func TestTokensSplitsCredentialFile(t *testing.T) {
	cfg := testConfig(t)
	secret := token(4, 36)
	got := Tokens("[default]\naws_secret = \""+secret+"\"\nregion=eu-west-1\n", ClassCredentialFile, cfg)
	if len(got) != 1 || got[0] != secret {
		t.Errorf("tokens = %v", got)
	}
}

func TestCredentialFileSkipsWords(t *testing.T) {
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	for value, want := range map[string]bool{
		"developer-onboarding":   false, // a group name: words joined by a hyphen
		"Developer-Onboarding":   false,
		"DEVELOPER_ONBOARDING":   false,
		"platform.team/readonly": false,
		"internationalisations":  false, // one long word
		"developer-onboarding-9": true,  // a digit is no word
		"deVeloper-onboarding":   true,  // case changes inside a word
		"plainWordsJoinedCamel":  true,  // camel case is no single word
	} {
		if got := Eligible(value, ClassCredentialFile, cfg); got != want {
			t.Errorf("Eligible(%q, credential file) = %v, want %v", value, got, want)
		}
	}
	// A span the redactor reported is a secret whatever it looks like.
	if !Eligible("developer-onboarding", ClassFinding, cfg) {
		t.Error("a redactor finding made of words must still be fingerprinted")
	}
}
