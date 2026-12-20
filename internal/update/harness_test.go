package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/steps"
)

// fakeClock is a settable Clock.
type fakeClock struct {
	now time.Time
	// step moves the clock on every reading, for tests that need time to pass.
	step time.Duration
}

func (c *fakeClock) Now() time.Time {
	t := c.now
	c.now = c.now.Add(c.step)
	return t
}

// fakeRunner answers every command through fn and records the calls.
type fakeRunner struct {
	mu    sync.Mutex
	calls []string
	fn    func(path string, args []string) ([]byte, error)
}

func (r *fakeRunner) Run(_ context.Context, path string, args []string) ([]byte, error) {
	r.mu.Lock()
	r.calls = append(r.calls, path+" "+strings.Join(args, " "))
	r.mu.Unlock()
	return r.fn(path, args)
}

type fakeFinder struct{ path string }

func (f fakeFinder) LookPath(name string) (string, error) {
	if f.path == "" {
		return "", fmt.Errorf("%s not found", name)
	}
	return f.path, nil
}

// binFinder resolves names through a map, so gh and cosign can differ.
type binFinder map[string]string

func (f binFinder) LookPath(name string) (string, error) {
	if p, ok := f[name]; ok {
		return p, nil
	}
	return "", fmt.Errorf("%s not found", name)
}

type fakePrompter struct {
	interactive bool
	answer      bool
	asked       []string
	defaults    []bool
}

func (p *fakePrompter) Interactive() bool { return p.interactive }

func (p *fakePrompter) Confirm(q string, defaultYes bool) (bool, error) {
	p.asked = append(p.asked, q)
	p.defaults = append(p.defaults, defaultYes)
	return p.answer, nil
}

func tarGz(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Mode: 0o755, Size: int64(len(e.data)), Typeflag: e.typ, Linkname: e.link}
		if hdr.Typeflag == 0 {
			hdr.Typeflag = tar.TypeReg
		}
		if hdr.Typeflag != tar.TypeReg {
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := tw.Write(e.data); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type tarEntry struct {
	name string
	data []byte
	typ  byte
	link string
}

func zipOf(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		h.SetMode(e.mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type zipEntry struct {
	name string
	data []byte
	mode os.FileMode
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// fixture is a fake release server plus a target binary on disk.
type fixture struct {
	t        *testing.T
	srv      *httptest.Server
	cfg      Config
	version  string
	files    map[string][]byte // served under /dl/<name>
	redirect map[string]string // /dl/<name> -> Location
	status   map[string]int
	notes    string
	tokens   []string // Authorization headers seen
	tagReply string   // overrides the tag the API answers with
	dir      string
	target   string
	clock    *fakeClock
	runner   *fakeRunner
	prompter *fakePrompter
	env      map[string]string
	platform Platform
	// finder resolves gh and cosign, nil means both are installed.
	finder PathFinder
	// cosignVersion is what cosign version prints.
	cosignVersion string
	// screen is what the output is, plain by default.
	screen Screen
	look   steps.Config
	// published is the publication time the API answers with.
	published string
	// apiSize, when set, is the size the API reports for every asset.
	apiSize int
	// current is the running version, 1.0.0 when empty.
	current string
}

const (
	oldBinary = "#!old-binary"
	newBinary = "#!new-binary"
)

func newFixture(t *testing.T, platform Platform) *fixture {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{
		t: t, cfg: cfg, version: "1.2.0", files: map[string][]byte{}, redirect: map[string]string{},
		status: map[string]int{}, notes: "Fixes things.\nSecond line.", platform: platform,
		clock:    &fakeClock{now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)},
		prompter: &fakePrompter{interactive: true, answer: true},
		env:      map[string]string{}, cosignVersion: "v3.1.6", published: "2026-12-20T10:00:00Z",
	}
	f.look, _ = steps.DefaultConfig()
	f.srv = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	f.cfg.APIBaseURL = f.srv.URL
	f.cfg.AllowedHosts = []string{"127.0.0.1"}
	f.runner = &fakeRunner{fn: f.defaultRun}
	f.dir = t.TempDir()
	f.target = filepath.Join(f.dir, "bin", hostExe(f.cfg.Assets.BinaryName+f.cfg.Assets.BinarySuffix[platform.GOOS]))
	if err := os.MkdirAll(filepath.Dir(f.target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.target, []byte(oldBinary), 0o755); err != nil {
		t.Fatal(err)
	}
	f.publish()
	return f
}

// defaultRun makes gh and cosign succeed and every other binary report the release version.
func (f *fixture) defaultRun(path string, args []string) ([]byte, error) {
	switch filepath.Base(path) {
	case "gh":
		return []byte("Loaded digest sha256:... ok"), nil
	case "cosign":
		if args[0] == "version" {
			return []byte("GitVersion:    " + f.cosignVersion + "\n"), nil
		}
		return []byte("Verified OK"), nil
	}
	return []byte("zaslon " + f.version + " (abc1234, 2026-12-01)\n"), nil
}

// publish builds the archive and checksums for f.version and platform.
func (f *fixture) publish() {
	f.t.Helper()
	a := f.cfg.Assets
	bin := a.BinaryName + a.BinarySuffix[f.platform.GOOS]
	name := fmt.Sprintf("%s_%s_%s_%s", a.Project, f.version, f.platform.GOOS, f.platform.GOARCH)
	var archive []byte
	if a.ArchiveFormats[defaultKey] == "tar.gz" && f.platform.GOOS != "windows" {
		name += ".tar.gz"
		archive = tarGz(f.t, tarEntry{name: "LICENSE", data: []byte("MIT")}, tarEntry{name: bin, data: []byte(newBinary)})
	} else {
		name += ".zip"
		archive = zipOf(f.t, zipEntry{name: "LICENSE", data: []byte("MIT"), mode: 0o644}, zipEntry{name: bin, data: []byte(newBinary), mode: 0o755})
	}
	f.files[name] = archive
	f.files["checksums.txt"] = []byte(sum(archive) + "  " + name + "\n" + strings.Repeat("0", 64) + "  other_file.zip\n")
	f.files["checksums.txt.sigstore.json"] = []byte(`{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json"}`)
}

func (f *fixture) archiveName() string {
	for n := range f.files {
		if n != "checksums.txt" && n != "checksums.txt.sigstore.json" {
			return n
		}
	}
	return ""
}

func (f *fixture) serve(w http.ResponseWriter, r *http.Request) {
	f.tokens = append(f.tokens, r.Header.Get("Authorization"))
	switch {
	case strings.HasPrefix(r.URL.Path, "/repos/"):
		f.serveAPI(w, r)
	case strings.HasPrefix(r.URL.Path, "/dl/"):
		name := strings.TrimPrefix(r.URL.Path, "/dl/")
		if loc, ok := f.redirect[name]; ok {
			http.Redirect(w, r, loc, http.StatusFound)
			return
		}
		if st, ok := f.status[name]; ok {
			w.WriteHeader(st)
			return
		}
		data, ok := f.files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	default:
		http.NotFound(w, r)
	}
}

func (f *fixture) serveAPI(w http.ResponseWriter, r *http.Request) {
	tag := "v" + f.version
	if _, after, ok := strings.Cut(r.URL.Path, "/tags/"); ok {
		tag = after
	}
	if f.tagReply != "" {
		tag = f.tagReply
	}
	type asset struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int    `json:"size"`
	}
	rel := struct {
		TagName string  `json:"tag_name"`
		Body    string  `json:"body"`
		HTMLURL string  `json:"html_url"`
		Pub     string  `json:"published_at"`
		Draft   bool    `json:"draft"`
		Assets  []asset `json:"assets"`
	}{TagName: tag, Body: f.notes, HTMLURL: f.srv.URL + "/release", Pub: f.published}
	for n, d := range f.files {
		rel.Assets = append(rel.Assets, asset{Name: n, URL: f.srv.URL + "/dl/" + n, Size: f.sizeOf(d)})
	}
	_ = json.NewEncoder(w).Encode(rel)
}

// command builds the Command under test with the real file system.
func (f *fixture) command() *Command {
	f.t.Helper()
	c, err := New(f.cfg, f.deps())
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func (f *fixture) deps() Deps {
	return Deps{
		HTTP: NewHTTPClient(f.cfg, f.srv.Client().Transport), FS: OSFS{}, Runner: f.runner,
		Finder: f.pathFinder(), Validator: SettingsValidator{}, Clock: f.clock,
		Prompter: f.prompter, Env: func(k string) string { return f.env[k] },
		Platform: f.platform, Screen: f.screen, Look: f.look, Target: f.target, ProjectDir: "", CurrentVersion: f.currentVersion(),
	}
}

func (f *fixture) run(args ...string) (string, error) {
	f.t.Helper()
	var out bytes.Buffer
	err := f.command().Run(context.Background(), args, &out)
	return out.String(), err
}

func (f *fixture) targetContent() string {
	f.t.Helper()
	b, err := os.ReadFile(f.target)
	if err != nil {
		f.t.Fatal(err)
	}
	return string(b)
}

// leftovers lists what an update left in the target directory besides the binary.
func (f *fixture) leftovers() []string {
	f.t.Helper()
	entries, err := os.ReadDir(filepath.Dir(f.target))
	if err != nil {
		f.t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if e.Name() != filepath.Base(f.target) {
			names = append(names, e.Name())
		}
	}
	return names
}

func (f *fixture) pathFinder() PathFinder {
	if f.finder != nil {
		return f.finder
	}
	return binFinder{"gh": "/usr/bin/gh", "cosign": "/usr/bin/cosign"}
}

// verifierTool answers gh and cosign like defaultRun and reports whether the call was one of theirs.
func (f *fixture) verifierTool(path string, args []string) (out []byte, handled bool, err error) {
	if b := filepath.Base(path); b == "gh" || b == "cosign" {
		out, err = f.defaultRun(path, args)
		return out, true, err
	}
	return nil, false, nil
}

// failTool makes one subcommand of gh or cosign fail with detail.
func (f *fixture) failTool(tool, sub, detail string) {
	f.runner.fn = func(path string, args []string) ([]byte, error) {
		if filepath.Base(path) == tool && args[0] == sub {
			return []byte(detail), errors.New("exit status 1")
		}
		return f.defaultRun(path, args)
	}
}

// hostExe adds ".exe" to a binary name when the tests run on Windows, whatever
// platform a fixture pretends to be: the host decides which file counts as executable.
func hostExe(name string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(name, ".exe") {
		return name + ".exe"
	}
	return name
}

// sizeOf is the size the API reports for a file.
func (f *fixture) sizeOf(d []byte) int {
	if f.apiSize > 0 {
		return f.apiSize
	}
	return len(d)
}

func (f *fixture) currentVersion() string {
	if f.current != "" {
		return f.current
	}
	return "1.0.0"
}
