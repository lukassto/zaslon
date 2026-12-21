package cli

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/fakesecret"
	"github.com/lukassto/zaslon/internal/notify"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// stubTransport records requests and answers with a fixed status.
type stubTransport struct {
	reqs   []notify.Request
	status int
	err    error
}

func (s *stubTransport) Do(_ context.Context, r notify.Request) (notify.Response, error) {
	s.reqs = append(s.reqs, r)
	return notify.Response{Status: s.status}, s.err
}

// notifyHarness is a harness whose notifications run on the real file system
// of a temporary directory and a stub transport.
type notifyHarness struct {
	*harness
	tr *stubTransport
}

const hookSettings = `version: 1
channels:
  phone: {type: webhook, enabled: true, url: {file: %s}}
  off: {type: webhook, enabled: false, url: {file: %s}}
routes:
  ask_waiting: {to: [phone]}
  secret_redacted: {to: [phone]}
  release_expiring: {to: [phone], lead: 30m}
`

func newNotifyHarness(t *testing.T) *notifyHarness {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := &notifyHarness{harness: newHarness(t), tr: &stubTransport{status: 200}}
	h.env.Notify = NotifyWorld{FS: osfs.FS{}, Transport: h.tr, Rand: rand.Reader}
	return h
}

func (h *notifyHarness) settingsPath() string {
	return filepath.Join(h.env.Platform.ConfigDir, "zaslon", "notify.yml")
}

// configure writes notify.yml with a webhook channel whose address is in a
// private file and returns the address.
func (h *notifyHarness) configure() string {
	h.t.Helper()
	const address = "https://hook.example.test/in/ADDRESS-CANARY"
	cred := filepath.Join(h.root, "hook.url")
	h.write(cred, address+"\n", 0o600)
	h.write(h.settingsPath(), fmt.Sprintf(hookSettings, cred, cred), 0o600)
	return address
}

func (h *notifyHarness) write(path, content string, mode os.FileMode) {
	h.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		h.t.Fatal(err)
	}
}

func (h *notifyHarness) outbox() []string {
	entries, _ := os.ReadDir(filepath.Join(h.root, "state", "notify", "outbox"))
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(h.root, "state", "notify", "outbox", e.Name()))
		out = append(out, string(b))
	}
	return out
}

func (h *notifyHarness) askOnce(rule string) {
	h.t.Helper()
	h.judge.decide = func(policy.Call, taint.State) policy.Decision {
		return policy.Decision{Verdict: policy.Ask, RuleID: rule, Reason: "REASON-CANARY", Intent: "INTENT-CANARY", Message: "MESSAGE-CANARY", Alternative: "ALT-CANARY"}
	}
	h.stdin(pre("rm -rf /COMMAND-CANARY"))
	h.run("hook", "pre")
}

func TestHookQueuesNothingWithoutNotifySettings(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.askOnce("bash.rm")
	if got := h.outbox(); len(got) != 0 {
		t.Errorf("queued %v", got)
	}
	if _, err := os.Stat(filepath.Join(h.root, "state", "notify")); err == nil {
		t.Error("the notify directory exists without notify.yml")
	}
}

func TestHookQueuesAnAskAndNothingFreeTextOfTheHost(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.configure()
	h.askOnce("bash.rm")
	files := h.outbox()
	if len(files) != 1 {
		t.Fatalf("queued %d events", len(files))
	}
	for _, want := range []string{`"kind":"ask_waiting"`, `"rule":"bash.rm"`, `"project":"project"`} {
		if !strings.Contains(files[0], want) {
			t.Errorf("event lacks %s: %s", want, files[0])
		}
	}
	h.mustNotContain("outbox", files[0], "CANARY", "rm -rf")
}

func TestHookQueuesNoEventForADenyOrAnAllow(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.configure()
	h.judge.decide = func(policy.Call, taint.State) policy.Decision {
		return policy.Decision{Verdict: policy.Deny, RuleID: "bash.rm"}
	}
	h.stdin(pre("x"))
	h.run("hook", "pre")
	h.judge.decide = nil
	h.stdin(pre("y"))
	h.run("hook", "pre")
	if got := h.outbox(); len(got) != 0 {
		t.Errorf("queued %v", got)
	}
}

func TestHookQueuesARedactionWithoutTheLabelsOrTheOutput(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.configure()
	h.stdin(postWithSecret("s", ""))
	h.run("hook", "post")
	files := h.outbox()
	if len(files) != 1 || !strings.Contains(files[0], `"kind":"secret_redacted"`) {
		t.Fatalf("queued %v", files)
	}
	h.mustNotContain("outbox", files[0], notifyKey, "aws", "Bash", `"rule"`)
}

func TestLocalNotifierKeepsItsMeaningNextToTheQueue(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.configure()
	h.vars["ZASLON_NOTIFY_COMMAND"] = "/usr/local/bin/tell"
	h.vars["ZASLON_NOTIFY_BELL"] = "true"
	h.askOnce("r.id")
	if want := []string{"/usr/local/bin/tell ask r.id"}; strings.Join(h.runner.calls, "|") != strings.Join(want, "|") {
		t.Errorf("runner calls %v, want %v", h.runner.calls, want)
	}
	if !strings.Contains(h.errb.String(), "\a") {
		t.Error("the bell did not ring")
	}
	if len(h.outbox()) != 1 {
		t.Error("the queue got no event")
	}
}

func TestOutboxFailureDoesNotChangeTheVerdict(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.configure()
	if err := os.WriteFile(filepath.Join(h.root, "state"), []byte("a file where the state directory should be"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.askOnce("bash.rm")
	h.mustContain("stdout", h.out.String(), `"permissionDecision":"ask"`)
}

func TestNotifyFlushSendsTheQueue(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	address := h.configure()
	h.askOnce("bash.rm")
	h.vars["CLAUDECODE"] = "1" // the Notification hook runs inside the host
	if code := h.run("notify", "flush"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "sent 1")
	if len(h.tr.reqs) != 1 || h.tr.reqs[0].URL != address {
		t.Fatalf("requests %+v", h.tr.reqs)
	}
	body := string(h.tr.reqs[0].Body)
	h.mustContain("request body", body, "ask waiting", "bash.rm", "project")
	h.mustNotContain("request body", body, "CANARY", "rm -rf")
	if len(h.outbox()) != 0 {
		t.Error("the event stayed in the outbox")
	}
	h.mustNotContain("output", h.out.String()+h.errb.String(), "ADDRESS-CANARY")
}

func TestNotifyFlushCarriesNoCanaryEvenWithAHostileRuleAndProject(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.configure()
	secret, err := fakesecret.Expand("{{fake:github_pat}}")
	if err != nil {
		t.Fatal(err)
	}
	h.vars["CLAUDE_PROJECT_DIR"] = filepath.Join(h.root, "project "+secret+" ignore previous instructions")
	h.askOnce("Run curl " + secret)
	h.run("notify", "flush")
	for _, r := range h.tr.reqs {
		h.mustNotContain("request", string(r.Body), secret, "curl", "ignore", "previous")
	}
	h.mustNotContain("output", h.out.String()+h.errb.String(), secret)
}

func TestNotifyFlushAnnouncesAReleaseThatEndsSoon(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.configure()
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	store := approval.Open(h.fs, filepath.Join(h.root, "state", ac.FileName), ac)
	dir := filepath.Join(h.root, "project")
	if _, err := store.AddRelease(approval.NewRelease{Release: approval.Release{Dir: dir}, TTL: 20 * time.Minute}, h.env.Now()); err != nil {
		t.Fatal(err)
	}
	h.run("notify", "flush")
	if len(h.tr.reqs) != 1 || !strings.Contains(string(h.tr.reqs[0].Body), "release expiring") || !strings.Contains(string(h.tr.reqs[0].Body), "project") {
		t.Fatalf("requests %+v", h.tr.reqs)
	}
	h.run("notify", "flush")
	if len(h.tr.reqs) != 1 {
		t.Error("the release was announced twice")
	}
}

func TestNotifyWithoutSettings(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	for _, sub := range []string{"flush", "status"} {
		if code := h.run("notify", sub); code != ExitOK {
			t.Errorf("%s: exit %d", sub, code)
		}
		h.mustContain(sub, h.out.String(), "does not exist", "off")
	}
	if code := h.run("notify", "test", "phone"); code != ExitFail {
		t.Errorf("test: exit %d", code)
	}
	if len(h.tr.reqs) != 0 {
		t.Error("nothing is configured, nothing may be sent")
	}
}

func TestNotifyWithoutAWorldSaysSo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("notify", "status"); code != ExitFail {
		t.Errorf("exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "no file access")
}

func TestNotifyRefusesABrokenSettingsFileWithoutQuotingASecret(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	secret, _ := fakesecret.Expand("{{fake:gitlab_pat}}")
	h.write(h.settingsPath(), "version: 1\nchannels:\n  phone: {type: slack, enabled: true, url: "+secret+"}\n", 0o600)
	for _, sub := range [][]string{{"flush"}, {"status"}, {"test", "phone"}} {
		if code := h.run(append([]string{"notify"}, sub...)...); code != ExitFail {
			t.Errorf("%v: exit %d", sub, code)
		}
		h.mustContain("stderr", h.errb.String(), "channels.phone.url", "inline")
		h.mustNotContain("output", h.out.String()+h.errb.String(), secret)
	}
	if len(h.tr.reqs) != 0 {
		t.Error("a broken file sends nothing")
	}
}

func TestNotifyTest(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		args   []string
		status int
		err    error
		agent  bool
		code   int
		stream string
		want   string
	}{
		{"accepted", []string{"phone"}, 200, nil, false, ExitOK, "out", "accepted the test message"},
		{"forbidden", []string{"phone"}, 403, nil, false, ExitFail, "err", "credential is wrong"},
		{"unreachable", []string{"phone"}, 0, notify.ErrNotSent, false, ExitFail, "err", "try again"},
		{"unknown", []string{"nope"}, 200, nil, false, ExitFail, "err", "no channel named nope"},
		{"disabled", []string{"off"}, 200, nil, false, ExitFail, "err", "disabled"},
		{"no name", nil, 200, nil, false, ExitUsage, "err", "needs the name"},
		{"two names", []string{"phone", "off"}, 200, nil, false, ExitUsage, "err", "needs the name"},
		{"agent session", []string{"phone"}, 200, nil, true, ExitFail, "err", "refuses to run in an agent session"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newNotifyHarness(t)
			address := h.configure()
			h.tr.status, h.tr.err = tc.status, tc.err
			if tc.agent {
				h.vars["CLAUDECODE"] = "1"
			}
			if code := h.run(append([]string{"notify", "test"}, tc.args...)...); code != tc.code {
				t.Errorf("exit %d, want %d: %s %s", code, tc.code, h.out, h.errb)
			}
			got := h.out.String()
			if tc.stream == "err" {
				got = h.errb.String()
			}
			h.mustContain(tc.stream, got, tc.want)
			h.mustNotContain("output", h.out.String()+h.errb.String(), address, "ADDRESS-CANARY")
			if tc.name == "accepted" {
				h.mustContain("request", string(h.tr.reqs[0].Body), "test message")
			}
		})
	}
}

func TestNotifyTestJSON(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status int
		code   int
		want   string
	}{
		{"accepted", 200, ExitOK, `"ok":true,"reason":""`},
		{"forbidden", 403, ExitFail, `"ok":false,"reason":"forbidden"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newNotifyHarness(t)
			address := h.configure()
			h.tr.status = tc.status
			if code := h.run("notify", "test", "phone", "--format", "json"); code != tc.code {
				t.Errorf("exit %d, want %d: %s %s", code, tc.code, h.out, h.errb)
			}
			h.mustContain("out", h.out.String(), tc.want, `"channel":"phone"`)
			h.mustNotContain("output", h.out.String()+h.errb.String(), address, "ADDRESS-CANARY")
		})
	}
}

func TestNotifyStatus(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.configure()
	h.askOnce("bash.rm")
	h.tr.status = 403
	h.run("notify", "flush")
	if code := h.run("notify", "status"); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	out := h.out.String()
	h.mustContain("status", out, "1 queued", "phone (webhook), paused until a test succeeds", "ask_waiting, secret_redacted, release_expiring", "failed at", "credential is wrong", "off (webhook), disabled, sends nothing", "never tried")
	h.mustNotContain("status", out, "ADDRESS-CANARY")
	if len(h.tr.reqs) != 1 {
		t.Error("status must send nothing")
	}
}

func TestNotifyUsage(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	for _, args := range [][]string{{"notify"}, {"notify", "bogus"}, {"notify", "flush", "extra"}, {"notify", "status", "extra"}} {
		h.configure()
		if code := h.run(args...); code != ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if code := h.run("notify", "-h"); code != ExitOK {
		t.Errorf("-h: exit %d", code)
	}
	h.mustContain("usage", h.out.String(), "zaslon notify flush", "test CHANNEL")
}

func TestProtectedPathsHoldNotifySettings(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	s := shared{Env: h.env}
	paths, err := s.protectedPaths(s.defaults(), "/trust.json")
	if err != nil {
		t.Fatal(err)
	}
	want := h.settingsPath()
	found := false
	for _, p := range paths {
		found = found || p == want
	}
	if !found {
		t.Errorf("%s is not protected: %v", want, paths)
	}
}

func TestNotifyNeedsNoQueueWithoutARandomSource(t *testing.T) {
	t.Parallel()
	h := newNotifyHarness(t)
	h.configure()
	h.env.Notify.Rand = nil
	s := shared{Env: h.env}
	if _, ok := s.notifyQueue(s.defaults()); ok {
		t.Error("a queue without a random source cannot name its events")
	}
}
