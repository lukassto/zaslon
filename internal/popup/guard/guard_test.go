package guard

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const good = `{"schema":1,"match":{"id":"abcd1234","rule":"r","shape":"git push","project":"/p","tool":"Bash","runs":3,"distinct_days":3,"suggested_lifetime_seconds":1209600}}`

func TestParseMatch(t *testing.T) {
	tests := []struct {
		name  string
		code  int
		out   string
		state string
		offer bool
	}{
		{"a suggestion", 0, good, StateOffered, true},
		{"no match", 0, `{"schema":1,"match":null}`, StateNoMatch, false},
		{"bad exit", 1, good, StateBadExit, false},
		{"not json", 0, `hello`, StateBadJSON, false},
		{"an array", 0, `[]`, StateBadJSON, false},
		{"another schema", 0, `{"schema":2,"match":null}`, StateBadSchema, false},
		{"schema as a string", 0, `{"schema":"1","match":null}`, StateBadSchema, false},
		{"no match key", 0, `{"schema":1}`, StateBadSchema, false},
		{"an error document", 0, `{"schema":1,"match":null,"error":{"code":"x"}}`, StateBadSchema, false},
		{"upper case id", 0, strings.Replace(good, "abcd1234", "ABCD1234", 1), StateBadSchema, false},
		{"zero runs", 0, strings.Replace(good, `"runs":3`, `"runs":0`, 1), StateBadSchema, false},
		{"short lifetime", 0, strings.Replace(good, "1209600", "30", 1), StateBadSchema, false},
		{"empty shape", 0, strings.Replace(good, `"git push"`, `""`, 1), StateBadSchema, false},
		{"runs as a string", 0, strings.Replace(good, `"runs":3`, `"runs":"3"`, 1), StateBadSchema, false},
	}
	for _, tc := range tests {
		s, state := ParseMatch(tc.code, []byte(tc.out))
		if state != tc.state || (s != nil) != tc.offer {
			t.Errorf("%s: state %q offer %v, want %q %v", tc.name, state, s != nil, tc.state, tc.offer)
		}
	}
}

func TestMatchNeverLeaksRequestTextOrWaitsLonger(t *testing.T) {
	tick := time.Unix(0, 0)
	now := func() time.Time { tick = tick.Add(7 * time.Millisecond); return tick }
	ok := Match(func([]byte) (int, []byte, error) { return 0, []byte(good), nil }, []byte("{}"), time.Second, now)
	if ok.State != StateOffered || ok.Suggestion == nil || ok.MS != 7 {
		t.Errorf("ok = %+v", ok)
	}
	failed := Match(func([]byte) (int, []byte, error) { return 0, nil, errors.New("secret text") }, nil, time.Second, now)
	if failed.State != StateExecError || strings.Contains(failed.Report()["state"].(string), "secret") {
		t.Errorf("failed = %+v", failed)
	}
	start := time.Now()
	slow := Match(func([]byte) (int, []byte, error) { time.Sleep(2 * time.Second); return 0, nil, nil }, nil, 30*time.Millisecond, time.Now)
	if slow.State != StateTimeout || time.Since(start) > time.Second {
		t.Errorf("slow = %+v after %v", slow, time.Since(start))
	}
}

func TestEnvPassesOnlyTheAllowList(t *testing.T) {
	env := map[string]string{"PATH": "/bin", "HOME": "/h", "CLAUDECODE": "1", "CLAUDE_CODE_AGENT": "x"}
	got := Env(func(k string) string { return env[k] }, []string{"PATH", "HOME", "LANG"})
	if len(got) != 2 || got["PATH"] != "/bin" || got["CLAUDECODE"] != "" {
		t.Errorf("env = %v", got)
	}
}
