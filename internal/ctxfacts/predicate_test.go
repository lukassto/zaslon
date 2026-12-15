package ctxfacts

import (
	"encoding/json"
	"strings"
	"testing"
)

func doc(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestPredicateGoldenCases(t *testing.T) {
	const now = 1000.0
	d := doc(t, `{"scope":"deploy","n":3,"on":true,"off":false,"opened_at":900,"expires_at":1100,"text_open":"900","kind":"x y","nested":{"scope":"deploy","strict":true},"s":"1"}`)
	tests := []struct {
		pred string
		want bool
	}{
		{`on`, true},
		{`off`, false},
		{`scope`, false}, // a string is not the bool true
		{`missing`, false},
		{`nested.strict`, true},
		{`nested.scope == deploy`, true},
		{`scope == deploy`, true},
		{`scope == "deploy"`, true},
		{`scope == other`, false},
		{`scope != other`, true},
		{`scope != deploy`, false},
		{`missing != other`, false}, // an absent key satisfies neither form
		{`n == 3`, true},
		{`n == 3.0`, true},
		{`n == "3"`, false},
		{`s == 1`, false}, // the string "1" is not the number 1
		{`s == "1"`, true},
		{`on == true`, true},
		{`off == false`, true},
		{`on == "true"`, false},
		{`kind == "x y"`, true},
		{`scope in [deploy, secrets-admin]`, true},
		{`scope in ["a", "b"]`, false},
		{`n in [1, 2, 3]`, true},
		{`missing in [a]`, false},
		{`opened_at <= now < expires_at`, true},
		{`opened_at <= now`, true},
		{`now < expires_at`, true},
		{`text_open <= now < expires_at`, true},
		{`expires_at - opened_at <= 200`, true},
		{`expires_at - opened_at <= 199`, false},
		{`expires_at - opened_at <= 0`, false},
		{`opened_at - expires_at <= 1000`, false}, // negative span
		{`scope <= now < expires_at`, false},      // a string that is no time
		{`missing <= now < expires_at`, false},
		{`opened_at <= now < missing`, false},
	}
	for _, tc := range tests {
		p, err := ParsePredicate(tc.pred)
		if err != nil {
			t.Errorf("%q: %v", tc.pred, err)
			continue
		}
		if got := p.Holds(d, now); got != tc.want {
			t.Errorf("%q = %v, want %v", tc.pred, got, tc.want)
		}
	}
}

func TestWindowEdges(t *testing.T) {
	p, err := ParsePredicate("opened_at <= now < expires_at")
	if err != nil {
		t.Fatal(err)
	}
	d := doc(t, `{"opened_at":100,"expires_at":200}`)
	for _, tc := range []struct {
		name string
		now  float64
		want bool
	}{
		{"the start is inside", 100, true},
		{"before the start (clock skew)", 99.9, false},
		{"inside", 150, true},
		{"the end is outside", 200, false},
		{"after the end", 201, false},
		{"no clock", 0, false},
		{"a clock before the epoch", -5, false},
	} {
		if got := p.Holds(d, tc.now); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
	for _, bad := range []string{`{"opened_at":-1,"expires_at":200}`, `{"opened_at":"x","expires_at":200}`, `{"opened_at":null,"expires_at":200}`, `{"opened_at":[1],"expires_at":200}`, `{"opened_at":0,"expires_at":200}`, `{"opened_at":100,"expires_at":1e999}`} {
		var m map[string]any
		if json.Unmarshal([]byte(bad), &m) != nil {
			continue // 1e999 is not valid for the decoder: the file would be malformed
		}
		if p.Holds(m, 150) {
			t.Errorf("%s holds", bad)
		}
	}
}

func TestParsePredicateRejects(t *testing.T) {
	tests := []struct {
		pred, want string
	}{
		{``, "empty"},
		{`   `, "empty"},
		{`a b`, "not a predicate"},
		{`a ==`, "reads"},
		{`a == b c`, "reads"},
		{`== b`, "not a predicate"},
		{`a in b`, "list reads"},
		{`a in []`, "list needs"},
		{`a in [b,]`, "list needs"},
		{`a in [b c]`, "separated by commas"},
		{`a in [b, c`, "list reads"},
		{`a <= now < `, "window"},
		{`a < now`, "window"},
		{`now`, "start or an end"},
		{`now <= a`, "window"},
		{`a <= now <= b`, "window"},
		{`b - a`, "span"},
		{`b - a <= x`, "number"},
		{`b - a <= -1`, "number"},
		{`b - a <= "5"`, "number"},
		{`b - a >= 5`, "span"},
		{`a.`, "not a key"},
		{`.a`, "not a key"},
		{`a..b`, "not a key"},
		{`a/b`, "not a key"},
		{`"quoted"`, "not a key"},
		{`true`, "keyword"},
		{`a == in`, "not a value"},
		{`a == "open`, "not closed"},
		{`a == "x\n"`, "escapes"},
		{strings.Repeat("a", maxPredicateBytes+1), "longer"},
		{`a in [` + strings.Repeat("v, ", maxListValues) + `v]`, "at most"},
		{`k` + strings.Repeat("e", maxKeyBytes), "not a key"},
		{"a == \x00", ""},
	}
	for _, tc := range tests {
		_, err := ParsePredicate(tc.pred)
		if tc.want == "" {
			continue // must only not panic
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: err = %v, want it to mention %q", tc.pred, err, tc.want)
		}
	}
}

func TestPredicateKeepsAQuotedKeywordAString(t *testing.T) {
	p, err := ParsePredicate(`mode == "true"`)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Holds(doc(t, `{"mode":"true"}`), 1) || p.Holds(doc(t, `{"mode":true}`), 1) {
		t.Error("a quoted true is the string, not the bool")
	}
	if p, err = ParsePredicate(`mode == "in"`); err != nil || !p.Holds(doc(t, `{"mode":"in"}`), 1) {
		t.Errorf("quoted keyword: %v", err)
	}
}

func FuzzParsePredicate(f *testing.F) {
	for _, s := range []string{
		`on`, `scope == deploy`, `scope != "a b"`, `kind in [a, "b c", 3, true]`, `a <= now < b`, `now < b`, `a <= now`,
		`b - a <= 14460`, `x.y-z`, `a == "q\"uote"`, `[`, `]`, `,`, `a in [`, `"`, `now`, `- <= -`, "a\x00b", `a == "\`,
	} {
		f.Add(s)
	}
	d := map[string]any{"a": 1.0, "b": "x", "on": true, "scope": "deploy", "x": map[string]any{"y-z": true}}
	f.Fuzz(func(t *testing.T, s string) {
		p, err := ParsePredicate(s)
		if err != nil {
			if p != nil {
				t.Fatalf("%q: a predicate with an error", s)
			}
			return
		}
		// A parsed predicate must be safe on every document and clock.
		for _, now := range []float64{0, 1, 1e18, -1} {
			_ = p.Holds(d, now)
			_ = p.Holds(nil, now)
			_ = p.Holds(map[string]any{}, now)
		}
	})
}
