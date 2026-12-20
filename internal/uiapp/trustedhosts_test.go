package uiapp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// cfgPath is joined like the backend joins it, so it also matches on Windows.
var (
	cfgPath  = filepath.Join("/cfg", "config.yml")
	metaPath = filepath.Join("/cfg", "trusted-hosts.json")
)

func TestJudgeTrusted(t *testing.T) {
	t.Parallel()
	list := []string{"10.66.0.0/16", "*.example.org", "git.other.net"}
	cases := []struct {
		name, in, state, issue, detail, canonical, typ string
	}{
		{"host", "svc.example.net", "ok", "", "", "svc.example.net", "host"},
		{"upper case and spaces", "  Svc.Example.NET ", "ok", "", "", "svc.example.net", "host"},
		{"network", "10.67.1.0/24", "ok", "", "", "10.67.1.0/24", "cidr"},
		{"host bits are masked", "10.67.1.9/24", "ok", "", "", "10.67.1.0/24", "cidr"},
		{"wildcard", "*.example.net", "ok", "", "", "*.example.net", "wildcard"},
		{"duplicate", "git.other.net", "warn", "duplicate", "", "git.other.net", "host"},
		{"duplicate by case", "GIT.other.NET", "warn", "duplicate", "", "git.other.net", "host"},
		{"covered by a wildcard", "api.example.org", "warn", "covered", "*.example.org", "api.example.org", "host"},
		{"covered by a network", "10.66.4.0/24", "warn", "covered", "10.66.0.0/16", "10.66.4.0/24", "cidr"},
		{"empty", "  ", "bad", "refused", "empty", "", ""},
		{"space", "a b", "bad", "refused", "space", "", ""},
		{"any", "*", "bad", "refused", "any", "", ""},
		{"url", "https://git.example.org", "bad", "refused", "url", "", ""},
		{"path", "git.example.org/x", "bad", "refused", "url", "", ""},
		{"port", "git.example.org:22", "bad", "refused", "url", "", ""},
		{"wide wildcard", "*.dev", "bad", "refused", "wildcard_narrow:2", "", ""},
		{"wide network", "10.0.0.0/7", "bad", "refused", "network_wide:8", "", ""},
		{"wide v6 network", "2001:db8::/15", "bad", "refused", "network_wide:16", "", ""},
		{"bad prefix", "10.0.0.0/33", "bad", "refused", "bad_network", "", ""},
		{"bad host", "-x.example.org", "bad", "refused", "bad_host", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := judgeTrusted(tc.in, list)
			if got.State != tc.state || got.Issue != tc.issue || got.Detail != tc.detail || got.Canonical != tc.canonical || got.Type != tc.typ {
				t.Fatalf("got %+v", got)
			}
			// What the hook would refuse must be refused here: the two share one parser.
			_, hookErr := taint.NewHostSet([]string{tc.in})
			if (hookErr != nil) != (got.Issue == "refused") && tc.detail != "empty" && tc.detail != "space" {
				t.Errorf("the check says %q, the hook parser says %v", got.Issue, hookErr)
			}
		})
	}
}

func (r *rig) trustedList() []string {
	r.t.Helper()
	_, list, err := r.b.readTrusted()
	if err != nil {
		r.t.Fatal(err)
	}
	return list
}

func TestAddTrustedHostEndToEnd(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	r.files.m[cfgPath] = []byte("# my settings\nversion: 1\nupdate:\n  check: false\n")
	res, err := r.b.AddTrustedHost(ctx, actor(), uiapi.TrustedHostAdd{Pattern: " 10.66.66.9/24 ", Note: " WireGuard ", Confirm: "10.66.66.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Host.Pattern != "10.66.66.0/24" || res.Host.Type != "cidr" || res.Host.Note != "WireGuard" || res.Host.AddedAt != now.Format("2006-01-02T15:04:05Z") || res.Host.Addresses != 256 {
		t.Fatalf("%+v", res.Host)
	}
	r.validated(t, "TrustedHostResult", res)
	if got := r.trustedList(); len(got) != 1 || got[0] != "10.66.66.0/24" {
		t.Fatalf("list = %v", got)
	}
	if cfg := string(r.files.m[cfgPath]); !strings.Contains(cfg, "# my settings") || !strings.Contains(cfg, "check: false") {
		t.Errorf("the edit lost the rest of the file:\n%s", cfg)
	}
	if len(r.prover.asked) != 1 || !strings.Contains(r.prover.asked[0], "10.66.66.0/24") {
		t.Errorf("presence asked: %v", r.prover.asked)
	}
	if len(r.audit) != 1 || r.audit[0] != "trusted_host_add" {
		t.Errorf("audit = %v", r.audit)
	}
	list, err := r.b.TrustedHosts(ctx)
	if err != nil || len(list.Items) != 1 || list.Items[0].Note != "WireGuard" || list.Items[0].LastUsed != "" {
		t.Fatalf("%+v %v", list, err)
	}
	r.validated(t, "TrustedHostList", list)
	// The hook reads the same file and must accept what the dashboard wrote.
	if _, err := taint.NewHostSet(r.trustedList()); err != nil {
		t.Errorf("the hook refuses the written list: %v", err)
	}
}

func TestAddTrustedHostRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   uiapi.TrustedHostAdd
		code string
		prep func(*rig)
	}{
		{"refused pattern", uiapi.TrustedHostAdd{Pattern: "*.com", Confirm: "*.com"}, uiapi.CodeBadRequest, nil},
		{"no typed confirmation", uiapi.TrustedHostAdd{Pattern: "git.example.org"}, uiapi.CodeBadRequest, nil},
		{"wrong typed confirmation", uiapi.TrustedHostAdd{Pattern: "git.example.org", Confirm: "git.example.com"}, uiapi.CodeBadRequest, nil},
		{"confirmation in other case", uiapi.TrustedHostAdd{Pattern: "Git.Example.org", Confirm: "Git.Example.org"}, uiapi.CodeBadRequest, nil},
		{"long note", uiapi.TrustedHostAdd{Pattern: "git.example.org", Confirm: "git.example.org", Note: strings.Repeat("n", 81)}, uiapi.CodeBadRequest, nil},
		{"control character in note", uiapi.TrustedHostAdd{Pattern: "git.example.org", Confirm: "git.example.org", Note: "a\x1bb"}, uiapi.CodeBadRequest, nil},
		{"duplicate", uiapi.TrustedHostAdd{Pattern: "git.example.org", Confirm: "git.example.org"}, uiapi.CodeConflict, func(r *rig) {
			r.files.m[cfgPath] = []byte("taint:\n  trusted_hosts: [git.example.org]\n")
		}},
		{"presence declined", uiapi.TrustedHostAdd{Pattern: "git.example.org", Confirm: "git.example.org"}, uiapi.CodePresenceDenied, func(r *rig) {
			r.prover.err = uiapi.Fail(uiapi.CodePresenceDenied, "no")
		}},
		{"broken config file", uiapi.TrustedHostAdd{Pattern: "git.example.org", Confirm: "git.example.org"}, uiapi.CodeRefused, func(r *rig) {
			r.files.m[cfgPath] = []byte("taint: [unclosed")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			if tc.prep != nil {
				tc.prep(r)
			}
			before := string(r.files.m[cfgPath])
			_, err := r.b.AddTrustedHost(context.Background(), actor(), tc.in)
			if code(err) != tc.code {
				t.Fatalf("err = %v, want code %s", err, tc.code)
			}
			if string(r.files.m[cfgPath]) != before || len(r.audit) != 0 {
				t.Errorf("a refused add changed the file or wrote an audit entry: %q %v", r.files.m[cfgPath], r.audit)
			}
			if _, ok := r.files.m[metaPath]; ok {
				t.Error("a refused add wrote notes")
			}
		})
	}
}

func TestRemoveAndNote(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	for _, p := range []string{"a.example.org", "b.example.org"} {
		if _, err := r.b.AddTrustedHost(ctx, actor(), uiapi.TrustedHostAdd{Pattern: p, Confirm: p, Note: "n " + p}); err != nil {
			t.Fatal(err)
		}
	}
	res, err := r.b.SaveTrustedHostNote(ctx, actor(), uiapi.TrustedHostNote{Pattern: "A.example.org", Note: "changed"})
	if err != nil || res.Host.Note != "changed" {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := r.b.SaveTrustedHostNote(ctx, actor(), uiapi.TrustedHostNote{Pattern: "zz.example.org"}); code(err) != uiapi.CodeNotFound {
		t.Errorf("a note for a host that is not listed: %v", err)
	}
	asked := len(r.prover.asked)
	if asked != 2 {
		t.Errorf("a note must not ask for presence, asked %d times in total", asked)
	}
	rm, err := r.b.RemoveTrustedHost(ctx, actor(), "a.example.org")
	if err != nil || rm.Removed != "a.example.org" {
		t.Fatalf("%+v %v", rm, err)
	}
	r.validated(t, "TrustedHostRemoved", rm)
	if got := r.trustedList(); len(got) != 1 || got[0] != "b.example.org" {
		t.Fatalf("list = %v", got)
	}
	if _, err := r.b.RemoveTrustedHost(ctx, actor(), "a.example.org"); code(err) != uiapi.CodeNotFound {
		t.Errorf("a second removal: %v", err)
	}
	if strings.Contains(string(r.files.m[metaPath]), "a.example.org") {
		t.Error("the note of a removed host stayed")
	}
	if len(r.prover.asked) != asked+1 || !strings.Contains(r.prover.asked[asked], "a.example.org") {
		t.Errorf("a removal must ask for presence: %v", r.prover.asked)
	}
	want := []string{"trusted_host_add", "trusted_host_add", "trusted_host_note", "trusted_host_remove"}
	if strings.Join(r.audit, ",") != strings.Join(want, ",") {
		t.Errorf("audit = %v", r.audit)
	}
}

type fakeTaint struct {
	entries  []taint.Entry
	used     map[string]int64
	released []string
	err      error
}

func (f *fakeTaint) List() ([]taint.Entry, error)          { return f.entries, nil }
func (f *fakeTaint) TrustedUse() (map[string]int64, error) { return f.used, nil }
func (f *fakeTaint) Release(ref string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	for i, e := range f.entries {
		if strings.HasPrefix(e.ID, ref) {
			f.entries = append(f.entries[:i], f.entries[i+1:]...)
			f.released = append(f.released, ref)
			return e.ID, nil
		}
	}
	return "", taint.ErrNoSession
}

func TestTrustedHostLastUsedComesFromTheTaintStore(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.files.m[cfgPath] = []byte("taint:\n  trusted_hosts: [Git.Example.org, 10.1.0.0/16]\n")
	r.b.deps.Taint = &fakeTaint{used: map[string]int64{"git.example.org": now.UnixMilli()}}
	list, err := r.b.TrustedHosts(context.Background())
	if err != nil || len(list.Items) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	for _, h := range list.Items {
		switch h.Pattern {
		case "git.example.org":
			if h.LastUsed != "2026-12-13T10:00:00Z" || h.AddedAt != "" {
				t.Errorf("%+v", h)
			}
		case "10.1.0.0/16":
			if h.LastUsed != "" || h.Type != "cidr" {
				t.Errorf("%+v", h)
			}
		default:
			t.Errorf("unexpected %q", h.Pattern)
		}
	}
}

func TestTrustedHostsReportsAListThatDoesNotParse(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.files.m[cfgPath] = []byte("taint:\n  trusted_hosts: [git.example.org, '*.com']\n")
	list, err := r.b.TrustedHosts(context.Background())
	if err != nil || list.Problem != "invalid" || len(list.Items) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
}

func entryOf(session string, sources ...taint.Source) taint.Entry {
	return taint.Entry{ID: taint.SessionID(session), State: taint.State{Tainted: true, Tier: taint.TierUntrusted, Sources: sources}}
}

func TestReleaseSession(t *testing.T) {
	t.Parallel()
	id := taint.SessionID("s1")[:32]
	cases := []struct {
		name    string
		confirm string
		store   *fakeTaint
		prover  error
		code    string
	}{
		{"released", "release", &fakeTaint{entries: []taint.Entry{entryOf("s1")}}, nil, ""},
		{"wrong word", "yes", &fakeTaint{entries: []taint.Entry{entryOf("s1")}}, nil, uiapi.CodeBadRequest},
		{"empty word", "", &fakeTaint{entries: []taint.Entry{entryOf("s1")}}, nil, uiapi.CodeBadRequest},
		{"presence declined", "release", &fakeTaint{entries: []taint.Entry{entryOf("s1")}}, uiapi.Fail(uiapi.CodePresenceDenied, "no"), uiapi.CodePresenceDenied},
		{"no state", "release", &fakeTaint{}, nil, uiapi.CodeNotFound},
		{"ambiguous", "release", &fakeTaint{err: taint.ErrAmbiguousSession}, nil, uiapi.CodeConflict},
		{"store failure", "release", &fakeTaint{err: context.Canceled}, nil, uiapi.CodeUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.b.deps.Taint, r.prover.err = tc.store, tc.prover
			res, err := r.b.ReleaseSession(context.Background(), actor(), id, uiapi.ReleaseSession{Confirm: tc.confirm})
			if code(err) != tc.code {
				t.Fatalf("err = %v, want %q", err, tc.code)
			}
			ok := tc.code == ""
			if ok != (len(r.audit) == 1 && r.audit[0] == "session_release") || ok != (res.Released == id) {
				t.Errorf("audit = %v, result = %+v", r.audit, res)
			}
			if !ok && len(tc.store.released) != 0 {
				t.Errorf("a refused release still removed %v", tc.store.released)
			}
			if ok {
				r.validated(t, "ReleaseSessionResult", res)
			}
		})
	}
	r := newRig(t)
	if _, err := r.b.ReleaseSession(context.Background(), actor(), id, uiapi.ReleaseSession{Confirm: "release"}); code(err) != uiapi.CodeUnavailable {
		t.Errorf("without a taint store: %v", err)
	}
}
