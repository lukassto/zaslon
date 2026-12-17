package uiapp

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/uiapi"
)

func seedProjectLog(r *rig) {
	r.seedAudit(
		audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "cloud.kubectl-delete-secret", Session: "kube-1", Project: "/work/app", Preview: "kubectl get secret a"},
		audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "cloud.kubectl-delete-secret", Session: "kube-2", Project: "/work/site", Preview: "kubectl get secret b"},
		audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "fs.read-only", Session: "kube-2", Project: "/work/site", Preview: "ls"},
	)
}

func TestProjectFiltersReachActivitySessionsSearchAndExport(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	seedProjectLog(r)
	ctx := context.Background()

	act, err := r.b.Activity(ctx, uiapi.Query{"project": "/work/site"})
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "ActivityList", act)
	if act.Total != 2 || len(act.Facets.Project) != 2 {
		t.Errorf("activity: total %d, project facet %+v", act.Total, act.Facets.Project)
	}

	ses, err := r.b.Sessions(ctx, uiapi.Query{"project": "/work/app"})
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "SessionList", ses)
	if ses.Total != 1 || len(ses.Items) != 1 || ses.Items[0].Projects[0] != "/work/app" {
		t.Errorf("sessions: %+v", ses)
	}

	byRule, err := r.b.Search(ctx, uiapi.Query{"q": "kubernetes", "project": "/work/app"})
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "SearchResults", byRule)
	for _, g := range byRule.Groups {
		if g.Key == "cloud.kubectl-delete-secret" && (g.Count != 1 || len(g.Items) != 1) {
			t.Errorf("the rule group counts only the project: %+v", g)
		}
	}
	bySession, err := r.b.Search(ctx, uiapi.Query{"q": "kubernetes", "group": "session", "project": "/work/site"})
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "SearchResults", bySession)
	if len(bySession.Groups) != 1 || bySession.Groups[0].Key == "" || bySession.TotalGroups != 1 {
		t.Errorf("session groups of the project: %+v", bySession)
	}

	job, err := r.b.Export(ctx, uiapi.Query{"project": "/work/app"})
	if err != nil || job.Total != 1 {
		t.Fatalf("%v %+v", err, job)
	}
	var buf bytes.Buffer
	if err := job.Write(ctx, &buf); err != nil || strings.Contains(buf.String(), "/work/site") || !strings.Contains(buf.String(), "/work/app") {
		t.Errorf("export: %v %q", err, buf.String())
	}
}
