package learn

import (
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
)

func TestSnippet(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	mk := func(shape string) Suggestion {
		return Suggestion{
			ID: "abcd1234", Scope: approval.Scope{Kind: approval.KindRule, Value: "git.push"}, Shape: shape, Project: "/w/p",
			Ran: 4, Days: 3, First: now.AddDate(0, 0, -5), Last: now, TTL: 720 * time.Hour,
		}
	}
	tests := []struct {
		name, shape string
		want        []string
		ok          bool
	}{
		{"plain command", "Bash git reset --hard", []string{`exact: ["git", "reset", "--hard"]`, "id: user.allow-learned-abcd1234", `expires: "2027-01-01T00:00:00Z"`, "every project", "auto-approves", `- "git reset --hard zaslon-extra-argument"`}, true},
		{"placeholder", "Bash git push --force origin <arg>", nil, false},
		{"url placeholder", "Bash curl <url:example.com>", nil, false},
		{"other tool", "WebFetch <url:example.com>", nil, false},
		{"empty", "Bash ", nil, false},
	}
	for _, tt := range tests {
		got, ok := Snippet(mk(tt.shape), now)
		if ok != tt.ok {
			t.Errorf("%s: ok = %v", tt.name, ok)
			continue
		}
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: missing %q in\n%s", tt.name, w, got)
			}
		}
	}
}
