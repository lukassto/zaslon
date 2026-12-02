package update

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestDecodeRelease(t *testing.T) {
	cfg, _ := DefaultConfig()
	g, _ := NewGitHub(cfg, nil, nil, "1")
	bad := map[string]string{
		"not json":   "<html>",
		"bad tag":    `{"tag_name":"nightly"}`,
		"draft":      `{"tag_name":"v1.0.0","draft":true}`,
		"wrong type": `{"tag_name":5}`,
	}
	for name, in := range bad {
		if _, err := g.decode([]byte(in)); !errors.Is(err, ErrBadRelease) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	rel, err := g.decode([]byte(`{"tag_name":"v1.0.0-rc.1","prerelease":true,"body":"x","assets":[{"name":"a","browser_download_url":"https://github.com/a","size":3}]}`))
	if err != nil || !rel.Prerelease || rel.Version.String() != "1.0.0-rc.1" {
		t.Fatalf("%+v %v", rel, err)
	}
	if a, ok := rel.Find("a"); !ok || a.Size != 3 {
		t.Fatal("asset lost")
	}
	if _, ok := rel.Find("zz"); ok {
		t.Fatal("found a missing asset")
	}
}

func TestNoReleaseIs404(t *testing.T) {
	cfg := splitHostConfig(t)
	h := roundTrip(func(*http.Request) (*http.Response, error) { return respond(404, "{}", nil), nil })
	g, _ := NewGitHub(cfg, h, nil, "1")
	if _, err := g.Latest(t.Context()); !errors.Is(err, ErrNoRelease) {
		t.Fatalf("err = %v", err)
	}
}

func TestAPIAnswerTooLarge(t *testing.T) {
	cfg := splitHostConfig(t)
	cfg.Limits.APIBytes = 20
	h := roundTrip(func(*http.Request) (*http.Response, error) { return respond(200, strings.Repeat("{", 100), nil), nil })
	g, _ := NewGitHub(cfg, h, nil, "1")
	if _, err := g.Latest(t.Context()); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestPlanRefusals(t *testing.T) {
	cfg, _ := DefaultConfig()
	rel := Release{Version: Version{Major: 1}, Assets: []Asset{
		{Name: "zaslon_1.0.0_linux_amd64.tar.gz", URL: "http://github.com/x"},
		{Name: "checksums.txt", URL: "https://github.com/c"},
		{Name: "checksums.txt.sigstore.json", URL: "https://github.com/b"},
		{Name: "zaslon_1.0.0_darwin_arm64.tar.gz", URL: "https://evil.test/x"},
		{Name: "zaslon_1.0.0_darwin_amd64.tar.gz", URL: "::"},
	}}
	for plat, want := range map[Platform]error{
		{"linux", "amd64"}:   ErrInsecureURL,
		{"darwin", "arm64"}:  ErrHostNotAllowed,
		{"darwin", "amd64"}:  ErrInsecureURL,
		{"windows", "arm64"}: ErrNoAsset,
		{"freebsd", "amd64"}: ErrUnsupportedPlatform,
	} {
		if _, err := NewPlan(cfg, rel, plat); !errors.Is(err, want) {
			t.Errorf("%v: err = %v, want %v", plat, err, want)
		}
	}
	rel.Assets = rel.Assets[:3]
	rel.Assets[0].URL = "https://github.com/a"
	p, err := NewPlan(cfg, rel, Platform{"linux", "amd64"})
	if err != nil || p.BinaryName != "zaslon" || p.Format != "tar.gz" {
		t.Fatalf("%+v %v", p, err)
	}
	rel.Assets = append(rel.Assets, Asset{Name: "zaslon_1.0.0_windows_amd64.zip", URL: "https://github.com/w"})
	if p, err = NewPlan(cfg, rel, Platform{"windows", "amd64"}); err != nil || p.BinaryName != "zaslon.exe" || p.Format != "zip" {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestErrorStrings(t *testing.T) {
	e := newErr(nil, "k")
	if e.Error() != "k" || e.Unwrap() != nil {
		t.Fatal("bare error")
	}
	if !strings.Contains(newErr(ErrLocked, "k").Error(), "another update") {
		t.Fatal("class lost")
	}
}

func TestNewHTTPClientDefaults(t *testing.T) {
	cfg, _ := DefaultConfig()
	c := NewHTTPClient(cfg, nil)
	if c.Timeout != cfg.Timeouts.Download {
		t.Fatal("timeout")
	}
	if err := c.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("err = %v", err)
	}
}

func TestEnvRefusalIgnoresBlankValues(t *testing.T) {
	cfg, _ := DefaultConfig()
	if err := refuseInAgentSession(cfg, func(string) string { return "  " }); err != nil {
		t.Fatal(err)
	}
	if err := refuseInAgentSession(cfg, nil); err != nil {
		t.Fatal(err)
	}
}
