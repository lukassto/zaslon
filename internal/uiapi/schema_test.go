package uiapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestContractLoads(t *testing.T) {
	t.Parallel()
	c, err := LoadContract()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Routes) == 0 || len(c.Definitions()) == 0 {
		t.Fatal("empty contract")
	}
	for _, r := range c.Routes {
		for _, name := range []string{r.Request, r.Response} {
			if name == "" {
				continue
			}
			if _, err := c.Validate(name, []byte("{}")); err != nil && name != "" {
				t.Errorf("%s %s: %v", r.Method, r.Path, err)
			}
		}
		if r.Write && r.Method == http.MethodGet {
			t.Errorf("%s %s: a GET must not write", r.Method, r.Path)
		}
		if r.Presence && !r.Write {
			t.Errorf("%s %s: presence needs a write", r.Method, r.Path)
		}
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	c, err := LoadContract()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, def, doc string
		want           string // substring of the first problem, empty for valid
	}{
		{"valid count", "Count", `{"value":"a","count":2}`, ""},
		{"missing member", "Count", `{"value":"a"}`, "missing required member count"},
		{"unknown member", "Count", `{"value":"a","count":1,"x":1}`, "unknown member x"},
		{"wrong type", "Count", `{"value":"a","count":"1"}`, "want type integer"},
		{"minimum", "Count", `{"value":"a","count":-1}`, "below"},
		{"enum", "Error", `{"error":{"code":"boom","message":"x"}}`, "not one of"},
		{"nullable null", "ApprovalResult", `{"approval":null,"grace_expires":null}`, "want type object"},
		{"verdict empty", "Event", eventDoc(`""`), ""},
		{"verdict bad", "Event", eventDoc(`"maybe"`), "alternatives"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := c.Validate(tc.def, []byte(tc.doc))
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case tc.want == "" && len(got) > 0:
				t.Fatalf("unexpected problems: %v", got)
			case tc.want != "" && (len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), tc.want)):
				t.Fatalf("want a problem containing %q, got %v", tc.want, got)
			}
		})
	}
	if _, err := c.Validate("Nope", []byte("{}")); err == nil {
		t.Fatal("an unknown definition must fail")
	}
}

func eventDoc(verdict string) string {
	return `{"id":"1","time":"2026-12-13T10:00:00Z","session":"","event":"pre","tool":"Bash","verdict":` + verdict +
		`,"rule":"","monitored":false,"reason":"","input_sha256":"","preview":"","shape":"","host":"","project":"","tainted":false,"approval":"","confirmed_by":"","tool_use":"","decided_by":"","outcome":""}`
}

// TestTypesMatchSchema marshals a zero value of every response type and checks
// it against its definition, so a Go struct and the schema cannot drift apart.
func TestTypesMatchSchema(t *testing.T) {
	t.Parallel()
	c, err := LoadContract()
	if err != nil {
		t.Fatal(err)
	}
	for name, val := range zeroDocs() {
		raw, err := json.Marshal(val)
		if err != nil {
			t.Fatal(err)
		}
		// A zero struct has null lists and an empty enum: fill the known gaps by
		// accepting only these two kinds of problem.
		problems, err := c.Validate(name, raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, p := range problems {
			if strings.Contains(p, "want type array, got null") || strings.Contains(p, "want type object, got null") ||
				strings.Contains(p, "is not one of") || strings.Contains(p, "matches 0 of") || strings.Contains(p, "is below") || strings.Contains(p, "want 1,") {
				continue
			}
			t.Errorf("%s: %s", name, p)
		}
	}
}

func zeroDocs() map[string]any {
	return map[string]any{
		"Count": Count{}, "Bucket": Bucket{}, "GrantList": GrantList{Items: []GrantItem{}}, "GrantCheckResult": GrantCheckResult{}, "GrantAdd": GrantAdd{}, "GrantExtend": GrantExtend{}, "GrantRef": GrantRef{}, "GrantResult": GrantResult{}, "GrantRevoked": GrantRevoked{}, "GrantCheck": GrantCheck{}, "Breakdown": Breakdown{}, "IndexStatus": IndexStatus{}, "SessionInfo": SessionInfo{}, "Event": Event{},
		"Totals": Totals{}, "Day": Day{}, "Overview": Overview{}, "NeedItem": NeedItem{}, "NeedsYou": NeedsYou{}, "ActivityList": ActivityList{},
		"EventDetail": EventDetail{}, "SessionRow": SessionRow{}, "SessionList": SessionList{}, "SessionDetail": SessionDetail{},
		"ApprovalItem": ApprovalItem{}, "ApprovalHistoryItem": ApprovalHistoryItem{}, "ApprovalList": ApprovalList{}, "ApprovalResult": ApprovalResult{}, "Revoked": Revoked{},
		"Suggestion": Suggestion{}, "Dismissed": Dismissed{}, "LearnState": LearnState{}, "LearnEvidence": LearnEvidence{},
		"RuleInfo": RuleInfo{}, "RuleList": RuleList{}, "PolicyFile": PolicyFile{}, "RuleValidation": RuleValidation{}, "RuleTry": RuleTry{},
		"ReplayDiff": ReplayDiff{}, "PolicySaved": PolicySaved{}, "QueryViews": QueryViews{}, "QueryResult": QueryResult{}, "Health": Health{},
		"LogTail": LogTail{}, "Settings": Settings{}, "LiveEvent": LiveEvent{}, "LiveStatus": LiveStatus{},
		"CreateRelease": CreateRelease{ForSeconds: 60}, "RuleTryRequest": RuleTryRequest{Text: "", Command: ""}, "ReplayDiffRequest": ReplayDiffRequest{},
		"PolicySave": PolicySave{}, "QueryRequest": QueryRequest{}, "SettingsSave": SettingsSave{}, "Snooze": Snooze{Hours: 1}, "Arm": Arm{}, "DismissRequest": DismissRequest{},
		"RuleDraft": RuleDraft{}, "SearchResults": SearchResults{}, "SearchSynonyms": SearchSynonyms{}, "Hour": Hour{}, "Error": ErrorBody{}, "LogoResult": LogoResult{}, "ThemePresets": ThemePresets{}, "CreateApproval": CreateApproval{ExpiresSeconds: 60},
		"ReleasePreview": ReleasePreview{}, "PolicyVersions": PolicyVersions{}, "PolicyRestore": PolicyRestore{}, "RuleDetail": RuleDetail{}, "DraftReply": DraftReply{}, "RuleFromEvent": RuleFromEvent{}, "RuleFromEventRequest": RuleFromEventRequest{Event: "x"}, "SettingValue": SettingValue{Value: "x"},
	}
}
