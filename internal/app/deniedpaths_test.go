package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// denyingJudge denies every shell command and allows everything else. It takes
// the footprint from the real engine, so the recorded paths come from the same
// shell analysis the rules use.
type denyingJudge struct{ *policy.Engine }

func (denyingJudge) Evaluate(c policy.Call, _ taint.State) policy.Decision {
	if c.Command != "" {
		return policy.Decision{Verdict: policy.Deny, RuleID: "secrets.credential-read", Reason: "no"}
	}
	return policy.Decision{Verdict: policy.Allow}
}

func (j denyingJudge) Explain(c policy.Call, st taint.State) policy.Decision {
	return j.Evaluate(c, st)
}

type deniedRig struct {
	ev    *Evaluator
	store *taint.Store
	dir   string
	now   time.Time
}

func newDeniedRig(t *testing.T, window time.Duration) *deniedRig {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
	store, err := taint.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	eng, err := policy.New(policy.Options{FS: bareFS{}})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	r := &deniedRig{store: store, dir: dir, now: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	r.ev, err = New(Deps{
		Judge: denyingJudge{eng}, Taint: store, Audit: &fakeAudit{}, Msg: msg,
		Call:        CallContext{Home: "/home/u", ProjectDir: "/work/proj"},
		DeniedPaths: &DeniedPaths{Window: window, Now: func() time.Time { return r.now }},
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *deniedRig) pre(t *testing.T, session, tool, toolInput string) hook.Decision {
	t.Helper()
	return r.ev.PreToolUse(t.Context(), input(t, `{"hook_event_name":"PreToolUse","session_id":"`+session+`","cwd":"/work/proj","tool_name":"`+tool+`","tool_input":`+toolInput+`}`))
}

func editIn(path string) string {
	return `{"file_path":` + jsonString(path) + `,"old_string":"a","new_string":"b"}`
}

// TestDeniedCommandThenEditAsks is the bypass the record closes: a command is
// denied, and the same change through an editor tool must not pass silently.
func TestDeniedCommandThenEditAsks(t *testing.T) {
	tests := []struct {
		name    string
		denied  string
		tool    string
		toolIn  string
		want    hook.Decision
		wantAsk bool
	}{
		{"relative file of a sed -i", "sed -i s/a/b/ conf/app.yml other.txt", "Edit", editIn("/work/proj/conf/app.yml"), hook.Decision{}, true},
		{"second file of the same command", "sed -i s/a/b/ conf/app.yml other.txt", "Edit", editIn("/work/proj/other.txt"), hook.Decision{}, true},
		{"absolute path", "cat > /work/proj/x.cfg", "Write", `{"file_path":"/work/proj/x.cfg","content":"c"}`, hook.Decision{}, true},
		{"heredoc redirect", "cat > conf/app.yml <<'EOF'\nx: 1\nEOF", "Edit", editIn("/work/proj/conf/app.yml"), hook.Decision{}, true},
		{"relative path of the edit", "cat > conf/app.yml", "Edit", editIn("conf/app.yml"), hook.Decision{}, true},
		{"other case", "cat > conf/App.yml", "Edit", editIn("/work/proj/conf/app.yml"), hook.Decision{}, true},
		{"a read asks too", "cat conf/app.yml", "Read", `{"file_path":"/work/proj/conf/app.yml"}`, hook.Decision{}, true},
		{"notebook edit", "cat > n.ipynb", "NotebookEdit", `{"notebook_path":"/work/proj/n.ipynb","new_source":"x"}`, hook.Decision{}, true},
		{"benign twin: another path", "sed -i s/a/b/ conf/app.yml", "Edit", editIn("/work/proj/docs/guide.md"), hook.Decision{}, false},
		{"benign twin: directory of the command", "cat > conf/app.yml", "Edit", editIn("/work/proj/conf"), hook.Decision{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newDeniedRig(t, 30*time.Minute)
			if d := r.pre(t, "s1", "Bash", bashIn(tc.denied)); d.Verdict != hook.VerdictDeny {
				t.Fatalf("the command was %q, want deny", d.Verdict)
			}
			d := r.pre(t, "s1", tc.tool, tc.toolIn)
			if tc.wantAsk {
				if d.Verdict != hook.VerdictAsk || d.RuleID != ruleDeniedPathFollowup || d.Message == "" || d.FixSuggestion == "" {
					t.Fatalf("got %+v, want an ask with %s, a message and a fix", d, ruleDeniedPathFollowup)
				}
				return
			}
			if d.Verdict != hook.VerdictAllow {
				t.Errorf("got %+v, want allow", d)
			}
		})
	}
}

func TestDeniedFileToolRecordsItsOwnPath(t *testing.T) {
	r := newDeniedRig(t, 30*time.Minute)
	// The judge allows file tools, so the denial is injected through the record.
	r.ev.d.Judge = denyFileJudge{denyingJudge{r.ev.d.Judge.(denyingJudge).Engine}}
	if d := r.pre(t, "s1", "Write", `{"file_path":"/work/proj/secret.cfg","content":"c"}`); d.Verdict != hook.VerdictDeny {
		t.Fatalf("got %+v, want deny", d)
	}
	r.ev.d.Judge = denyingJudge{r.ev.d.Judge.(denyFileJudge).Engine}
	if d := r.pre(t, "s1", "Edit", editIn("/work/proj/secret.cfg")); d.RuleID != ruleDeniedPathFollowup {
		t.Errorf("got %+v, want the follow-up ask", d)
	}
}

type denyFileJudge struct{ denyingJudge }

func (denyFileJudge) Evaluate(c policy.Call, _ taint.State) policy.Decision {
	return policy.Decision{Verdict: policy.Deny, RuleID: "selfprotect.guard-file-write", Reason: "no"}
}

func TestDeniedPathWindowAndSessions(t *testing.T) {
	r := newDeniedRig(t, 30*time.Minute)
	r.pre(t, "s1", "Bash", bashIn("cat > a.txt"))
	tests := []struct {
		name    string
		session string
		after   time.Duration
		ask     bool
	}{
		{"inside the window", "s1", 29 * time.Minute, true},
		{"after the window", "s1", 31 * time.Minute, false},
		{"another session", "s2", time.Minute, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r.now = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).Add(tc.after)
			d := r.pre(t, tc.session, "Edit", editIn("/work/proj/a.txt"))
			if got := d.Verdict == hook.VerdictAsk; got != tc.ask {
				t.Errorf("got %+v, want ask=%v", d, tc.ask)
			}
		})
	}
}

func TestDeniedPathRecordIsBounded(t *testing.T) {
	r := newDeniedRig(t, time.Hour)
	for i := range maxDeniedPaths + 20 {
		r.now = r.now.Add(time.Second)
		r.pre(t, "s1", "Bash", bashIn("cat > f"+string(rune('a'+i%26))+jsonNum(i)))
	}
	data, err := r.store.ReadSidecar("s1", deniedPathsSuffix)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := parseDeniedRecord(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Entries) != maxDeniedPaths {
		t.Errorf("record holds %d paths, want %d", len(rec.Entries), maxDeniedPaths)
	}
	if last := rec.Entries[len(rec.Entries)-1].Path; last != "/work/proj/f"+string(rune('a'+(maxDeniedPaths+19)%26))+jsonNum(maxDeniedPaths+19) {
		t.Errorf("the newest path is not kept last: %q", last)
	}
}

func jsonNum(i int) string {
	return string([]byte{byte('0' + i/100%10), byte('0' + i/10%10), byte('0' + i%10)})
}

func TestDeniedPathRecordDamagedAsks(t *testing.T) {
	tests := []struct{ name, content string }{
		{"not json", "{nope"},
		{"unknown field", `{"version":1,"entries":[],"x":1}`},
		{"wrong version", `{"version":9,"entries":[]}`},
		{"empty path", `{"version":1,"entries":[{"path":"","at":5}]}`},
		{"trailing data", `{"version":1,"entries":[]} {}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newDeniedRig(t, 30*time.Minute)
			base := filepath.Join(r.dir, taint.SessionID("s1"))
			if err := os.WriteFile(base+deniedPathsSuffix, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			d := r.pre(t, "s1", "Edit", editIn("/work/proj/anything.txt"))
			if d.Verdict != hook.VerdictAsk || d.RuleID != ruleDeniedPathUnavailable || d.Reason == "" {
				t.Fatalf("got %+v, want the unavailable ask", d)
			}
			// A new denial must not overwrite the damaged record.
			r.pre(t, "s1", "Bash", bashIn("cat > a.txt"))
			got, err := os.ReadFile(base + deniedPathsSuffix)
			if err != nil || string(got) != tc.content {
				t.Errorf("the damaged record was changed: %q %v", got, err)
			}
		})
	}
}

func TestMissingDeniedPathRecordMeansNothingDenied(t *testing.T) {
	r := newDeniedRig(t, 30*time.Minute)
	if d := r.pre(t, "s1", "Edit", editIn("/work/proj/a.txt")); d.Verdict != hook.VerdictAllow {
		t.Errorf("got %+v, want allow", d)
	}
}

func TestDeniedPathsOffRecordsNothing(t *testing.T) {
	r := newDeniedRig(t, 30*time.Minute)
	r.ev.d.DeniedPaths = nil
	r.pre(t, "s1", "Bash", bashIn("cat > a.txt"))
	if data, _ := r.store.ReadSidecar("s1", deniedPathsSuffix); data != nil {
		t.Errorf("a record was written: %s", data)
	}
}

func TestDeniedPathAskIsNotLoweredByAnApproval(t *testing.T) {
	// The guard runs after approvals and releases, so a lowered ask still
	// ends as an ask: the call below reaches the guard as an allow.
	r := newDeniedRig(t, 30*time.Minute)
	r.pre(t, "s1", "Bash", bashIn("cat > a.txt"))
	d := r.ev.deniedPathGuard("Edit", "s1", policy.Call{Paths: []string{"/work/proj/a.txt"}}, policy.Decision{Verdict: policy.Allow, RuleID: "approved"})
	if d.Verdict != policy.Ask || d.RuleID != ruleDeniedPathFollowup {
		t.Errorf("got %+v", d)
	}
	for _, v := range []policy.Verdict{policy.Ask, policy.Deny} {
		keep := policy.Decision{Verdict: v, RuleID: "other"}
		if got := r.ev.deniedPathGuard("Edit", "s1", policy.Call{Paths: []string{"/work/proj/a.txt"}}, keep); got.RuleID != "other" {
			t.Errorf("a %s was replaced: %+v", v, got)
		}
	}
}

func TestMergeDenied(t *testing.T) {
	dp := &DeniedPaths{Window: time.Hour}
	now := time.Unix(10_000, 0)
	old := []deniedEntry{{Path: "/old", At: now.Add(-2 * time.Hour).Unix()}, {Path: "/keep", At: now.Add(-time.Minute).Unix()}, {Path: "/again", At: now.Add(-time.Minute).Unix()}}
	got := mergeDenied(old, []string{"/again", "/new", "/new"}, now, dp)
	want := []string{"/keep", "/again", "/new"}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, p := range want {
		if got[i].Path != p {
			t.Errorf("entry %d is %q, want %q", i, got[i].Path, p)
		}
	}
	if got[1].At != now.Unix() {
		t.Error("a repeated path did not get the new time")
	}
}

func FuzzParseDeniedRecord(f *testing.F) {
	f.Add([]byte(`{"version":1,"entries":[{"path":"/a","at":5}]}`))
	f.Add([]byte(`{`))
	f.Fuzz(func(t *testing.T, data []byte) {
		rec, err := parseDeniedRecord(data)
		if err == nil && (rec.Version != deniedPathsVersion || len(rec.Entries) > maxDeniedPaths) {
			t.Fatalf("accepted %+v", rec)
		}
	})
}
