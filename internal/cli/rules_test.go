package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// stateFile is a file of the rules store in the harness.
func (h *harness) stateFile(name string) string {
	return filepath.Join(h.vars["ZASLON_STATE_DIR"], "rules", name)
}

func (h *harness) installed(name string) bool {
	_, ok := h.fs.files[h.stateFile(name)]
	return ok
}

// lessStrict edits the bundle so that one deny of a non-guard pack becomes ask.
func lessStrict(files map[string][]byte) {
	f := files["packs/selfdisable.yaml"]
	files["packs/selfdisable.yaml"] = []byte(strings.Replace(string(f),
		"id: selfdisable.nested-settings-untrusted\n    verdict: deny", "id: selfdisable.nested-settings-untrusted\n    verdict: ask", 1))
}

func TestRulesStatusAndListWithoutBundle(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asBinary("1.0.0")
	if code := h.run("rules", "status"); code != ExitOK {
		t.Fatalf("status exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "No rules bundle is installed")
	if code := h.run("rules", "list"); code != ExitOK {
		t.Fatalf("list exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "git:", "built in")
	if code := h.run("rules"); code != ExitUsage {
		t.Errorf("no subcommand: %d", code)
	}
	if code := h.run("rules", "frobnicate"); code != ExitUsage {
		t.Errorf("unknown subcommand: %d", code)
	}
}

func TestRulesUpdateTighteningInstallsAfterOneConfirmation(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asBinary("1.0.0")
	s := newReleaseServer(t, h)
	s.publish("1.2.0", bundleOf(t, "1.2.0", nil), "")

	if code := h.run("rules", "update", "--check"); code != ExitOK {
		t.Fatalf("check exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "newer rules bundle is available: 1.2.0")
	if h.installed("current.tar.gz") {
		t.Fatal("--check installed something")
	}
	h.run("rules", "status")
	h.mustContain("stdout", h.out.String(), "newer rules bundle 1.2.0 was found")

	if code := h.run("rules", "update", "--dry-run"); code != ExitOK || h.installed("current.tar.gz") {
		t.Fatalf("dry run: %d installed=%v", code, h.installed("current.tar.gz"))
	}

	if code := h.run("rules", "update"); code != ExitOK {
		t.Fatalf("update exit %d: %s%s", code, h.out, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "ask -> deny: 0", "Rules bundle 1.2.0 is installed")
	h.mustNotContain("stdout", h.out.String(), "less strict")
	h.run("rules", "status")
	h.mustContain("stdout", h.out.String(), "Rules bundle 1.2.0 is installed")
	h.run("rules", "list")
	h.mustContain("stdout", h.out.String(), "bundle 1.2.0")

	if code := h.run("rules", "update"); code != ExitOK {
		t.Fatalf("second update: %d", code)
	}
	h.mustContain("stdout", h.out.String(), "up to date")
}

func TestRulesUpdateNeedsTheTerminal(t *testing.T) {
	t.Parallel()
	cases := map[string]func(*harness){
		"no terminal": func(h *harness) { h.env.Tty = nil },
		"answer no":   func(h *harness) { h.tty("n\n") },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.asBinary("1.0.0")
			newReleaseServer(t, h).publish("1.2.0", bundleOf(t, "1.2.0", nil), "")
			setup(h)
			if code := h.run("rules", "update"); code != ExitFail {
				t.Fatalf("exit %d", code)
			}
			if h.installed("current.tar.gz") {
				t.Error("a bundle was installed without a yes")
			}
		})
	}
}

func TestRulesUpdateShowsWeakeningAndAsksSeparately(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asBinary("1.0.0")
	newReleaseServer(t, h).publish("1.2.0", bundleOf(t, "1.2.0", func(f map[string][]byte) {
		lessStrict(f)
		rehashed(t, f, nil)
	}), "")
	h.tty("n\n")
	if code := h.run("rules", "update"); code != ExitFail {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stdout", h.out.String(), "deny -> ask: 2", "less strict")
	if h.installed("current.tar.gz") {
		t.Error("installed after a no")
	}
	h.tty("y\n")
	if code := h.run("rules", "update"); code != ExitOK {
		t.Fatalf("after yes: %d %s", code, h.errb)
	}
	if !h.installed("current.tar.gz") {
		t.Error("not installed after a yes")
	}
}

func TestRulesUpdateRefusesTamperedBundles(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		set  func(*testing.T, *releaseServer)
		want string
	}{
		"wrong checksum": {func(t *testing.T, s *releaseServer) {
			t.Helper()
			s.publish("1.2.0", bundleOf(t, "1.2.0", nil), strings.Repeat("0", 64))
		}, "does not match the checksums file"},
		"bad attestation": {func(t *testing.T, s *releaseServer) {
			t.Helper()
			s.publish("1.2.0", bundleOf(t, "1.2.0", nil), "")
			s.gh = errGH
		}, "attestation"},
		"wrong signature": {func(t *testing.T, s *releaseServer) {
			t.Helper()
			s.publish("1.2.0", bundleOf(t, "1.2.0", nil), "")
			s.cosign, s.cosignDetail = errGH, "no matching signatures"
		}, "signature"},
		"wrong identity": {func(t *testing.T, s *releaseServer) {
			t.Helper()
			s.publish("1.2.0", bundleOf(t, "1.2.0", nil), "")
			s.cosign, s.cosignDetail = errGH, "none of the expected identities matched what was in the certificate"
		}, "identities"},
		"missing signature bundle": {func(t *testing.T, s *releaseServer) {
			t.Helper()
			s.publish("1.2.0", bundleOf(t, "1.2.0", nil), "")
			delete(s.files, "checksums.txt.sigstore.json")
		}, "signature"},
		"schema too high": {func(t *testing.T, s *releaseServer) {
			t.Helper()
			s.publish("1.2.0", bundleOf(t, "1.2.0", func(f map[string][]byte) { rehashed(t, f, func(m *policyManifest) { m.Schema = 99 }) }), "")
		}, "newer rule format"},
		"binary range": {func(t *testing.T, s *releaseServer) {
			t.Helper()
			s.publish("1.2.0", bundleOf(t, "1.2.0", func(f map[string][]byte) { rehashed(t, f, func(m *policyManifest) { m.MinBinary = "9.0.0" }) }), "")
		}, "does not fit this binary"},
		"changed file": {func(t *testing.T, s *releaseServer) {
			t.Helper()
			s.publish("1.2.0", bundleOf(t, "1.2.0", func(f map[string][]byte) { f["packs/git.yaml"] = append(f["packs/git.yaml"], "# x\n"...) }), "")
		}, "damaged or malformed"},
		"weakens a guard pack": {func(t *testing.T, s *releaseServer) {
			t.Helper()
			s.publish("1.2.0", bundleOf(t, "1.2.0", func(f map[string][]byte) {
				f["packs/selfprotect.yaml"] = []byte(strings.Replace(string(f["packs/selfprotect.yaml"]), "verdict: deny", "verdict: ask", 1))
				rehashed(t, f, nil)
			}), "")
		}, "weaken the rules that protect Zaslon"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.asBinary("1.0.0")
			c.set(t, newReleaseServer(t, h))
			if code := h.run("rules", "update"); code != ExitFail {
				t.Fatalf("exit %d: %s", code, h.out)
			}
			h.mustContain("stderr", h.errb.String(), c.want)
			if h.installed("current.tar.gz") {
				t.Error("a refused bundle was installed")
			}
		})
	}
}

func TestRulesUpdateRefusesADowngrade(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asBinary("1.0.0")
	s := newReleaseServer(t, h)
	s.publish("1.3.0", bundleOf(t, "1.3.0", nil), "")
	if code := h.run("rules", "update"); code != ExitOK {
		t.Fatalf("first: %d %s", code, h.errb)
	}
	s.publish("1.2.0", bundleOf(t, "1.2.0", nil), "")
	if code := h.run("rules", "update"); code != ExitFail { // the latest release is older than the installed bundle
		t.Fatalf("older release: %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "not newer")
	if code := h.run("rules", "update", "--version", "1.2.0"); code != ExitFail {
		t.Fatalf("pinned older release: %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "not newer")
}

func TestRulesRollback(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asBinary("1.0.0")
	s := newReleaseServer(t, h)
	s.publish("1.2.0", bundleOf(t, "1.2.0", nil), "")
	h.run("rules", "update")
	if code := h.run("rules", "rollback"); code != ExitFail {
		t.Fatalf("rollback without previous: %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "no previous")

	s.publish("1.3.0", bundleOf(t, "1.3.0", nil), "")
	h.run("rules", "update")
	h.tty("n\n")
	if code := h.run("rules", "rollback"); code != ExitFail {
		t.Fatalf("rollback with no: %d", code)
	}
	h.tty("y\n")
	if code := h.run("rules", "rollback"); code != ExitOK {
		t.Fatalf("rollback: %d %s", code, h.errb)
	}
	h.run("rules", "status")
	h.mustContain("stdout", h.out.String(), "Rules bundle 1.2.0 is installed", "previous bundle 1.3.0")
}

func TestEngineInputCarriesTheInstalledBundleAndNotesAnUnusableOne(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.asBinary("1.0.0")
	newReleaseServer(t, h).publish("1.2.0", bundleOf(t, "1.2.0", nil), "")
	h.run("rules", "update")

	var got EngineInput
	h.env.Engine = func(in EngineInput) (judgeT, error) { got = in; return h.judge, nil }
	h.run("explain", "--help")
	h.run("doctor")
	if got.Bundle == nil || got.Bundle.Version() != "1.2.0" || len(got.Notes) != 0 {
		t.Fatalf("input: %+v", got)
	}
	h.out.Reset()
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "Rules bundle")

	h.fs.files[h.stateFile("current.tar.gz")] = []byte("swapped")
	h.run("doctor")
	if got.Bundle != nil || len(got.Notes) != 1 || !strings.Contains(got.Notes[0], "built-in rules run") {
		t.Fatalf("damaged bundle: %+v", got)
	}
}
