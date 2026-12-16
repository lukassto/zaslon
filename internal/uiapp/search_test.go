package uiapp

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/uiapi"
)

func TestSessionsAnswerWithTheCursorAndTheTotal(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	got, err := r.b.Sessions(context.Background(), uiapi.Query{"limit": "2", "cursor": "9"})
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "SessionList", got)
	if _, err := r.b.Sessions(context.Background(), uiapi.Query{"cursor": "-1"}); code(err) != uiapi.CodeBadRequest {
		t.Fatalf("%v", err)
	}
}

func TestExportIsPreparedBeforeItWrites(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	cases := []struct {
		name       string
		q          uiapi.Query
		wantType   string
		wantName   string
		wantHeader string
	}{
		{"default is JSON lines", uiapi.Query{"verdict": "deny"}, "application/x-ndjson", "zaslon-activity.jsonl", ""},
		{"csv", uiapi.Query{"format": "csv", "since": "2026-12-01T00:00:00Z"}, "text/csv; charset=utf-8", "zaslon-activity.csv", "id,time,session,event,tool,verdict"},
	}
	for _, tc := range cases {
		job, err := r.b.Export(ctx, tc.q)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if job.ContentType != tc.wantType || job.Filename != tc.wantName || job.Truncated || job.Total != 0 {
			t.Errorf("%s: %+v", tc.name, job)
		}
		var buf bytes.Buffer
		if err := job.Write(ctx, &buf); err != nil || !strings.HasPrefix(buf.String(), tc.wantHeader) {
			t.Errorf("%s: %v %q", tc.name, err, buf.String())
		}
	}
	for name, q := range map[string]uiapi.Query{
		"unknown format": {"format": "xml"},
		"bad time":       {"since": "yesterday"},
	} {
		if _, err := r.b.Export(ctx, q); code(err) != uiapi.CodeBadRequest {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSearchTermsAreLowerCaseWordsOfEnoughBytes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want []string
	}{
		{"Kubernetes  Secrets!", []string{"kubernetes", "secrets"}},
		{"a b cd", []string{"cd"}},
		{"cat .env.production", []string{"cat", ".env.production"}},
		{"git-push, force_push", []string{"git-push", "force_push"}},
		{"  ", nil},
	}
	for _, tc := range cases {
		if got := searchTerms(tc.in, 2); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestExpandTermsAddsSynonymsOnceAndDoesNotFollowThem(t *testing.T) {
	t.Parallel()
	syn := map[string][]string{"kubernetes": {"kubectl", "k8s"}, "k8s": {"kubectl", "kubernetes"}, "kubectl": {"never-followed"}}
	got := expandTerms([]string{"kubernetes", "k8s"}, syn)
	want := []searchWord{{"kubernetes", ""}, {"k8s", ""}, {"kubectl", "kubernetes"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

func TestRankRulesScoreTypedWordsAboveSynonymsAndKeepTheListOrder(t *testing.T) {
	t.Parallel()
	rules := []uiapi.RuleInfo{
		{ID: "a.synonym-only", Summary: "talks about kubectl"},
		{ID: "b.typed", Summary: "talks about kubernetes"},
		{ID: "c.nothing", Summary: "unrelated"},
		{ID: "d.synonym-only", Summary: "talks about kubectl too"},
		{ID: "e.both", Summary: "kubernetes and kubectl", Pack: "k8s"},
	}
	words := expandTerms([]string{"kubernetes"}, map[string][]string{"kubernetes": {"kubectl", "k8s"}})
	ranked := rankRules(words, rules)
	ids := make([]string, 0, len(ranked))
	for _, m := range ranked {
		ids = append(ids, m.Rule.ID)
	}
	if want := []string{"e.both", "b.typed", "a.synonym-only", "d.synonym-only"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("%v, want %v", ids, want)
	}
}

// seedSearchLog is a log with calls that the pinned questions find.
func seedSearchLog(r *rig) {
	var entries []audit.Entry
	for i := 0; i < 5; i++ {
		entries = append(entries, audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "cloud.kubectl-delete-secret", Session: "kube-1", Preview: "kubectl get secret db-creds -o yaml"})
	}
	entries = append(entries,
		audit.Entry{Tool: "Bash", Verdict: "deny", Rule: "secrets.credential-read", Session: "cloud-1", Preview: "cat ~/.aws/credentials"},
		audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "fs.read-only", Session: "plain-1", Preview: "ls src"},
	)
	r.seedAudit(entries...)
}

// TestSearchGivesWhatTheSearchPageShowedBefore pins the cases that the page's
// own ranking used to cover: rules first with the reason, groups by session,
// nothing for words that match nothing.
func TestSearchGivesWhatTheSearchPageShowedBefore(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	seedSearchLog(r)
	ctx := context.Background()

	byRule, err := r.b.Search(ctx, uiapi.Query{"q": "kubernetes secrets"})
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "SearchResults", byRule)
	var k8s *uiapi.SearchGroup
	for i, g := range byRule.Groups {
		if g.Key == "cloud.kubectl-delete-secret" {
			k8s = &byRule.Groups[i]
		}
		if g.Kind != "rule" || g.Rule == nil || g.Session != nil || len(g.Matched) == 0 || len(g.Matched) > 3 {
			t.Errorf("a rule group is malformed: %+v", g)
		}
	}
	if k8s == nil || byRule.Rules < len(byRule.Groups) || byRule.TotalGroups != byRule.Rules {
		t.Fatalf("the rule that holds the words is missing: %+v", byRule)
	}
	if k8s.Count != 5 || len(k8s.Items) != 3 || k8s.Rule.Summary == "" || k8s.Rule.Source != "builtin" {
		t.Errorf("the group counts the calls of the rule and shows the newest three: %+v", k8s)
	}
	if want := []uiapi.SearchMatch{{Term: "kubernetes"}, {Term: "secrets"}, {Term: "kubectl", Via: "kubernetes"}}; !reflect.DeepEqual(k8s.Matched, want) {
		t.Errorf("the words that matched, typed ones first and the synonym with its source: %+v", k8s.Matched)
	}
	if byRule.Groups[0].Key != k8s.Key {
		t.Errorf("the rule with the most matching words comes first: %s", byRule.Groups[0].Key)
	}

	bySession, err := r.b.Search(ctx, uiapi.Query{"q": "kubernetes", "group": "session"})
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "SearchResults", bySession)
	if len(bySession.Groups) != 1 || bySession.Groups[0].Count != 5 || bySession.Groups[0].Session == nil || bySession.Groups[0].Session.Calls != 5 || len(bySession.Groups[0].Items) != 4 {
		t.Fatalf("one session holds kubectl calls, the synonym of kubernetes: %+v", bySession)
	}

	for _, q := range []string{"zzzz-nothing", "", "  ", "a"} {
		for _, group := range []string{"rule", "session"} {
			got, err := r.b.Search(ctx, uiapi.Query{"q": q, "group": group})
			if err != nil || len(got.Groups) != 0 || got.NextCursor != "" || got.TotalGroups != 0 {
				t.Errorf("%q by %s: %v %+v", q, group, err, got)
			}
			r.validated(t, "SearchResults", got)
		}
	}
}

func TestSearchPagesThroughRuleAndSessionGroupsByCursor(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	seedSearchLog(r)
	ctx := context.Background()
	for _, tc := range []struct{ group, q string }{{"rule", "secrets"}, {"session", "secrets credentials kubernetes"}} {
		all, err := r.b.Search(ctx, uiapi.Query{"q": tc.q, "group": tc.group, "limit": "500"})
		if err != nil || len(all.Groups) < 2 || all.NextCursor != "" {
			t.Fatalf("%s: %+v %v", tc.group, all, err)
		}
		var keys []string
		q := uiapi.Query{"q": tc.q, "group": tc.group, "limit": "1"}
		for pages := 0; pages < 100; pages++ {
			got, err := r.b.Search(ctx, q)
			if err != nil || len(got.Groups) != 1 || got.TotalGroups != len(all.Groups) {
				t.Fatalf("%s page %d: %+v %v", tc.group, pages, got, err)
			}
			r.validated(t, "SearchResults", got)
			keys = append(keys, got.Groups[0].Key)
			if got.NextCursor == "" {
				break
			}
			q["cursor"] = got.NextCursor
		}
		var want []string
		for _, g := range all.Groups {
			want = append(want, g.Key)
		}
		if !reflect.DeepEqual(keys, want) {
			t.Errorf("%s: pages give %v, one request gives %v", tc.group, keys, want)
		}
	}
	for name, q := range map[string]uiapi.Query{
		"unknown group": {"q": "git", "group": "tool"},
		"bad cursor":    {"q": "git", "cursor": "x"},
	} {
		if _, err := r.b.Search(ctx, q); code(err) != uiapi.CodeBadRequest {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSearchSynonymsComeFromTheConfiguration(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	got, err := r.b.SearchSynonyms(context.Background())
	if err != nil || !reflect.DeepEqual(got.Synonyms["kubernetes"], []string{"kubectl", "k8s", "kubeconfig"}) || len(got.Synonyms) < 8 {
		t.Fatalf("%+v %v", got, err)
	}
	r.validated(t, "SearchSynonyms", got)
}
