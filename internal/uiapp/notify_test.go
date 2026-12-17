package uiapp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// notifyPath and notifyStatePath are joined like the backend joins them, so the
// keys of the fake file system match on every host.
var (
	notifyPath      = filepath.Join("/cfg", "notify.yml")
	notifyStatePath = filepath.Join("/state", "notify", "state.json")
)

const notifyFile = `version: 1
channels:
  phone:
    type: ntfy
    enabled: true
    server: https://ntfy.example.org
    topic: zaslon-test
    token: {keychain: phone}
  team:
    type: slack
    enabled: false
    url: {file: ~/slack.url}
routes:
  ask_waiting: {to: [phone], min_wait: 1m}
  release_expiring: {to: [phone], lead: 15m}
quiet_hours: {from: "22:00", to: "07:00", allow: [secret_redacted]}
`

func TestNotifyAbsentFileIsEmptyConfiguration(t *testing.T) {
	r := newRig(t)
	out, err := r.b.Notify(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if out.Present || out.Problem != "" || len(out.Channels) != 0 || len(out.Routes) != 4 || out.Rate.Max == 0 || out.Hash != "" {
		t.Errorf("unexpected %+v", out)
	}
	if len(out.Types) != 5 || out.Bounds.MinWaitSeconds.Max == 0 {
		t.Errorf("types %d bounds %+v", len(out.Types), out.Bounds)
	}
}

func TestNotifyReadsChannelsAsReferences(t *testing.T) {
	r := newRig(t)
	r.files.m[notifyPath] = []byte(notifyFile)
	r.files.m[notifyStatePath] = []byte(`{"version":1,"channels":{"phone":{"last_at":"2026-12-13T09:00:00Z","last_error":"forbidden","dead":true}}}`)
	out, err := r.b.Notify(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !out.Present || out.Problem != "" || out.Hash == "" || len(out.Channels) != 2 {
		t.Fatalf("unexpected %+v", out)
	}
	phone := out.Channels[0]
	if phone.Name != "phone" || phone.Token != (uiapi.NotifyCred{Kind: "keychain", Ref: "phone"}) || phone.URL.Kind != "none" {
		t.Errorf("phone %+v", phone)
	}
	if out.Channels[1].URL != (uiapi.NotifyCred{Kind: "file", Ref: "~/slack.url"}) {
		t.Errorf("team %+v", out.Channels[1])
	}
	if got := out.Routes[0]; got.Kind != "ask_waiting" || got.MinWaitSeconds != 60 {
		t.Errorf("ask route %+v", got)
	}
	if got := out.Routes[2]; got.Kind != "release_expiring" || got.LeadSeconds != 900 {
		t.Errorf("release route %+v", got)
	}
	if !out.Quiet.Enabled || out.Quiet.From != "22:00" || len(out.Quiet.Allow) != 1 {
		t.Errorf("quiet %+v", out.Quiet)
	}
	if !out.State[0].Paused || out.State[0].Last.Reason != "forbidden" {
		t.Errorf("state %+v", out.State)
	}
}

func TestNotifyBrokenFileIsReportedByKeyPathWithoutItsValue(t *testing.T) {
	r := newRig(t)
	r.files.m[notifyPath] = []byte("version: 1\nchannels:\n  c:\n    type: slack\n    enabled: true\n    url: https://hooks.slack.test/{{fake:SLACK_HOOK}}\n")
	out, err := r.b.Notify(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Problem, "channels.c.url") || strings.Contains(out.Problem, "SLACK_HOOK") || len(out.Channels) != 0 {
		t.Errorf("problem %q channels %d", out.Problem, len(out.Channels))
	}
	_, err = r.b.SaveNotify(context.Background(), actor(), uiapi.NotifySave{NotifyDoc: out.NotifyDoc, BaseHash: out.Hash})
	if code(err) != uiapi.CodeRefused {
		t.Errorf("a broken file must not be overwritten: %v", err)
	}
}

func TestSaveNotifyWritesAFileTheGuardAccepts(t *testing.T) {
	r := newRig(t)
	cur, _ := r.b.Notify(context.Background())
	doc := cur.NotifyDoc
	doc.Channels = []uiapi.NotifyChannel{{Name: "phone", Type: "ntfy", Enabled: true, Server: "https://ntfy.example.org", Topic: "zaslon-test", Token: uiapi.NotifyCred{Kind: "file", Ref: "~/ntfy.token"}, URL: uiapi.NotifyCred{Kind: "none"}}}
	doc.Routes[0].To, doc.Routes[0].MinWaitSeconds = []string{"phone"}, 90
	doc.Quiet = uiapi.NotifyQuiet{Enabled: true, From: "22:00", To: "07:00", Allow: []string{"secret_redacted"}}
	out, err := r.b.SaveNotify(context.Background(), actor(), uiapi.NotifySave{NotifyDoc: doc, BaseHash: cur.Hash})
	if err != nil {
		t.Fatal(err)
	}
	raw := string(r.files.m[notifyPath])
	for _, want := range []string{"enabled: true", "token:\n      file: ~/ntfy.token", "min_wait: 90s", "from: \"22:00\""} {
		if !strings.Contains(raw, want) {
			t.Errorf("file lacks %q:\n%s", want, raw)
		}
	}
	if out.Problem != "" || !out.Present || out.Routes[0].MinWaitSeconds != 90 || len(r.audit) != 1 || r.audit[0] != "notify_save" || len(r.prover.asked) != 1 {
		t.Errorf("answer %+v audit %v asked %v", out, r.audit, r.prover.asked)
	}
}

func TestSaveNotifyRefusals(t *testing.T) {
	cases := []struct {
		name   string
		edit   func(d *uiapi.NotifyDoc, base *string)
		file   string
		status string
	}{
		{"inline secret as keychain name", func(d *uiapi.NotifyDoc, _ *string) {
			d.Channels[0].Token = uiapi.NotifyCred{Kind: "keychain", Ref: "https://x.test/?k=abc def"}
		}, notifyFile, uiapi.CodeBadRequest},
		{"relative file", func(d *uiapi.NotifyDoc, _ *string) {
			d.Channels[0].Token = uiapi.NotifyCred{Kind: "file", Ref: "token"}
		}, notifyFile, uiapi.CodeBadRequest},
		{"wait too long", func(d *uiapi.NotifyDoc, _ *string) { d.Routes[0].MinWaitSeconds = 99999 }, notifyFile, uiapi.CodeBadRequest},
		{"route to unknown channel", func(d *uiapi.NotifyDoc, _ *string) { d.Routes[1].To = []string{"ghost"} }, notifyFile, uiapi.CodeBadRequest},
		{"stale base", func(_ *uiapi.NotifyDoc, base *string) { *base = "old" }, notifyFile, uiapi.CodeConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.files.m[notifyPath] = []byte(tc.file)
			cur, _ := r.b.Notify(context.Background())
			d, base := cur.NotifyDoc, cur.Hash
			tc.edit(&d, &base)
			_, err := r.b.SaveNotify(context.Background(), actor(), uiapi.NotifySave{NotifyDoc: d, BaseHash: base})
			if code(err) != tc.status {
				t.Errorf("code %q, want %q (%v)", code(err), tc.status, err)
			}
			if string(r.files.m[notifyPath]) != tc.file || len(r.audit) != 0 {
				t.Error("the file or the audit log changed on a refusal")
			}
			if err != nil && (strings.Contains(err.Error(), "abc def") || strings.Contains(err.Error(), "x.test")) {
				t.Errorf("the error quotes a value: %v", err)
			}
		})
	}
}

func TestTestNotifyRunsTheGuardCommandAndReturnsTheKind(t *testing.T) {
	r := newRig(t)
	r.files.m[notifyPath] = []byte(notifyFile)
	r.run.reply = func(Cmd) (Result, error) {
		return Result{Stdout: []byte(`{"schema":1,"channel":"phone","ok":false,"reason":"forbidden"}` + "\n"), Exit: 1}, nil
	}
	got, err := r.b.TestNotify(context.Background(), actor(), "phone", false)
	if err != nil || got.OK || got.Message != "forbidden" {
		t.Fatalf("got %+v %v", got, err)
	}
	if args := strings.Join(r.run.calls[0].Args, " "); args != "notify test phone --format json" {
		t.Errorf("ran %q", args)
	}
	for name, want := range map[string]string{"team": uiapi.CodeRefused, "ghost": uiapi.CodeNotFound} {
		if _, err := r.b.TestNotify(context.Background(), actor(), name, false); code(err) != want {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(r.run.calls) != 1 {
		t.Errorf("a disabled or unknown channel started a command: %d runs", len(r.run.calls))
	}
}

func TestNotifyReadsTheDigestOfAChannelAndHidesItsKindFromTheRoutes(t *testing.T) {
	r := newRig(t)
	r.files.m[notifyPath] = []byte(strings.Replace(notifyFile, "    token: {keychain: phone}\n", "    token: {keychain: phone}\n    digest: {enabled: true, weekday: fri, hour: 0}\n", 1))
	out, err := r.b.Notify(context.Background())
	if err != nil || out.Problem != "" {
		t.Fatalf("%v %q", err, out.Problem)
	}
	if got := out.Channels[0].Digest; got != (uiapi.NotifyDigest{Enabled: true, Weekday: "fri", Hour: 0}) {
		t.Errorf("phone digest %+v", got)
	}
	if got := out.Channels[1].Digest; got != (uiapi.NotifyDigest{Weekday: "mon", Hour: 8}) {
		t.Errorf("a channel without a digest shows the defaults, off: %+v", got)
	}
	for _, rt := range out.Routes {
		if rt.Kind == "weekly_digest" {
			t.Error("the digest has no route")
		}
	}
	if len(out.Weekdays) != 7 || out.Weekdays[0] != "mon" || !slicesContains(out.Kinds, "weekly_digest") {
		t.Errorf("weekdays %v kinds %v", out.Weekdays, out.Kinds)
	}
}

func slicesContains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestSaveNotifyWritesTheDigestOnlyWhenItIsUsed(t *testing.T) {
	r := newRig(t)
	r.files.m[notifyPath] = []byte(notifyFile)
	cur, _ := r.b.Notify(context.Background())
	doc := cur.NotifyDoc
	doc.Channels[0].Digest = uiapi.NotifyDigest{Enabled: true, Weekday: "sun", Hour: 18}
	if _, err := r.b.SaveNotify(context.Background(), actor(), uiapi.NotifySave{NotifyDoc: doc, BaseHash: cur.Hash}); err != nil {
		t.Fatal(err)
	}
	raw := string(r.files.m[notifyPath])
	if !strings.Contains(raw, "digest:\n      enabled: true\n      weekday: sun\n      hour: 18") || strings.Count(raw, "digest:") != 1 {
		t.Errorf("the file:\n%s", raw)
	}
	again, _ := r.b.Notify(context.Background())
	if got := again.Channels[0].Digest; got != doc.Channels[0].Digest {
		t.Errorf("read back %+v", got)
	}
	doc = again.NotifyDoc
	doc.Channels[0].Digest = uiapi.NotifyDigest{Weekday: "mon", Hour: 8}
	if _, err := r.b.SaveNotify(context.Background(), actor(), uiapi.NotifySave{NotifyDoc: doc, BaseHash: again.Hash}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(r.files.m[notifyPath]), "digest") {
		t.Errorf("an unused digest was written:\n%s", r.files.m[notifyPath])
	}
}

func TestSaveNotifyRefusesABadDigestSchedule(t *testing.T) {
	r := newRig(t)
	r.files.m[notifyPath] = []byte(notifyFile)
	cur, _ := r.b.Notify(context.Background())
	for _, d := range []uiapi.NotifyDigest{{Enabled: true, Weekday: "funday", Hour: 8}, {Enabled: true, Weekday: "mon", Hour: 24}} {
		doc := cur.NotifyDoc
		doc.Channels[0].Digest = d
		_, err := r.b.SaveNotify(context.Background(), actor(), uiapi.NotifySave{NotifyDoc: doc, BaseHash: cur.Hash})
		if code(err) != uiapi.CodeBadRequest || !strings.Contains(err.Error(), "channels.phone.digest") {
			t.Errorf("%+v: %v", d, err)
		}
	}
}

func TestTestNotifySendsTheDigestThroughTheGuardCommand(t *testing.T) {
	r := newRig(t)
	r.files.m[notifyPath] = []byte(notifyFile)
	r.run.reply = func(Cmd) (Result, error) {
		return Result{Stdout: []byte(`{"schema":1,"channel":"phone","ok":true,"reason":""}` + "\n")}, nil
	}
	got, err := r.b.TestNotify(context.Background(), actor(), "phone", true)
	if err != nil || !got.OK {
		t.Fatalf("%+v %v", got, err)
	}
	if args := strings.Join(r.run.calls[0].Args, " "); args != "notify test phone --digest --format json" {
		t.Errorf("ran %q", args)
	}
	if len(r.prover.asked) != 1 || !strings.Contains(r.prover.asked[0], "digest") {
		t.Errorf("asked %v", r.prover.asked)
	}
}
