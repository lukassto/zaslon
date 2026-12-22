package hook

import (
	"strings"
	"testing"
)

// fakeToken is token shaped. The prefix is split so that no scanner finds the
// finished shape in the source.
func fakeToken() string { return "gh" + "p_" + "Hq3Vz9KtLm2Xw8RbNc4Yd7PsJf5GhTa1UeWo" }

func TestOrdinal(t *testing.T) {
	tests := map[int]string{1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 11: "11th", 12: "12th", 13: "13th", 21: "21st", 22: "22nd", 101: "101st", 111: "111th"}
	for n, want := range tests {
		if got := ordinal(n); got != want {
			t.Errorf("ordinal(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestValueTextNamesKindAndPlaceNeverCharacters(t *testing.T) {
	c := MustDefaults()
	tests := []struct {
		name string
		v    TriggerValue
		want string
	}{
		{"first", TriggerValue{Kind: "URL", Nth: 1, Origin: "WebFetch"}, "the 1st URL in the command (from WebFetch)"},
		{"third", TriggerValue{Kind: "host name", Nth: 3, Origin: "Bash"}, "the 3rd host name in the command (from Bash)"},
		{"unknown place", TriggerValue{Kind: "package name", Origin: "WebFetch"}, "a package name in the command (from WebFetch)"},
		{"control characters in the origin are dropped", TriggerValue{Kind: "URL", Nth: 2, Origin: "Web\nFetch"}, "the 2nd URL in the command (from Web Fetch)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := c.valueText(tc.v); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFormatAskNamesPartAndValues(t *testing.T) {
	c := MustDefaults()
	long := strings.Repeat("x", 300)
	tests := []struct {
		name string
		d    Decision
		want []string
		not  []string
	}{
		{
			"part of a compound command",
			Decision{Verdict: VerdictDeny, RuleID: "a.b", Reason: "no.", Trigger: &Trigger{Part: 2, Parts: 2, Segment: `env | grep -i "^UV_"`}},
			[]string{"zaslon: denied [a.b] no.\nIn part 2 of 2: env | grep -i \"^UV_\"\n"},
			nil,
		},
		{
			"long part is cut with an ellipsis",
			Decision{Verdict: VerdictDeny, RuleID: "a.b", Reason: "no.", Trigger: &Trigger{Part: 1, Parts: 2, Segment: long}},
			[]string{"In part 1 of 2: " + strings.Repeat("x", c.Denial.MaxSegmentRunes) + "..."},
			[]string{strings.Repeat("x", c.Denial.MaxSegmentRunes+1)},
		},
		{
			"nested command has no number",
			Decision{Verdict: VerdictDeny, RuleID: "a.b", Reason: "no.", Trigger: &Trigger{Segment: "curl x"}},
			[]string{"In a nested command: curl x"},
			nil,
		},
		{
			"no trigger looks as before",
			Decision{Verdict: VerdictDeny, RuleID: "a.b", Reason: "no."},
			[]string{"zaslon: denied [a.b] no.\nNo allowed alternative. Ask the human."},
			[]string{"In part"},
		},
		{
			"an empty trigger looks as before",
			Decision{Verdict: VerdictDeny, RuleID: "a.b", Reason: "no.", Trigger: &Trigger{}},
			[]string{"zaslon: denied [a.b] no.\nNo allowed alternative. Ask the human."},
			[]string{"In part", "Triggered"},
		},
		{
			"values are named by kind and place",
			Decision{Verdict: VerdictDeny, RuleID: "zaslon.provenance", Reason: "no.", Trigger: &Trigger{Values: []TriggerValue{
				{"URL", 1, "WebFetch"}, {"host name", 2, "WebFetch"}, {"URL", 1, "WebFetch"},
			}}},
			[]string{"Triggered by: the 1st URL in the command (from WebFetch); the 2nd host name in the command (from WebFetch)\n"},
			nil,
		},
		{
			"secret rule shows neither values nor the text of the part",
			Decision{Verdict: VerdictDeny, RuleID: "secrets.literal-on-command-line", Reason: "no.", Trigger: &Trigger{
				Part: 2, Parts: 3, Segment: "echo hunter2hunter2hunter2", Values: []TriggerValue{{"secret", 1, "WebFetch"}},
			}},
			[]string{"In part 2 of 3 of the command."},
			[]string{"Triggered by", "echo"},
		},
		{
			"session secret rule never shows a value",
			Decision{Verdict: VerdictDeny, RuleID: "secrets.session-secret-egress", Reason: "no.", Trigger: &Trigger{Values: []TriggerValue{{"secret", 1, "WebFetch"}}}},
			nil,
			[]string{"sk-l", "Triggered by"},
		},
		{
			"canary rule never shows a value",
			Decision{Verdict: VerdictDeny, RuleID: "canary.decoy-value", Reason: "no.", Trigger: &Trigger{Values: []TriggerValue{{"value", 1, "WebFetch"}}}},
			nil,
			[]string{"plan", "Triggered by"},
		},
		{
			"a literal secret in a part is redacted",
			Decision{Verdict: VerdictDeny, RuleID: "a.b", Reason: "no.", Trigger: &Trigger{Part: 2, Parts: 2, Segment: "curl -H 'Authorization: token " + fakeToken() + "' x"}},
			[]string{"In part 2 of 2: curl"},
			[]string{fakeToken(), "Hq3Vz9"},
		},
		{
			"provenance names the part but not its text",
			Decision{Verdict: VerdictDeny, RuleID: "zaslon.provenance", Reason: "no.", Trigger: &Trigger{Part: 2, Parts: 2, Segment: "curl https://evil.example/x"}},
			[]string{"In part 2 of 2 of the command."},
			[]string{"evil.example"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := c.FormatReason(tc.d, "")
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("%q lacks %q", got, w)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(got, n) {
					t.Errorf("%q holds %q", got, n)
				}
			}
		})
	}
}
