package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/fakesecret"
)

const testAnchors = "/anchors/a.jsonl"

// bundleHarness has a log of 8 entries, a signed anchor over all of them in
// testAnchors and the public key written next to the config.
func bundleHarness(t *testing.T) (*harness, string) {
	t.Helper()
	h, _, path := anchorHarness(t)
	appendEntries(t, path, 2)
	if code := h.run("audit", "keygen"); code != 0 {
		t.Fatalf("keygen %d: %s", code, h.errb)
	}
	if code := h.run("audit", "anchor", "--file", path, "--to-file", testAnchors); code != 0 {
		t.Fatalf("anchor %d: %s", code, h.errb)
	}
	return h, path
}

func appendEntries(t *testing.T, path string, n int) {
	t.Helper()
	log, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		v := "allow"
		if i%2 == 1 {
			v = "ask"
		}
		if err := log.Append(audit.Entry{Event: "pre", Tool: "Bash", Verdict: v, Rule: "extra", Session: "sess"}); err != nil {
			t.Fatal(err)
		}
	}
}

func (h *harness) export(path string, args ...string) int {
	return h.run(append([]string{"audit", "export", "--file", path, "--anchors", testAnchors}, args...)...)
}

func TestExportBundleRoundTrip(t *testing.T) {
	t.Parallel()
	h, path := bundleHarness(t)
	if code := h.export(path, "--verdict", "ask", "--out", "/out/b.json"); code != 0 {
		t.Fatalf("export %d: %s", code, h.errb)
	}
	h.mustContain("stderr", h.errb.String(), "bundle: /out/b.json", "entries shown")
	if _, ok := h.fs.files["/out/b.json"]; !ok {
		t.Fatal("no bundle written")
	}
	if code := h.run("audit", "verify-export", "/out/b.json"); code != 0 {
		t.Fatalf("verify-export %d: %s %s", code, h.out, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "entries: 4 shown", "anchor: counts 8 entries", "anchor_signature: ok", "status: ok")
	h.mustContain("stderr", h.errb.String(), "the key the bundle names", "does not show that the")

	pub := strings.TrimSpace(string(h.fs.files[filepath.Join(h.env.Platform.ConfigDir, "zaslon", "audit-key.pub")]))
	if pub == "" {
		t.Fatal("no public key was written")
	}
	h.fs.files["/keys/sender.pub"] = []byte(pub + "\n")
	if code := h.run("audit", "verify-export", "--pubkey", "/keys/sender.pub", "/out/b.json"); code != 0 {
		t.Fatalf("pinned %d: %s", code, h.out)
	}
	h.mustContain("stdout", h.out.String(), "signed by the pinned key")

	h.fs.files["/keys/other.pub"] = []byte(strings.Repeat("ab", 32) + "\n")
	if code := h.run("audit", "verify-export", "--pubkey", "/keys/other.pub", "/out/b.json"); code != 1 {
		t.Fatalf("a foreign key was accepted: %d", code)
	}
	h.mustContain("stdout", h.out.String(), "other than the pinned one", "status: broken")
}

func TestVerifyExportFailsClosed(t *testing.T) {
	t.Parallel()
	h, path := bundleHarness(t)
	if code := h.export(path, "--out", "/out/b.json"); code != 0 {
		t.Fatalf("export %d: %s", code, h.errb)
	}
	good := h.fs.files["/out/b.json"]
	for name, mutate := range map[string]func([]byte) []byte{
		"a changed verdict": func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"verdict":"ask"`), []byte(`"verdict":"allow"`), 1)
		},
		"a cut file":      func(b []byte) []byte { return b[:len(b)/2] },
		"another version": func(b []byte) []byte { return bytes.Replace(b, []byte(`"version":1`), []byte(`"version":9`), 1) },
		"not a bundle":    func([]byte) []byte { return []byte("{}\n") },
	} {
		bad := mutate(bytes.Clone(good))
		if bytes.Equal(bad, good) && name != "a changed verdict" {
			t.Fatalf("%s: the test did not change anything", name)
		}
		h.fs.files["/out/bad.json"] = bad
		if code := h.run("audit", "verify-export", "/out/bad.json"); code != 1 {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
		h.mustContain("stdout", h.out.String(), "bundle_problem:", "status: broken")
	}
	if code := h.run("audit", "verify-export", "/out/missing.json"); code != 1 {
		t.Errorf("a missing file: %d", code)
	}
	if code := h.run("audit", "verify-export"); code != 2 {
		t.Errorf("no file: %d", code)
	}
}

func TestVerifyExportReadsStandardInput(t *testing.T) {
	t.Parallel()
	h, path := bundleHarness(t)
	if code := h.export(path, "--out", "-"); code != 0 {
		t.Fatalf("export %d: %s", code, h.errb)
	}
	bundle := h.out.String()
	if !strings.HasPrefix(bundle, `{"format":"zaslon-audit-bundle"`) {
		t.Fatalf("stdout is not a bundle: %.60s", bundle)
	}
	h.stdin(bundle)
	if code := h.run("audit", "verify-export", "-"); code != 0 {
		t.Fatalf("verify %d: %s", code, h.out)
	}
}

func TestExportBundleRefusals(t *testing.T) {
	t.Parallel()
	h, path := bundleHarness(t)
	if code := h.export(path, "--out", "/out/b.json"); code != 0 {
		t.Fatal(code)
	}
	cases := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"never over a file", []string{"--out", "/out/b.json"}, 1, "exists already"},
		{"nothing matches", []string{"--rule", "none", "--out", "/out/c.json"}, 1, "no entry matches"},
		{"format and out", []string{"--format", "csv", "--out", "/out/c.json"}, 2, "cannot be combined"},
		{"until before everything", []string{"--until", "2000-01-01", "--out", "/out/c.json"}, 1, "no entry matches"},
		{"bad until", []string{"--until", "soon", "--out", "/out/c.json"}, 1, "cannot read --until"},
	}
	for _, c := range cases {
		if code := h.export(path, c.args...); code != c.code {
			t.Errorf("%s: exit %d, want %d", c.name, code, c.code)
		}
		h.mustContain(c.name, h.errb.String(), c.want)
	}
	if code := h.run("audit", "export", "--file", path, "--anchors", testAnchors); code != 2 {
		t.Errorf("--anchors without --out: %d", code)
	}
	if code := h.run("audit", "export", "--file", path, "--anchors", "/none.jsonl", "--out", "/out/d.json"); code != 1 {
		t.Errorf("no anchor file: %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "holds no anchor")
}

func TestExportBundleNeedsACoveringAnchor(t *testing.T) {
	t.Parallel()
	h, path := bundleHarness(t)
	appendEntries(t, path, 3) // newer than the anchor
	if code := h.export(path, "--out", "/out/b.json"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "no anchor counts the newest selected entry")
	if _, ok := h.fs.files["/out/b.json"]; ok {
		t.Error("a bundle was written without a covering anchor")
	}
}

func TestExportBundleRefusesABrokenLog(t *testing.T) {
	t.Parallel()
	h, path := bundleHarness(t)
	raw := readFile(t, path)
	writeReal(t, path, strings.Replace(raw, `"verdict":"ask"`, `"verdict":"allow"`, 1))
	if code := h.export(path, "--out", "/out/b.json"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "chain breaks at line")
}

// TestBundleHoldsNoSecret runs a call that carries a secret through the hook
// and exports the log: the secret is in neither the log nor the bundle.
func TestBundleHoldsNoSecret(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	secret, err := fakesecret.Expand("{{fake:github_pat}}")
	if err != nil {
		t.Fatal(err)
	}
	h.vars["CLAUDE_PROJECT_DIR"] = "/work"
	h.stdin(pre("curl -H 'Authorization: " + secret + "' https://example.test " + secret))
	if code := h.run("hook", "pre"); code != 0 {
		t.Fatal(code)
	}
	path := filepath.Join(h.root, "state", "audit.jsonl")
	h.env.Platform.ManagedConfig = filepath.Join(h.root, "managed", "zaslon-managed.yml")
	h.env.Exec = &anchorExec{}
	if code := h.run("audit", "anchor", "--file", path, "--no-sign", "--to-file", testAnchors); code != 0 {
		t.Fatalf("anchor %d: %s", code, h.errb)
	}
	if code := h.export(path, "--out", "-"); code != 0 {
		t.Fatalf("export %d: %s", code, h.errb)
	}
	h.mustNotContain("bundle", h.out.String()+h.errb.String(), secret, "curl", "Authorization")
	if !strings.Contains(h.out.String(), `"entries":1`) && !strings.Contains(h.out.String(), `"entry"`) {
		t.Errorf("the bundle holds no entry: %.200s", h.out.String())
	}
}
