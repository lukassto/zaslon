package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uidata"
	"github.com/lukassto/zaslon/internal/uilog"
)

type memFiles struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (f *memFiles) ReadFile(name string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b, ok := f.m[name]; ok {
		return b, nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (f *memFiles) WriteFile(name string, data []byte, _ fs.FileMode) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[name] = append([]byte(nil), data...)
	return nil
}

func (f *memFiles) Remove(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.m, name)
	return nil
}

func (f *memFiles) List(dir string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for k := range f.m {
		if filepath.Dir(k) == dir {
			out = append(out, filepath.Base(k))
		}
	}
	sort.Strings(out)
	return out, nil
}

type fakeRun struct {
	mu    sync.Mutex
	calls []Cmd
	reply func(Cmd) (Result, error)
}

func (r *fakeRun) Run(_ context.Context, c Cmd) (Result, error) {
	r.mu.Lock()
	r.calls = append(r.calls, c)
	r.mu.Unlock()
	return r.reply(c)
}

type fakeProver struct {
	asked []string
	err   error
	grace string
}

func (p *fakeProver) Prove(_ context.Context, who *uiapi.Actor, action string) error {
	p.asked = append(p.asked, action)
	if p.err == nil && p.grace != "" && who != nil {
		who.Grace.Set(p.grace, time.Date(2026, 12, 13, 10, 5, 0, 0, time.UTC))
	}
	return p.err
}

type rig struct {
	t          *testing.T
	b          *Backend
	files      *memFiles
	run        *fakeRun
	prover     *fakeProver
	store      *approval.Store
	audit      []string
	applyReply Result
}

var now = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

func newRig(t *testing.T) *rig {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	dcfg, _ := uidata.DefaultConfig()
	dir := t.TempDir()
	idx, err := uidata.Open(context.Background(), dcfg, filepath.Join(dir, "idx.sqlite"), filepath.Join(dir, "audit.jsonl"), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = idx.Close() })
	lcfg, _ := uilog.DefaultConfig()
	acfg, _ := approval.DefaultConfig()
	files := &memFiles{m: map[string][]byte{}}
	r := &rig{t: t, files: files, run: &fakeRun{}, prover: &fakeProver{}, store: approval.Open(files, "/state/approvals.json", acfg)}
	r.run.reply = func(Cmd) (Result, error) { return Result{Stdout: []byte(`{"results":[],"summary":{}}`)}, nil }
	r.b = New(cfg, Deps{
		Index: idx, Run: r.run, Prover: r.prover, Approvals: r.store, ApprovalCfg: acfg, Files: files, LogCfg: lcfg, Now: func() time.Time { return now }, Version: "9.9.9",
		Paths:   Paths{StateDir: "/state", AuditFile: filepath.Join(dir, "audit.jsonl"), ConfigDir: "/cfg", PolicyFile: "/cfg/policy.yml", LogFile: filepath.Join(dir, "zaslon.log")},
		TempDir: func(p string) (string, func(), error) { return t.TempDir(), func() {}, nil },
		Audit:   func(e string) error { r.audit = append(r.audit, e); return nil },
	})
	return r
}

func (r *rig) addApproval() approval.Approval {
	r.t.Helper()
	a, err := r.store.Add(approval.NewApproval{Scope: approval.Scope{Kind: "rule", Value: "git.reset-hard"}, Shape: "Bash git reset --hard <arg>", Project: approval.Project{Path: "/work/p"}, TTL: time.Hour}, now)
	if err != nil {
		r.t.Fatal(err)
	}
	return a
}

func actor() *uiapi.Actor { return &uiapi.Actor{Session: "abcd", Grace: &uiapi.Grace{}} }

func code(err error) string {
	var e *uiapi.Error
	if err != nil && asErr(err, &e) {
		return e.Code
	}
	return ""
}

func asErr(err error, target **uiapi.Error) bool {
	return errors.As(err, target)
}

const learnList = `{"schema":1,"suggestions":[{"id":"s1","rule":"git.reset-hard","pack":"git","shape":"Bash git reset --hard <arg>","project":"/work/p","tool":"Bash","runs":4,"distinct_days":3,
"first_seen":"2026-11-20T09:00:00Z","last_seen":"2026-12-08T09:00:00Z","suggested_lifetime_seconds":1209600,"reason":"ran 4 times","why_suggested":{"text":"t","min_runs":3,"min_distinct_days":2,"window_days":30}}],"dismissed":[],"approvals":[]}`

func (r *rig) learnReplies() {
	r.run.reply = func(c Cmd) (Result, error) {
		switch {
		case slices.Contains(c.Args, "--list"):
			return Result{Stdout: []byte(learnList)}, nil
		case slices.Contains(c.Args, "--apply"):
			return r.applyReply, nil
		}
		return Result{Stdout: []byte(`{"results":[]}`)}, nil
	}
}

func (r *rig) setApply(res Result) { r.applyReply = res }

func (r *rig) validated(t *testing.T, name string, v any) {
	t.Helper()
	c, err := uiapi.LoadContract()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(v)
	if problems, err := c.Validate(name, raw); err != nil || len(problems) > 0 {
		t.Errorf("%s does not match the contract: %v %v\n%s", name, err, problems, raw)
	}
}

func TestLearnAndNeeds(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.learnReplies()
	l, err := r.b.Learn(context.Background())
	if err != nil || len(l.Suggestions) != 1 || l.Suggestions[0].WhySuggested.MinRuns != 3 || l.Suggestions[0].SuggestedLifetimeSeconds != 1209600 {
		t.Fatalf("%+v %v", l, err)
	}
	r.validated(t, "LearnState", l)
	n, err := r.b.NeedsYou(context.Background())
	if err != nil || len(n.Items) != 1 || n.Items[0].Kind != "learn_suggestion" || n.Items[0].ID != "learn:s1" {
		t.Fatalf("%+v %v", n, err)
	}
	r.validated(t, "NeedsYou", n)
	later, err := r.b.Later(context.Background(), actor(), "learn:s1", 2)
	if err != nil || len(later.Items) != 0 || later.Snoozed != 1 {
		t.Fatalf("%+v %v", later, err)
	}
	// The snooze ends.
	r.b.deps.Now = func() time.Time { return now.Add(3 * time.Hour) }
	if again, _ := r.b.NeedsYou(context.Background()); len(again.Items) != 1 {
		t.Fatalf("the item did not come back: %+v", again)
	}
}

func TestApplyLearnPassesTheGraceWindow(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	a := r.addApproval()
	r.learnReplies()
	r.setApply(Result{Stdout: []byte(`{"schema":1,"approval":{"id":"` + a.ID + `"},"grace":{"token":"tok-1","expires":"2026-12-13T10:05:00Z"}}`)})
	who := actor()
	res, err := r.b.ApplyLearn(context.Background(), who, "s1")
	if err != nil || res.Approval.ID != a.ID || res.GraceExpires == nil {
		t.Fatalf("%+v %v", res, err)
	}
	r.validated(t, "ApprovalResult", res)
	first := r.run.calls[len(r.run.calls)-1]
	for _, want := range []string{"learn", "--apply", "s1", "--ui-confirmed", "--grace-fd", "3"} {
		if !slices.Contains(first.Args, want) {
			t.Errorf("arguments lack %q: %v", want, first.Args)
		}
	}
	if first.Fd3 == nil || *first.Fd3 != "" {
		t.Fatalf("the first call passes an empty descriptor, got %v", first.Fd3)
	}
	if tok, _ := who.Grace.Get(); tok != "tok-1" {
		t.Fatalf("the window was not kept: %q", tok)
	}
	if _, err := r.b.ApplyLearn(context.Background(), who, "s1"); err != nil {
		t.Fatal(err)
	}
	second := r.run.calls[len(r.run.calls)-1]
	if second.Fd3 == nil || *second.Fd3 != "tok-1" {
		t.Fatalf("the second call must hand over the token, got %v", second.Fd3)
	}
	for _, c := range r.run.calls {
		for _, a := range c.Args {
			if strings.Contains(a, "tok-1") {
				t.Fatalf("the token is on a command line: %v", c.Args)
			}
		}
		for _, e := range c.Env {
			if strings.Contains(e, "tok-1") {
				t.Fatalf("the token is in the environment: %v", c.Env)
			}
		}
	}
}

func TestGuardRefusalsBecomeAPIErrors(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"presence_required": uiapi.CodePresenceRequired, "presence_denied": uiapi.CodePresenceDenied, "refused_agent": uiapi.CodeRefused,
		"not_valid": uiapi.CodeConflict, "unknown_suggestion": uiapi.CodeNotFound, "rate_limited": uiapi.CodeRateLimited, "mystery": uiapi.CodeInternal,
	}
	for cli, want := range cases {
		t.Run(cli, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.learnReplies()
			r.setApply(Result{Stdout: []byte(`{"schema":1,"error":{"code":"` + cli + `","message":"m"}}`), Exit: 1})
			_, err := r.b.ApplyLearn(context.Background(), actor(), "s1")
			if code(err) != want {
				t.Fatalf("got %v, want %s", err, want)
			}
		})
	}
	r := newRig(t)
	r.run.reply = func(Cmd) (Result, error) { return Result{Exit: 3}, nil }
	if _, err := r.b.ApplyLearn(context.Background(), actor(), "s1"); code(err) != uiapi.CodeUnavailable {
		t.Fatalf("a crash without a document: %v", err)
	}
}

func TestReleaseAndRevoke(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	a := r.addApproval()
	r.run.reply = func(Cmd) (Result, error) {
		return Result{Stdout: []byte(`{"schema":1,"release":{"id":"` + a.ID + `","scope":"dir"}}`)}, nil
	}
	if _, err := r.b.CreateRelease(context.Background(), actor(), uiapi.CreateRelease{ForSeconds: 3600}); code(err) != uiapi.CodeBadRequest {
		t.Fatalf("no scope: %v", err)
	}
	if _, err := r.b.CreateRelease(context.Background(), actor(), uiapi.CreateRelease{Dir: "/a", Session: "x", ForSeconds: 3600}); code(err) != uiapi.CodeBadRequest {
		t.Fatalf("two scopes: %v", err)
	}
	res, err := r.b.CreateRelease(context.Background(), actor(), uiapi.CreateRelease{Dir: "/work", ForSeconds: 3600, Subagents: true})
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "ApprovalResult", res)
	got := r.run.calls[0].Args
	for _, want := range []string{"allow", "--ui-confirmed", "--dir", "/work", "--subagents", "--for", "3600s"} {
		if !slices.Contains(got, want) {
			t.Errorf("arguments lack %q: %v", want, got)
		}
	}
	if _, err := r.b.Revoke(context.Background(), actor(), "nope"); code(err) != uiapi.CodeNotFound {
		t.Fatalf("%v", err)
	}
	if out, err := r.b.Revoke(context.Background(), actor(), a.ID); err != nil || out.Revoked != a.ID {
		t.Fatalf("%v %v", out, err)
	}
	if list, _ := r.b.Approvals(context.Background(), false); len(list.Items) != 0 {
		t.Fatalf("still there: %+v", list)
	}
}

const draftOK = "version: 1\nrules:\n  - id: user.no-rm\n    verdict: deny\n    commands: [rm]\n    reason: no\n"

func TestSavePolicy(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.files.m["/cfg/policy.yml"] = []byte("version: 1\nrules: []\n")
	cur, _ := r.b.PolicyFile(context.Background())
	// A stale base hash is a conflict and asks nobody.
	if _, err := r.b.SavePolicy(context.Background(), actor(), uiapi.PolicySave{Text: draftOK, BaseHash: "stale"}); code(err) != uiapi.CodeConflict || len(r.prover.asked) != 0 {
		t.Fatalf("%v asked=%v", err, r.prover.asked)
	}
	// A draft that does not parse is refused before presence.
	if _, err := r.b.SavePolicy(context.Background(), actor(), uiapi.PolicySave{Text: "rules: [", BaseHash: cur.Hash}); code(err) != uiapi.CodeBadRequest || len(r.prover.asked) != 0 {
		t.Fatalf("%v", err)
	}
	// A declined prompt changes nothing.
	r.prover.err = uiapi.Fail(uiapi.CodePresenceDenied, "no")
	if _, err := r.b.SavePolicy(context.Background(), actor(), uiapi.PolicySave{Text: draftOK, BaseHash: cur.Hash}); code(err) != uiapi.CodePresenceDenied {
		t.Fatalf("%v", err)
	}
	if string(r.files.m["/cfg/policy.yml"]) != "version: 1\nrules: []\n" {
		t.Fatal("the file changed without a proof")
	}
	r.prover.err = nil
	out, err := r.b.SavePolicy(context.Background(), actor(), uiapi.PolicySave{Text: draftOK, BaseHash: cur.Hash})
	if err != nil || out.Backup == "" || out.Hash != hashOf([]byte(draftOK)) {
		t.Fatalf("%+v %v", out, err)
	}
	r.validated(t, "PolicySaved", out)
	if !slices.Contains(r.audit, "policy_save") {
		t.Fatalf("no audit entry: %v", r.audit)
	}
	vers, _ := r.b.PolicyVersions(context.Background())
	if len(vers.Items) != 1 {
		t.Fatalf("%+v", vers)
	}
	r.validated(t, "PolicyVersions", vers)
	// Restore brings the old text back and keeps the new one as a version.
	if _, err := r.b.RestorePolicy(context.Background(), actor(), vers.Items[0].ID); err != nil {
		t.Fatal(err)
	}
	if string(r.files.m["/cfg/policy.yml"]) != "version: 1\nrules: []\n" {
		t.Fatalf("restore wrote %q", r.files.m["/cfg/policy.yml"])
	}
	for _, bad := range []string{"../x", "a/b", "", "a.b"} {
		if _, err := r.b.RestorePolicy(context.Background(), actor(), bad); code(err) != uiapi.CodeBadRequest {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestDraftIsJudgedUnderATemporaryHome(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.files.m["/cfg/policy.yml"] = []byte("version: 1\nrules: []\n")
	r.run.reply = func(c Cmd) (Result, error) {
		if slices.Contains(c.Args, "explain") {
			if len(c.Env) == 1 && strings.HasPrefix(c.Env[0], "ZASLON_HOME=") {
				return Result{Stdout: []byte(`{"schema":1,"verdict":"deny","rule":"user.no-rm","reason":"r","message":"m"}`)}, nil
			}
			return Result{Stdout: []byte(`{"schema":1,"verdict":"ask","rule":"filesystem.rm","reason":"r","message":""}`)}, nil
		}
		return Result{Stdout: []byte(`{"results":[]}`)}, nil
	}
	got, err := r.b.TryRule(context.Background(), uiapi.RuleTryRequest{Text: draftOK, Command: "rm -rf x"})
	if err != nil || got.Verdict != "deny" || got.CurrentVerdict != "ask" || !got.Changed || len(got.Layers) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	r.validated(t, "RuleTry", got)
	if string(r.files.m["/cfg/policy.yml"]) != "version: 1\nrules: []\n" || len(r.prover.asked) != 0 {
		t.Fatal("a try changed the real file or asked for presence")
	}
	for _, c := range r.run.calls {
		for _, a := range c.Args {
			if strings.Contains(a, draftOK) {
				t.Fatalf("the draft is on a command line")
			}
		}
	}
}

func TestValidateRules(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bad, err := r.b.ValidateRules(context.Background(), "rules: [\n  - a")
	if err != nil || bad.OK || len(bad.Errors) == 0 {
		t.Fatalf("%+v %v", bad, err)
	}
	r.validated(t, "RuleValidation", bad)
	r.run.reply = func(Cmd) (Result, error) {
		return Result{Stdout: []byte(`{"results":[{"id":"zaslon.policy.files","status":"FAIL","detail":"user.x does not load"}]}`)}, nil
	}
	if v, _ := r.b.ValidateRules(context.Background(), draftOK); v.OK || len(v.Errors) != 1 || !strings.Contains(v.Errors[0].Message, "user.x") {
		t.Fatalf("%+v", v)
	}
	r.run.reply = func(Cmd) (Result, error) { return Result{Stdout: []byte(`{"results":[]}`)}, nil }
	if v, _ := r.b.ValidateRules(context.Background(), draftOK); !v.OK || v.Rules != 1 {
		t.Fatalf("%+v", v)
	}
}

func TestSettingsAndTheme(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	s, err := r.b.Settings(context.Background())
	if err != nil || s.IdleTimeoutMinutes != 30 || s.Fields["learn_min_runs"].Writable {
		t.Fatalf("%+v %v", s, err)
	}
	r.validated(t, "Settings", s)
	if s.About.ConfigDir != "/cfg" || s.About.PolicyFile != "/cfg/policy.yml" || s.About.Version != r.b.deps.Version {
		t.Fatalf("about must name the config places and the one version: %+v", s.About)
	}
	if _, err := r.b.SaveSettings(context.Background(), actor(), uiapi.SettingsSave{Fields: map[string]any{"learn_min_runs": 1}}); code(err) != uiapi.CodeRefused {
		t.Fatalf("a guard limit must not be written here: %v", err)
	}
	th := &uiapi.Theme{Mode: "dark", Density: "compact", Tokens: &uiapi.ModeTokens{Dark: map[string]string{"--c-accent": "#3346D3"}}}
	out, err := r.b.SaveSettings(context.Background(), actor(), uiapi.SettingsSave{IdleTimeoutMinutes: 10, Theme: th})
	if err != nil || out.IdleTimeoutMinutes != 10 || out.Theme.Mode != "dark" || len(r.prover.asked) != 1 {
		t.Fatalf("%+v %v asked=%v", out, err, r.prover.asked)
	}
	css, _ := r.b.ThemeCSS(context.Background())
	if !strings.Contains(css, ":root {") || !strings.Contains(css, "--c-accent: #3346D3;") {
		t.Fatalf("%s", css)
	}
}

// TestLanguageSetting covers the round trip of the language: default, save, a
// value the build does not offer, and a stale value in ui.yml.
func TestLanguageSetting(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := newRig(t)
	s, err := r.b.Settings(ctx)
	if err != nil || s.Language != "system" {
		t.Fatalf("default language: %+v %v", s, err)
	}
	for _, lang := range []string{"de", "ru", "en", "system"} {
		out, err := r.b.SaveSettings(ctx, actor(), uiapi.SettingsSave{Language: lang})
		if err != nil || out.Language != lang {
			t.Fatalf("save %q: %+v %v", lang, out, err)
		}
		r.validated(t, "Settings", out)
	}
	if _, err := r.b.SaveSettings(ctx, actor(), uiapi.SettingsSave{Language: "xx"}); code(err) != uiapi.CodeBadRequest {
		t.Fatalf("an unknown language must be refused: %v", err)
	}
	// A value saved by another build must not break the page.
	if err := r.b.writeYAML(r.b.cfg.SettingsFile, uiFile{Language: "xx"}); err != nil {
		t.Fatal(err)
	}
	if s, _ := r.b.Settings(ctx); s.Language != "system" {
		t.Fatalf("a stale language falls back to the default: %q", s.Language)
	}
}

func TestThemeIsChecked(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bad := []map[string]string{
		{"--c-accent": "url(https://evil.example/x.png)"},
		{"--c-accent": "red; } body { display: none"},
		{"--c-accent": "@import 'x'"},
		{"--not-a-token": "red"},
		{"--c-accent": strings.Repeat("a", 500)},
		{"--c-accent": "red/* x */"},
		{"--c-accent": "expression(1)"},
		{"--c-accent": "\\72ed"},
	}
	for _, tokens := range bad {
		err := r.b.checkTheme(uiapi.Theme{Tokens: &uiapi.ModeTokens{Dark: tokens}})
		if code(err) != uiapi.CodeBadRequest {
			t.Errorf("%v was accepted", tokens)
		}
	}
	for _, th := range []uiapi.Theme{{Mode: "neon"}, {Density: "huge"}, {Motion: "wild"}, {Preset: "nope"}, {AppName: strings.Repeat("x", 100)}} {
		if code(r.b.checkTheme(th)) != uiapi.CodeBadRequest {
			t.Errorf("%+v was accepted", th)
		}
	}
	if err := r.b.checkTheme(uiapi.Theme{Preset: "harbor-dark", Mode: "system"}); err != nil {
		t.Fatalf("%v", err)
	}
	// A theme file that is bad on disk gives an empty sheet, not a broken page.
	r.files.m["/cfg/theme.yml"] = []byte("tokens:\n  dark:\n    --c-accent: url(x)\n")
	if css, err := r.b.ThemeCSS(context.Background()); err != nil || strings.Contains(css, "url(") {
		t.Fatalf("%q %v", css, err)
	}
}

func TestSanitiseSVG(t *testing.T) {
	t.Parallel()
	good := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><defs><linearGradient id="g"><stop offset="0" stop-color="#fff"/></linearGradient></defs><path d="M0 0L10 10" fill="url(#g)"/></svg>`
	out, err := sanitiseSVG([]byte(good))
	if err != nil || !strings.Contains(string(out), "<path") || !strings.Contains(string(out), `fill="url(#g)"`) {
		t.Fatalf("%s %v", out, err)
	}
	bad := map[string]string{
		"script":          `<svg><script>alert(1)</script></svg>`,
		"event handler":   `<svg><rect onload="x()" width="1" height="1"/></svg>`,
		"link":            `<svg><a href="javascript:x()"><rect/></a></svg>`,
		"foreignObject":   `<svg><foreignObject><div/></foreignObject></svg>`,
		"image":           `<svg><image href="http://evil/x.png"/></svg>`,
		"style element":   `<svg><style>*{}</style></svg>`,
		"style attribute": `<svg><rect style="fill:red" width="1"/></svg>`,
		"external fill":   `<svg><rect fill="url(http://evil/x)" width="1"/></svg>`,
		"entity":          `<!DOCTYPE svg [<!ENTITY x "y">]><svg><title>&x;</title></svg>`,
		"processing":      `<?xml-stylesheet href="x"?><svg/>`,
		"not svg":         `<html><body/></html>`,
		"not xml":         `just text`,
		"empty":           ``,
		"data url":        `<svg><rect fill="data:text/html,x"/></svg>`,
	}
	for name, doc := range bad {
		if _, err := sanitiseSVG([]byte(doc)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestUploadLogo(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1"/></svg>`
	png := append([]byte("\x89PNG\r\n\x1a\n"), 1, 2, 3)
	if _, err := r.b.UploadLogo(context.Background(), actor(), "text/html", []byte("<script>")); code(err) != uiapi.CodeBadRequest {
		t.Fatalf("html: %v", err)
	}
	if _, err := r.b.UploadLogo(context.Background(), actor(), "image/png", []byte("not a png")); code(err) != uiapi.CodeBadRequest {
		t.Fatalf("a fake png: %v", err)
	}
	if _, err := r.b.UploadLogo(context.Background(), actor(), "image/svg+xml", []byte("<svg><script/></svg>")); code(err) != uiapi.CodeBadRequest || len(r.prover.asked) != 0 {
		t.Fatalf("a bad svg must be refused before asking: %v", err)
	}
	res, err := r.b.UploadLogo(context.Background(), actor(), "image/svg+xml", []byte(svg))
	if err != nil || !strings.HasPrefix(res.DataURL, "data:image/svg+xml;base64,") || len(r.prover.asked) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	r.validated(t, "LogoResult", res)
	if _, err := r.b.UploadLogo(context.Background(), actor(), "image/png", png); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(r.audit, "logo_save") {
		t.Fatalf("%v", r.audit)
	}
}

func TestCreateApproval(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	in := uiapi.CreateApproval{Shape: "Bash git reset --hard <arg>", Rule: "git.reset-hard", Project: "/work/p", ExpiresSeconds: 3600}
	for name, bad := range map[string]uiapi.CreateApproval{
		"no shape": {Rule: "x", Project: "/p", ExpiresSeconds: 60}, "rule and pack": {Shape: "s", Rule: "a", Pack: "b", Project: "/p", ExpiresSeconds: 60}, "no project": {Shape: "s", Rule: "a", ExpiresSeconds: 60},
	} {
		if _, err := r.b.CreateApproval(context.Background(), actor(), bad); code(err) != uiapi.CodeBadRequest {
			t.Errorf("%s: %v", name, err)
		}
	}
	r.prover.err = uiapi.Fail(uiapi.CodePresenceRequired, "x")
	if _, err := r.b.CreateApproval(context.Background(), actor(), in); code(err) != uiapi.CodePresenceRequired {
		t.Fatalf("%v", err)
	}
	if list, _ := r.b.Approvals(context.Background(), false); len(list.Items) != 0 {
		t.Fatal("an approval was made without the proof")
	}
	r.prover.err = nil
	res, err := r.b.CreateApproval(context.Background(), actor(), in)
	if err != nil || res.Approval.Kind != "typed" {
		t.Fatalf("%+v %v", res, err)
	}
	r.validated(t, "ApprovalResult", res)
}

func TestRulesList(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	l, err := r.b.Rules(context.Background())
	if err != nil || len(l.Rules) < 50 || len(l.Packs) < 5 {
		t.Fatalf("%d rules %d packs %v", len(l.Rules), len(l.Packs), err)
	}
	r.validated(t, "RuleList", l)
	d, err := r.b.RuleDetail(context.Background(), l.Rules[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "RuleDetail", d)
	if _, err := r.b.RuleDetail(context.Background(), "no.such.rule"); code(err) != uiapi.CodeNotFound {
		t.Fatalf("%v", err)
	}
}

func TestHealthAndLog(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.run.reply = func(Cmd) (Result, error) {
		return Result{Stdout: []byte(`{"results":[{"id":"a","status":"ok","detail":"fine"},{"id":"b","status":"warn","detail":"hm","fix":"do"},{"id":"c","status":"FAIL","detail":"bad"}]}`)}, nil
	}
	h, err := r.b.Health(context.Background())
	if err != nil || h.Summary.OK != 1 || h.Summary.Warn != 1 || h.Summary.Fail != 1 {
		t.Fatalf("%+v %v", h, err)
	}
	r.validated(t, "Health", h)
	tail, err := r.b.LogTail(context.Background(), uiapi.Query{})
	if err != nil || tail.Lines == nil {
		t.Fatalf("%+v %v", tail, err)
	}
	r.validated(t, "LogTail", tail)
	if _, err := r.b.LogTail(context.Background(), uiapi.Query{"level": "loud"}); code(err) != uiapi.CodeBadRequest {
		t.Fatalf("%v", err)
	}
}

func TestIndexBackedReads(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	o, err := r.b.Overview(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "Overview", o)
	a, err := r.b.Activity(ctx, uiapi.Query{"q": "x"})
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "ActivityList", a)
	if _, err := r.b.Activity(ctx, uiapi.Query{"since": "yesterday"}); code(err) != uiapi.CodeBadRequest {
		t.Fatalf("%v", err)
	}
	if _, err := r.b.Activity(ctx, uiapi.Query{"cursor": "x"}); code(err) != uiapi.CodeBadRequest {
		t.Fatalf("%v", err)
	}
	if _, err := r.b.EventDetail(ctx, "1"); code(err) != uiapi.CodeNotFound {
		t.Fatalf("%v", err)
	}
	s, _ := r.b.Sessions(ctx, uiapi.Query{})
	r.validated(t, "SessionList", s)
	v, _ := r.b.QueryViews(ctx)
	r.validated(t, "QueryViews", v)
	q, err := r.b.Query(ctx, uiapi.QueryRequest{SQL: "select 1 as one"})
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "QueryResult", q)
	if _, err := r.b.Query(ctx, uiapi.QueryRequest{SQL: "delete from events"}); code(err) != uiapi.CodeBadRequest {
		t.Fatalf("%v", err)
	}
	p, _ := r.b.ThemePresets(ctx)
	r.validated(t, "ThemePresets", p)
}
