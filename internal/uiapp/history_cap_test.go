package uiapp

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

func TestPolicyHistoryIsCapped(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.b.cfg.PolicyHistoryMax = 3
	r.files.m["/cfg/policy.yml"] = []byte("version: 1\nrules: []\n")
	ctx := context.Background()
	for i := 0; i < 6; i++ {
		cur, _ := r.b.PolicyFile(ctx)
		r.b.deps.Now = func() time.Time { return now.Add(time.Duration(i) * time.Minute) }
		text := fmt.Sprintf("version: 1\nrules: []\n# save %d\n", i)
		if _, err := r.b.SavePolicy(ctx, actor(), uiapi.PolicySave{Text: text, BaseHash: cur.Hash}); err != nil {
			t.Fatal(err)
		}
	}
	names, _ := r.files.List(filepath.Join("/cfg", historyDir))
	if len(names) != 3 {
		t.Fatalf("%d versions kept: %v", len(names), names)
	}
	// The newest versions stay: the saves of minutes 3, 4 and 5 are kept, the older ones went.
	vers, _ := r.b.PolicyVersions(ctx)
	want := now.Add(3 * time.Minute).UTC().Format(time.RFC3339)
	if len(vers.Items) != 3 || vers.Items[2].Time != want || vers.Items[0].Time <= vers.Items[2].Time {
		t.Fatalf("%+v, the oldest kept should be %s", vers.Items, want)
	}
}

func TestRestoreValidatesTheVersion(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	const old = "version: 1\nrules:\n  - id: user.old\n    verdict: deny\n    commands: [rm]\n    reason: no\n"
	hist := filepath.Join("/cfg", historyDir, "20261201T100000Z-abcd1234.yml")
	r.files.m[hist] = []byte(old)
	r.files.m["/cfg/policy.yml"] = []byte("version: 1\nrules: []\n")
	r.run.reply = func(c Cmd) (Result, error) {
		if slices.Contains(c.Args, "doctor") {
			return Result{Stdout: []byte(`{"results":[{"id":"zaslon.policy","status":"fail","detail":"unknown field in rule user.old","fix":""}]}`)}, nil
		}
		return Result{Stdout: []byte(`{"results":[]}`)}, nil
	}
	_, err := r.b.RestorePolicy(context.Background(), actor(), "20261201T100000Z-abcd1234")
	if code(err) != uiapi.CodeBadRequest {
		t.Fatalf("a version that no longer validates was restored: %v", err)
	}
	if string(r.files.m["/cfg/policy.yml"]) != "version: 1\nrules: []\n" || len(r.prover.asked) != 0 {
		t.Fatal("a refused restore changed the file or asked for presence")
	}
}
