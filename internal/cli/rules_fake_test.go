package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/update"
	"github.com/lukassto/zaslon/internal/version"
)

// releaseServer is a fake GitHub with one release whose files the test sets.
type releaseServer struct {
	srv     *httptest.Server
	version string
	files   map[string][]byte
	// gh answers the attestation check: nil means it passes.
	gh error
	// cosign is the failure of `cosign verify-blob`, with its message.
	cosign       error
	cosignDetail string
}

type ghRunner struct{ s *releaseServer }

func (r ghRunner) Run(_ context.Context, path string, args []string) ([]byte, error) {
	if filepath.Base(path) == "cosign" {
		switch {
		case args[0] == "version":
			return []byte("GitVersion:    v3.1.6\n"), nil
		case r.s.cosign != nil:
			return []byte(r.s.cosignDetail), r.s.cosign
		}
		return []byte("Verified OK"), nil
	}
	if r.s.gh != nil && args[0] == "attestation" {
		return []byte("no matching attestation"), r.s.gh
	}
	return []byte("ok"), nil
}

func (ghRunner) LookPath(name string) (string, error) { return "/usr/bin/" + name, nil }

// bundleOf builds the archive of a bundle with the built-in sources, after edit.
func bundleOf(t *testing.T, ver string, edit func(map[string][]byte)) []byte {
	t.Helper()
	files, err := policy.BundleFiles(ver, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(files)
	}
	raw, err := policy.BundleArchive(files, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// rehashed makes the manifest of an edited file set agree with its files.
func rehashed(t *testing.T, files map[string][]byte, edit func(*policy.Manifest)) {
	t.Helper()
	var m policy.Manifest
	if err := json.Unmarshal(files["manifest.json"], &m); err != nil {
		t.Fatal(err)
	}
	m.Files = map[string]string{}
	for n, d := range files {
		if n != "manifest.json" {
			s := sha256.Sum256(d)
			m.Files[n] = hex.EncodeToString(s[:])
		}
	}
	if edit != nil {
		edit(&m)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	files["manifest.json"] = raw
}

// publish serves bundle as the rules bundle of version ver, with a checksums
// file that lists it under sum (the true hash when sum is empty).
func (s *releaseServer) publish(ver string, bundle []byte, sum string) {
	s.version = ver
	name := "zaslon-rules_" + ver + ".tar.gz"
	if sum == "" {
		h := sha256.Sum256(bundle)
		sum = hex.EncodeToString(h[:])
	}
	s.files = map[string][]byte{
		name: bundle, "checksums.txt": []byte(sum + "  " + name + "\n"),
		"checksums.txt.sigstore.json": []byte(`{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json"}`),
	}
}

// newReleaseServer starts the server and wires it into the harness.
func newReleaseServer(t *testing.T, h *harness) *releaseServer {
	t.Helper()
	s := &releaseServer{}
	s.srv = httptest.NewTLSServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	h.env.TempDir = func(pattern string) (string, func(), error) { return t.TempDir(), func() {}, nil }
	h.env.Update = UpdateWire{
		HTTP:   &http.Client{Transport: s.srv.Client().Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		Runner: ghRunner{s}, Finder: ghRunner{s},
		Tune: func(c *update.Config) {
			c.APIBaseURL = s.srv.URL
			c.AllowedHosts = []string{"127.0.0.1"}
		},
	}
	return s
}

func (s *releaseServer) serve(w http.ResponseWriter, r *http.Request) {
	if name, ok := strings.CutPrefix(r.URL.Path, "/dl/"); ok {
		if d, found := s.files[name]; found {
			_, _ = w.Write(d)
			return
		}
		http.NotFound(w, r)
		return
	}
	type asset struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int    `json:"size"`
	}
	rel := struct {
		TagName string  `json:"tag_name"`
		HTMLURL string  `json:"html_url"`
		Assets  []asset `json:"assets"`
	}{TagName: "v" + s.version, HTMLURL: s.srv.URL + "/release"}
	for n, d := range s.files {
		rel.Assets = append(rel.Assets, asset{Name: n, URL: s.srv.URL + "/dl/" + n, Size: len(d)})
	}
	_ = json.NewEncoder(w).Encode(rel)
}

// asBinary makes the tests run as a release binary of this version.
func asBinary(t *testing.T, v string) {
	t.Helper()
	old := version.Version
	version.Version = v
	t.Cleanup(func() { version.Version = old })
}

type policyManifest = policy.Manifest

var errGH = errors.New("exit status 1")

func (h *harness) tty(answer string) {
	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(answer)), nil }
}
