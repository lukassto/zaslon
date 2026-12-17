package uiapp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

func TestLaterChecksTheItemTheTimeAndTheFile(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.learnReplies()
	ctx := context.Background()
	maxHours := r.b.cfg.Needs.MaxSnoozeHours
	cases := []struct {
		name  string
		id    string
		hours int
		code  string
	}{
		{"an id that waits for nobody", "learn:nope", 2, uiapi.CodeNotFound},
		{"a path like id", "../../etc/passwd", 2, uiapi.CodeNotFound},
		{"an empty id", "", 2, uiapi.CodeNotFound},
		{"more hours than allowed", "learn:s1", maxHours + 1, uiapi.CodeBadRequest},
		{"a number that would overflow a duration", "learn:s1", 1 << 60, uiapi.CodeBadRequest},
	}
	for _, c := range cases {
		_, err := r.b.Later(ctx, actor(), c.id, c.hours)
		if uiapi.HTTPStatus(err) == 0 || uiapi.Body(err).Error.Code != c.code {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if raw, err := r.b.deps.Files.ReadFile(r.b.needsPath()); err == nil {
		t.Fatalf("a refused call wrote the state file: %s", raw)
	}
	// The longest time that is allowed works, a negative or zero value takes the default.
	if got, err := r.b.Later(ctx, actor(), "learn:s1", maxHours); err != nil || got.Snoozed != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := r.b.Later(ctx, actor(), "learn:s1", -5); err != nil {
		t.Fatal(err)
	}
	var st needsState
	raw, _ := r.b.deps.Files.ReadFile(r.b.needsPath())
	_ = json.Unmarshal(raw, &st)
	until, _ := time.Parse(time.RFC3339, st.Snoozed["learn:s1"])
	if d := until.Sub(now); d != time.Duration(r.b.cfg.Needs.DefaultSnoozeHours)*time.Hour {
		t.Errorf("the default time is %v", d)
	}
}

func TestLaterPrunesTheFile(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.learnReplies()
	old := now.Add(-time.Hour).UTC().Format(time.RFC3339)
	future := now.Add(time.Hour).UTC().Format(time.RFC3339)
	seed := needsState{Snoozed: map[string]string{"expired": old, "gone": future, "learn:s1": old}}
	raw, _ := json.Marshal(seed)
	if err := r.b.deps.Files.WriteFile(r.b.needsPath(), raw, r.b.cfg.PolicyFileMode); err != nil {
		t.Fatal(err)
	}
	if _, err := r.b.Later(context.Background(), actor(), "learn:s1", 1); err != nil {
		t.Fatal(err)
	}
	raw, _ = r.b.deps.Files.ReadFile(r.b.needsPath())
	if strings.Contains(string(raw), "expired") || strings.Contains(string(raw), "gone") || !strings.Contains(string(raw), "learn:s1") {
		t.Fatalf("the file keeps what hides nothing: %s", raw)
	}
}
