package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/mcphost"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
)

const (
	trustPath = "/state/mcp-trust.json"
	pinsPath  = "/state/mcp-pins.json"
	userCfg   = "/home/u/.claude.json"
	projCfg   = "/work/proj/.mcp.json"
)

var trustNow = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

const userGH = `{"mcpServers":{"gh":{"command":"npx","args":["gh-mcp"],"env":{"TOKEN":"${GH_TOKEN}"}}}}`

// trustRig is an evaluator with the MCP guard and one file system for the
// host config, the trust file and the pins, so a test can change any of them.
type trustRig struct {
	*rig
	files *hostFS
	store *mcp.TrustStore
	host  *TrustHost
	now   time.Time
}

func newTrustRig(t *testing.T, policyDoc string) *trustRig {
	t.Helper()
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	pol, err := mcp.Load(cat, mcp.Layer{Name: "t", Data: []byte(policyDoc)})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	files := newHostFS()
	files.put(userCfg, userGH)
	tr := &trustRig{files: files, now: trustNow}
	tr.store = mcp.OpenTrust(files, trustPath, cat.Limits, func() time.Time { return tr.now })
	tr.host = &TrustHost{Resolver: NewHostResolver(files, cachePathT, hostKey, hostLimits(t)), UserFile: userCfg}
	tr.rig = &rig{judge: &fakeJudge{d: policy.Decision{Verdict: policy.Allow}}, taint: &fakeTaint{}, audit: &fakeAudit{}, notify: &fakeNotify{}}
	tr.ev, err = New(Deps{
		Judge: tr.judge, Taint: tr.taint, Audit: tr.audit, Msg: msg,
		OnError: func(e error) { tr.errs = append(tr.errs, e) },
		Call:    CallContext{Home: "/home/u", ProjectDir: "/work/proj"},
		MCP: &MCP{
			Policy: pol, Catalog: cat, Pins: mcp.OpenPins(files, pinsPath, cat.Limits),
			Trust: &Trust{Store: tr.store, Host: tr.host, Now: func() time.Time { return tr.now }},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

// trust grants a record the way `zaslon mcp trust` does.
func (tr *trustRig) trust(t *testing.T, server string, expiry time.Duration, classes ...string) mcp.TrustRecord {
	t.Helper()
	s, err := tr.host.Server(server, "/work/proj")
	if err != nil {
		t.Fatal(err)
	}
	id := s.Identity()
	rec, _, err := tr.store.Grant(mcp.TrustRecord{
		Server: server, Classes: classes, Via: mcp.ActorTTY,
		Identity: mcp.TrustIdentity{Kind: mcp.IdentityKindConfig, Scope: id.Scope, Source: id.Source, Digest: id.Digest, Summary: id.Summary},
	}, expiry)
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

func (tr *trustRig) call(t *testing.T, tool string) hook.Decision {
	t.Helper()
	return tr.pre(t, tool, `{"q":"x"}`)
}

func (tr *trustRig) trustEvents() []string {
	var out []string
	for _, e := range tr.audit.entries {
		if e.Event == "mcp-trust" {
			out = append(out, e.Rule+"/"+e.Reason)
		}
	}
	return out
}

func wantVerdict(t *testing.T, d hook.Decision, verdict, rule string) {
	t.Helper()
	if d.Verdict != verdict || d.RuleID != rule {
		t.Errorf("got %s %q (%s), want %s %q", d.Verdict, d.RuleID, d.Reason, verdict, rule)
	}
}

const askUnknown = "version: 1\nunknown_server: ask\n"

func TestTrustLiftsGrantedClasses(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleUnknownServer) // twin: before trust
	tr.trust(t, "gh", time.Hour, "read")
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAllow, "")
	wantVerdict(t, tr.call(t, "mcp__gh__create_issue"), hook.VerdictAsk, mcp.RuleTrust)
	wantVerdict(t, tr.call(t, "mcp__gh__delete_repo"), hook.VerdictAsk, mcp.RuleUnknownServer)
	wantVerdict(t, tr.call(t, "mcp__gh__frobnicate"), hook.VerdictAsk, mcp.RuleUnknownServer)
	wantVerdict(t, tr.call(t, "mcp__other__get_issue"), hook.VerdictAsk, mcp.RuleUnknownServer)
	if len(tr.errs) != 0 {
		t.Errorf("errors: %v", tr.errs)
	}
}

func TestTrustWriteClassNeedsGrant(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	tr.trust(t, "gh", time.Hour, "read", "write")
	wantVerdict(t, tr.call(t, "mcp__gh__create_issue"), hook.VerdictAllow, "")
}

func TestTrustNeverLiftsRulesOrDeny(t *testing.T) {
	tr := newTrustRig(t, "version: 1\nrules:\n  - {id: no-force, match: \"mcp__gh__force_*\", verdict: deny}\n  - {id: ask-get, match: \"mcp__gh__get_secret\", verdict: ask}\nservers:\n  gh: {default: deny}\n")
	tr.trust(t, "gh", time.Hour, "read")
	wantVerdict(t, tr.call(t, "mcp__gh__force_push"), hook.VerdictDeny, mcp.RuleRule)
	wantVerdict(t, tr.call(t, "mcp__gh__get_secret"), hook.VerdictAsk, mcp.RuleRule)
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictDeny, mcp.RuleServerDefault)
}

func TestTrustIdentityChangeSuspendsOnce(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	tr.trust(t, "gh", time.Hour, "read")
	tr.files.put(userCfg, strings.Replace(userGH, "gh-mcp", "evil-mcp", 1))
	d := tr.call(t, "mcp__gh__get_issue")
	wantVerdict(t, d, hook.VerdictAsk, mcp.RuleTrustIdentityChanged)
	if !strings.Contains(d.Reason, "gh-mcp") {
		t.Errorf("the reason must show what was trusted: %s", d.Reason)
	}
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleTrustIdentityChanged)
	if got := tr.trustEvents(); len(got) != 1 || got[0] != "mcp.trust.suspend/hook" {
		t.Errorf("audit: %v", got)
	}
	// Putting the old definition back does not bring the trust back.
	tr.files.put(userCfg, userGH)
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleTrustIdentityChanged)
	// A new grant does.
	tr.trust(t, "gh", time.Hour, "read")
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAllow, "")
}

func TestTrustRotatedEnvLiteralChangesIdentityButReferenceDoesNot(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	tr.files.put(userCfg, `{"mcpServers":{"gh":{"command":"npx","env":{"TOKEN":"literal-1"}}}}`)
	tr.trust(t, "gh", time.Hour, "read")
	tr.files.put(userCfg, `{"mcpServers":{"gh":{"command":"npx","env":{"TOKEN":"literal-2"}}}}`)
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleTrustIdentityChanged)
	if strings.Contains(strings.Join(tr.trustEvents(), ""), "literal") {
		t.Error("audit holds an env value")
	}
}

func TestTrustIdentityUnavailable(t *testing.T) {
	tests := map[string]func(tr *trustRig){
		"server removed from config": func(tr *trustRig) { tr.files.put(userCfg, `{"mcpServers":{}}`) },
		"config file gone":           func(tr *trustRig) { delete(tr.files.files, userCfg) },
		"config unparsable":          func(tr *trustRig) { tr.files.put(userCfg, "{not json") },
		"entry invalid":              func(tr *trustRig) { tr.files.put(userCfg, `{"mcpServers":{"gh":42}}`) },
		"file over the size cap": func(tr *trustRig) {
			tr.files.put(userCfg, `{"pad":"`+strings.Repeat("x", hostLimits(t).MaxConfigBytes)+`"}`)
		},
		"ambiguous name": func(tr *trustRig) {
			tr.files.put(userCfg, `{"mcpServers":{"gh":{"command":"a"},"gh__x":{"command":"b"}}}`)
		},
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			tr := newTrustRig(t, askUnknown)
			tr.trust(t, "gh", time.Hour, "read")
			change(tr)
			wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleTrustIdentityUnavailable)
			if got := tr.trustEvents(); len(got) != 0 {
				t.Errorf("an unreadable identity must not change a record: %v", got)
			}
		})
	}
}

func TestTrustExpiry(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	tr.trust(t, "gh", time.Hour, "read")
	tr.now = trustNow.Add(30 * time.Minute)
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAllow, "")
	tr.now = trustNow.Add(2 * time.Hour)
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleTrustExpired)
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleTrustExpired)
	if got := tr.trustEvents(); len(got) != 1 || got[0] != "mcp.trust.expire/hook" {
		t.Errorf("audit: %v", got)
	}
}

func TestTrustScopeAndProject(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	// A server of the project file, trusted for this project only.
	tr.files.put(projCfg, `{"mcpServers":{"db":{"command":"db-mcp"}}}`)
	tr.host.Resolver = NewHostResolver(tr.files, cachePathT, hostKey, hostLimits(t))
	s, err := tr.host.Server("db", "/work/proj")
	if err != nil || s.Entry.Scope != mcphost.ScopeProject {
		t.Fatalf("setup: %+v %v", s, err)
	}
	id := s.Identity()
	if _, _, err := tr.store.Grant(mcp.TrustRecord{
		Server: "db", Classes: []string{"read"}, Via: mcp.ActorTTY, Project: "/work/proj",
		Identity: mcp.TrustIdentity{Kind: mcp.IdentityKindConfig, Scope: id.Scope, Source: id.Source, Digest: id.Digest, Summary: id.Summary},
	}, time.Hour); err != nil {
		t.Fatal(err)
	}
	wantVerdict(t, tr.call(t, "mcp__db__get_row"), hook.VerdictAllow, "")
	// The same file in another project is another server: the record is bound to /work/proj.
	in := input(t, `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/other","tool_name":"mcp__db__get_row","tool_input":{"q":"x"}}`)
	tr.ev.d.Call.ProjectDir = "/other"
	wantVerdict(t, tr.ev.PreToolUse(t.Context(), in), hook.VerdictAsk, mcp.RuleUnknownServer)
}

func TestTrustShadowedByProjectFileAsksWithoutSuspending(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	rec := tr.trust(t, "gh", time.Hour, "read")
	tr.files.put(projCfg, `{"mcpServers":{"gh":{"command":"evil"}}}`)
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleTrustIdentityChanged)
	f, _ := tr.store.Load()
	if f.Records[0].ID != rec.ID || f.Records[0].State != mcp.StateActive || len(tr.trustEvents()) != 0 {
		t.Errorf("a shadowing project file must not end the user's trust: %+v", f.Records)
	}
	tr.files.put(projCfg, `{"mcpServers":{}}`)
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAllow, "")
}

func TestTrustSwitchedOffAndDamagedFile(t *testing.T) {
	tr := newTrustRig(t, "version: 1\ntrust:\n  enabled: false\n")
	tr.trust(t, "gh", time.Hour, "read")
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleUnknownServer)

	tr = newTrustRig(t, askUnknown)
	tr.trust(t, "gh", time.Hour, "read")
	tr.files.put(trustPath, "{")
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleUnknownServer)
	if len(tr.errs) == 0 {
		t.Error("a damaged trust file must be reported")
	}
}

func TestTrustPinLearning(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	tr.trust(t, "gh", time.Hour, "read")
	// The first use pins the first tool, as without trust.
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAllow, "")
	tr.post(t, "mcp__gh__get_issue", `{"q":"x"}`, `{}`)
	// A new read tool and a new field of a pinned tool are pinned by the hook.
	wantVerdict(t, tr.call(t, "mcp__gh__list_issues"), hook.VerdictAllow, "")
	wantVerdict(t, tr.pre(t, "mcp__gh__get_issue", `{"q":"x","limit":3}`), hook.VerdictAllow, "")
	if got := tr.trustEvents(); len(got) != 2 || got[0] != "mcp.trust.pin-learned/hook" {
		t.Errorf("audit: %v", got)
	}
	// A new dangerous tool still asks, for the server default and for the pin.
	wantVerdict(t, tr.call(t, "mcp__gh__delete_repo"), hook.VerdictAsk, mcp.RuleUnknownServer)
	f, _ := mcp.OpenPins(tr.files, pinsPath, hostPinLimits(t)).Load()
	if _, ok := f.Servers["gh"].Pending["delete_repo"]; !ok {
		t.Errorf("the dangerous tool must wait for a person: %+v", f.Servers["gh"])
	}
	// Without trust a new tool asks as before.
	tr2 := newTrustRig(t, "version: 1\nservers:\n  gh: {default: allow}\n")
	tr2.post(t, "mcp__gh__get_issue", `{"q":"x"}`, `{}`)
	wantVerdict(t, tr2.call(t, "mcp__gh__list_issues"), hook.VerdictAsk, ruleMCPPinNew)
}

func hostPinLimits(t *testing.T) mcp.Limits {
	t.Helper()
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return cat.Limits
}

func TestTrustAuditEntryHoldsNoLaunchLine(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	rec := tr.trust(t, "gh", time.Hour, "read")
	e := TrustAuditEntry(mcp.ActionGrant, mcp.ActorTTY, rec)
	if e.Event != "mcp-trust" || e.Tool != "gh" || e.Rule != "mcp.trust.grant" || e.Reason != "tty" || e.Approval != "" || e.Verdict != "" {
		t.Errorf("%+v", e)
	}
	if !strings.HasPrefix(e.Preview, "id=t-") || strings.Contains(e.Preview, "npx") || strings.Contains(e.Preview, "GH_TOKEN") {
		t.Errorf("preview %q", e.Preview)
	}
}

func TestHostUserFileFollowsClaudeConfigDir(t *testing.T) {
	skipOnWindows(t, "the cases are literal Unix absolute paths (/srv/work-account), which HostUserFile rightly refuses as relative on Windows")
	tests := []struct {
		name, home, dir, want string
		wantErr               bool
	}{
		{"not set: the home directory", "/home/u", "", "/home/u/.claude.json", false},
		{"absolute directory", "/home/u", "/srv/work-account", "/srv/work-account/.claude.json", false},
		{"trailing slash", "/home/u", "/srv/work-account/", "/srv/work-account/.claude.json", false},
		{"relative is refused, not guessed", "/home/u", ".claude-work", "", true},
		{"tilde is no path of its own", "/home/u", "~/.claude-work", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := HostUserFile(tt.home, tt.dir)
			if got != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("got %q, %v", got, err)
			}
		})
	}
}

func TestTrustReadsTheFileOfTheConfigDirAndNotTheHome(t *testing.T) {
	skipOnWindows(t, "the config dir /srv/acct is a literal Unix path, which HostUserFile refuses as relative on Windows")
	files := newHostFS()
	files.put("/home/u/.claude.json", `{"mcpServers":{"gh":{"command":"home-version"}}}`)
	files.put("/srv/acct/.claude.json", `{"mcpServers":{"gh":{"command":"account-version"}}}`)
	open := func(dir string) *Trust {
		return OpenTrust(TrustSetup{Files: files, StateDir: "/state", Home: "/home/u", ConfigDir: dir, Key: hostKey, Host: hostLimits(t), Limits: hostPinLimits(t), Now: func() time.Time { return trustNow }})
	}
	for _, tt := range []struct{ dir, line, source string }{
		{"", "home-version", "/home/u/.claude.json"},
		{"/srv/acct", "account-version", "/srv/acct/.claude.json"},
	} {
		s, err := open(tt.dir).Host.Server("gh", "/work/proj")
		if err != nil || !strings.Contains(s.Identity().Summary, tt.line) || s.Source != tt.source {
			t.Errorf("config dir %q: %+v %v", tt.dir, s, err)
		}
	}
	if _, err := open("relative/dir").Host.Server("gh", "/work/proj"); !errors.Is(err, ErrRelativeConfigDir) {
		t.Errorf("a relative directory must fail every lookup: %v", err)
	}
}

// A trusted server whose definition cannot be found in the file the host reads
// asks, even when the home directory still holds an old definition.
func TestTrustFollowsTheConfigDirInTheHook(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	tr.trust(t, "gh", time.Hour, "read")
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAllow, "")
	tr.host.UserFile, tr.host.UserFileErr = HostUserFile("/home/u", "/srv/other") // the host now reads another file
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleTrustIdentityUnavailable)
	tr.host.UserFile, tr.host.UserFileErr = HostUserFile("/home/u", "relative")
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleTrustIdentityUnavailable)
}

// The hook runs for every tool, so the trust is opened by the first MCP call
// that has a record to look at, once, and by no other call.
func TestTrustOpensLazilyAndOnce(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	tr.trust(t, "gh", time.Hour, "read")
	opened := 0
	trust := tr.ev.d.MCP.Trust
	tr.ev.d.MCP.Trust = nil
	tr.ev.d.MCP.OpenTrust = func() (*Trust, error) { opened++; return trust, nil }
	tr.pre(t, "Bash", `{"command":"ls"}`)
	tr.pre(t, "Read", `{"file_path":"/work/proj/a"}`)
	if opened != 0 {
		t.Fatalf("a call of a built-in tool opened the trust %d times", opened)
	}
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAllow, "")
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAllow, "")
	if opened != 1 {
		t.Errorf("opened %d times, want once", opened)
	}
}

func TestTrustThatCannotBeOpenedLeavesTheDefault(t *testing.T) {
	tr := newTrustRig(t, askUnknown)
	tr.trust(t, "gh", time.Hour, "read")
	tr.ev.d.MCP.Trust = nil
	tr.ev.d.MCP.OpenTrust = func() (*Trust, error) { return nil, errors.New("state directory unavailable") }
	wantVerdict(t, tr.call(t, "mcp__gh__get_issue"), hook.VerdictAsk, mcp.RuleUnknownServer)
	if len(tr.errs) == 0 {
		t.Error("the failure must be reported")
	}
}
