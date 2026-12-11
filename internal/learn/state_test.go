package learn

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
)

func sampleSuggestion() Suggestion {
	return Suggestion{
		ID: "ab12cd34", Scope: approval.Scope{Kind: approval.KindRule, Value: rule}, Shape: shape, Project: proj, Ran: 3, Days: 3,
		First: now.AddDate(0, 0, -3), Last: now.AddDate(0, 0, -1), TTL: time.Hour, Learned: 336 * time.Hour,
	}
}

func TestDismissals(t *testing.T) {
	st := State{FS: &memState{files: map[string][]byte{}}, Path: "/s/learn-state.json"}
	s := sampleSuggestion()
	if h := st.Hidden(now); len(h) != 0 {
		t.Fatalf("hidden before any dismissal: %v", h)
	}
	if _, err := st.Dismiss(s, 0, now); err != nil {
		t.Fatal(err)
	}
	if !st.Hidden(now.AddDate(5, 0, 0))[s.ID] {
		t.Error("a dismissal without end ended")
	}
	if _, err := st.Dismiss(s, 48*time.Hour, now); err != nil {
		t.Fatal(err)
	}
	list, _ := st.Dismissals()
	if len(list) != 1 || list[0].Until == "" {
		t.Fatalf("the second dismissal did not replace the first: %+v", list)
	}
	if !st.Hidden(now.Add(47 * time.Hour))[s.ID] {
		t.Error("ended early")
	}
	if st.Hidden(now.Add(49 * time.Hour))[s.ID] {
		t.Error("did not end")
	}
	if err := st.Undismiss("nope"); !errors.Is(err, ErrNotDismissed) {
		t.Errorf("undismiss of an unknown id: %v", err)
	}
	if err := st.Undismiss(s.ID); err != nil {
		t.Fatal(err)
	}
	if len(st.Hidden(now)) != 0 {
		t.Error("undismiss kept it hidden")
	}
}

func TestDamagedStateHidesNothingAndRefusesWrites(t *testing.T) {
	for _, content := range []string{"garbage", `{"v":2,"dismissed":[]}`, `{"dismissed":[]}`} {
		ms := &memState{files: map[string][]byte{"/s": []byte(content)}}
		st := State{FS: ms, Path: "/s"}
		if len(st.Hidden(now)) != 0 {
			t.Errorf("%q hid something", content)
		}
		if _, err := st.Dismiss(sampleSuggestion(), 0, now); !errors.Is(err, ErrStateCorrupt) {
			t.Errorf("%q: dismiss wrote over a damaged file: %v", content, err)
		}
		if string(ms.files["/s"]) != content {
			t.Errorf("%q was changed", content)
		}
	}
}

func TestUnreadableUntilEndsTheDismissal(t *testing.T) {
	d := Dismissal{ID: "x", Until: "tomorrow"}
	if d.Active(now) {
		t.Error("an unreadable end kept the suggestion hidden")
	}
}

func TestDocAndSchemaShape(t *testing.T) {
	cfg, ac := testConfigs(t)
	doc := Doc(sampleSuggestion(), cfg, ac, "reason", "why")
	want := SuggestionDoc{
		ID: "ab12cd34", Rule: rule, Pack: "git", Shape: shape, Project: proj, Tool: "Bash", Runs: 3, DistinctDays: 3,
		FirstSeen: "2026-12-07T09:00:00Z", LastSeen: "2026-12-09T09:00:00Z", LifetimeSeconds: 1209600, Reason: "reason",
		WhySuggested: Why{Text: "why", MinRuns: 3, MinDays: 2, WindowDays: 30},
	}
	if !reflect.DeepEqual(doc, want) {
		t.Errorf("doc = %+v\nwant %+v", doc, want)
	}
	if ToolOf("WebFetch <url:example.com>") != "WebFetch" || ToolOf("") != "" {
		t.Error("ToolOf")
	}
}

// TestOutputsFitTheDocument keeps the encoders and the type that the JSON
// Schema is made from in step: every member an encoder can write exists in Document.
func TestOutputsFitTheDocument(t *testing.T) {
	members := func(v any) map[string]bool {
		raw, _ := json.Marshal(v)
		var m map[string]json.RawMessage
		_ = json.Unmarshal(raw, &m)
		out := map[string]bool{}
		for k := range m {
			out[k] = true
		}
		return out
	}
	full := members(Document{
		Schema: 1, Suggestions: []SuggestionDoc{{}}, Match: &SuggestionDoc{}, Dismissed: []DismissedDoc{{}}, Approvals: []ApprovalDoc{{}},
		Approval: &ApprovalDoc{}, DismissedOne: &DismissedDoc{}, Undismissed: "x", Error: &ErrorBody{},
	})
	for name, out := range map[string]any{
		"suggest": SuggestOut{}, "match": MatchOut{}, "list": ListOut{}, "apply": ApplyOut{}, "dismiss": DismissOut{}, "undismiss": UndismissOut{}, "error": ErrorOut{},
	} {
		for k := range members(out) {
			if !full[k] {
				t.Errorf("%s writes %q, which Document lacks", name, k)
			}
		}
	}
	if got := string(mustJSON(MatchOut{Schema: Schema})); got != `{"schema":1,"match":null}` {
		t.Errorf("no match = %s", got)
	}
	if !strings.Contains(string(mustJSON(SuggestOut{Schema: Schema, Suggestions: []SuggestionDoc{}})), `"suggestions":[]`) {
		t.Error("an empty list must be [] and not null")
	}
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func TestUIConfigIsValidated(t *testing.T) {
	for _, bad := range []string{
		"ui:\n  max_applies_per_day: 0\n  match_budget_ms: 1\n  index_file: a\n  state_file: b\n",
		"ui:\n  max_applies_per_day: 1\n  match_budget_ms: 1\n  index_file: a\n  state_file: a\n",
		"ui:\n  max_applies_per_day: 1\n  match_budget_ms: 1\n  index_file: ../a\n  state_file: b\n",
	} {
		doc := "min_count: 3\nmin_distinct_days: 2\nwindow_days: 30\nmax_suggestions: 10\nid_length: 8\nimprove:\n  min_count: 5\n  min_distinct_days: 2\n" + bad
		if _, err := ParseConfig([]byte(doc)); err == nil {
			t.Errorf("accepted:\n%s", bad)
		}
	}
}
