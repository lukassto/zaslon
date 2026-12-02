package update

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// rulesFixture publishes a rules bundle next to the binary archive.
func rulesFixture(t *testing.T, bundle []byte) (*fixture, *Rules) {
	t.Helper()
	f := newFixture(t, Platform{GOOS: "linux", GOARCH: "amd64"})
	const name = "zaslon-rules_1.2.0.tar.gz"
	f.files[name] = bundle
	f.files["checksums.txt"] = append(f.files["checksums.txt"], []byte(sum(bundle)+"  "+name+"\n")...)
	f.files["checksums.txt.sigstore.json"] = []byte(`{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json"}`)
	r, err := NewRules(f.cfg, RulesDeps{
		HTTP: NewHTTPClient(f.cfg, f.srv.Client().Transport), FS: OSFS{}, Runner: f.runner,
		Finder: f.pathFinder(), Clock: f.clock, StageDir: t.TempDir(),
		Env: func(k string) string { return f.env[k] }, CurrentVersion: "1.0.0",
	})
	if err != nil {
		t.Fatal(err)
	}
	return f, r
}

func TestRulesCheckAndFetch(t *testing.T) {
	bundle := []byte("bundle bytes")
	f, r := rulesFixture(t, bundle)
	res, err := r.Check(context.Background(), "1.0.0", "")
	if err != nil || res.Relation != RelationNewer || res.Release.Version.String() != "1.2.0" {
		t.Fatalf("check: %+v %v", res, err)
	}
	got, err := r.Fetch(context.Background(), res.Release)
	if err != nil || !bytes.Equal(got, bundle) {
		t.Fatalf("fetch: %q %v", got, err)
	}
	// The same verifier ran as for a binary update: gh attestation verify on checksums.txt.
	// The same chain as the binary: cosign on checksums.txt, then gh on the bundle.
	calls := strings.Join(f.runner.calls, "\n")
	if !strings.Contains(calls, "verify-blob") || !strings.Contains(calls, "attestation verify") || !strings.Contains(calls, "zaslon-rules_1.2.0.tar.gz") {
		t.Errorf("verifier calls: %v", f.runner.calls)
	}
	if left, _ := os.ReadDir(r.deps.StageDir); len(left) != 0 {
		t.Errorf("stage left behind: %v", left)
	}
	if res, err := r.Check(context.Background(), "1.2.0", ""); err != nil || res.Relation != RelationSame {
		t.Errorf("same version: %+v %v", res, err)
	}
}

func TestRulesFetchRefusesWhatABinaryUpdateRefuses(t *testing.T) {
	cases := map[string]struct {
		edit func(*fixture)
		want error
	}{
		"wrong hash": {func(f *fixture) { f.files["zaslon-rules_1.2.0.tar.gz"] = []byte("tampered") }, ErrChecksumMismatch},
		"not in the checksums": {func(f *fixture) {
			f.files["checksums.txt"] = []byte(strings.Repeat("0", 64) + "  other.zip\n")
		}, ErrChecksumMissing},
		"no asset":        {func(f *fixture) { delete(f.files, "zaslon-rules_1.2.0.tar.gz") }, ErrNoAsset},
		"bad attestation": {func(f *fixture) { f.failTool("gh", "attestation", "no attestation") }, ErrAttestationFailed},
		"wrong signature": {func(f *fixture) { f.failTool("cosign", "verify-blob", "no matching signatures") }, ErrSignatureFailed},
		"wrong identity": {func(f *fixture) {
			f.failTool("cosign", "verify-blob", "none of the expected identities matched what was in the certificate")
		}, ErrSignatureFailed},
		"missing signature bundle": {func(f *fixture) { delete(f.files, "checksums.txt.sigstore.json") }, ErrSignatureMissing},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f, r := rulesFixture(t, []byte("bundle bytes"))
			res, err := r.Check(context.Background(), "1.0.0", "")
			if err != nil {
				t.Fatal(err)
			}
			c.edit(f)
			if name == "no asset" || name == "missing signature bundle" {
				res, _ = r.Check(context.Background(), "1.0.0", "")
			}
			if _, err := r.Fetch(context.Background(), res.Release); !errors.Is(err, c.want) {
				t.Fatalf("error %v, want %v", err, c.want)
			}
		})
	}
}

func TestRulesFetchHonoursTheSizeLimit(t *testing.T) {
	_, r := rulesFixture(t, bytes.Repeat([]byte("x"), 64))
	r.cfg.Limits.RulesBytes = 16
	res, err := r.Check(context.Background(), "1.0.0", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Fetch(context.Background(), res.Release); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("error %v", err)
	}
}

func TestNewRulesNeedsItsDependencies(t *testing.T) {
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewRules(cfg, RulesDeps{}); err == nil {
		t.Error("empty dependencies accepted")
	}
}
