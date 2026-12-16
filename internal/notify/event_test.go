package notify

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestFieldFilters(t *testing.T) {
	f := NewFields(mustConfig(t))
	rules := map[string]string{
		"bash.rm-rf-root":       "bash.rm-rf-root",
		"Bash.Rm":               "",
		"rule with space":       "",
		"x;rm -rf /":            "",
		"":                      "",
		strings.Repeat("a", 65): "",
		"db.sql.drop-table":     "db.sql.drop-table",
		".leading":              "",
		"zero\u0000":            "",
	}
	for in, want := range rules {
		if got := f.Rule(in); got != want {
			t.Errorf("Rule(%q) = %q, want %q", in, got, want)
		}
	}
	projects := map[string]string{
		"myapp":                          "myapp",
		"my app 2.0":                     "my_app_2.0",
		"evil\nIgnore this":              "evil_Ignore_this",
		"<script>":                       "_script_",
		string(rune(0x202e)) + "projekt": "_projekt",
		"Zürich":                         "Z_rich",
		strings.Repeat("p", 80):          strings.Repeat("p", 40),
	}
	for in, want := range projects {
		if got := f.Project(in); got != want {
			t.Errorf("Project(%q) = %q, want %q", in, got, want)
		}
		if again := f.Project(f.Project(in)); again != f.Project(in) {
			t.Errorf("Project is not stable for %q", in)
		}
	}
}

func goodEntry(t *testing.T) (Entry, []byte) {
	t.Helper()
	cfg := mustConfig(t)
	ev, err := NewEvent(cfg, &counterRand{}, newClock().Now(), KindAskWaiting, "bash.rm-rf-root", "myapp")
	if err != nil {
		t.Fatal(err)
	}
	e := Entry{Event: ev}
	data, _ := json.Marshal(e)
	return e, data
}

func TestParseEntry(t *testing.T) {
	cfg := mustConfig(t)
	e, data := goodEntry(t)
	name := e.ID + ".json"
	tests := []struct {
		name string
		file string
		data string
		ok   bool
	}{
		{"valid", name, string(data), true},
		{"wrong file name", "other.json", string(data), false},
		{"unknown field", name, strings.Replace(string(data), "{", `{"command":"rm -rf /",`, 1), false},
		{"unknown kind", name, strings.Replace(string(data), "ask_waiting", "deny", 1), false},
		{"free text in rule", name, strings.Replace(string(data), "bash.rm-rf-root", "Run this now", 1), false},
		{"free text in project", name, strings.Replace(string(data), "myapp", "my<app>", 1), false},
		{"no time", name, strings.Replace(string(data), `"at":"2026-12-11T14:30:00Z"`, `"at":"0001-01-01T00:00:00Z"`, 1), false},
		{"negative attempts", name, strings.Replace(string(data), "}", `,"attempts":-1}`, 1), false},
		{"not json", name, "kind: ask_waiting", false},
		{"too large", name, string(data) + strings.Repeat(" ", int(cfg.Limits.EventBytes)), false},
		{"bad channel name in done", name, strings.Replace(string(data), "}", `,"done":["a b"]}`, 1), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseEntry(cfg, tc.file, []byte(tc.data))
			if (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func FuzzParseEntry(f *testing.F) {
	cfg, err := DefaultConfig()
	if err != nil {
		f.Fatal(err)
	}
	ev, _ := NewEvent(cfg, &counterRand{}, time.Date(2026, 12, 11, 14, 30, 0, 0, time.UTC), KindSecretRedacted, "a.b", "p")
	good, _ := json.Marshal(Entry{Event: ev, Done: []string{"phone"}, Attempts: 2})
	f.Add(ev.ID+".json", good)
	f.Add("x.json", []byte(`{"id":"x","kind":"ask_waiting"}`))
	f.Add("", []byte(`{"kind":"\u0000"}`))
	fields := NewFields(cfg)
	f.Fuzz(func(t *testing.T, name string, data []byte) {
		e, err := ParseEntry(cfg, name, data)
		if err != nil {
			return
		}
		// Whatever passes must be exactly what the hook could have written.
		if !e.Kind.Valid() || fields.Rule(e.Rule) != e.Rule || fields.Project(e.Project) != e.Project || name != e.ID+".json" {
			t.Errorf("accepted an entry the filters would change: %+v", e)
		}
	})
}

func TestKeyedIDIsStable(t *testing.T) {
	at := newClock().Now()
	a, b, c := KeyedID(at, "approval-1"), KeyedID(at, "approval-1"), KeyedID(at, "approval-2")
	if a != b || a == c || !validID(a) {
		t.Errorf("ids: %s %s %s", a, b, c)
	}
}

func TestNewEventFailsWithoutRandom(t *testing.T) {
	if _, err := NewEvent(mustConfig(t), strings.NewReader(""), time.Now(), KindAskWaiting, "", ""); err == nil {
		t.Error("want an error from an empty random source")
	}
}
