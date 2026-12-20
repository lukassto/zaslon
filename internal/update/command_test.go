package update

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
)

var linux = Platform{GOOS: "linux", GOARCH: "amd64"}

func TestUpdateTarGz(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX permission bits")
	}
	f := newFixture(t, linux)
	out, err := f.run("--yes")
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	if got := f.targetContent(); got != newBinary {
		t.Fatalf("target = %q", got)
	}
	if b, _ := os.ReadFile(f.target + ".bak"); string(b) != oldBinary {
		t.Fatalf("backup = %q", b)
	}
	if fi, _ := os.Stat(f.target); fi.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v", fi.Mode())
	}
	if left := f.leftovers(); len(left) != 1 || left[0] != "zaslon.bak" {
		t.Fatalf("leftovers = %v", left)
	}
	for _, want := range []string{"zaslon 1.0.0 to 1.2.0", "[ok]   Installed", "previous kept as zaslon.bak"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Fixes things.") {
		t.Errorf("the notes are shown only on request:\n%s", out)
	}
}

func TestUpdateZipRenameAside(t *testing.T) {
	f := newFixture(t, Platform{GOOS: "windows", GOARCH: "arm64"})
	out, err := f.run("-y")
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	if f.targetContent() != newBinary {
		t.Fatal("target not replaced")
	}
	if b, _ := os.ReadFile(f.target + ".bak"); string(b) != oldBinary {
		t.Fatalf("backup = %q", b)
	}
}

func TestVerificationOrder(t *testing.T) {
	f := newFixture(t, linux)
	if _, err := f.run("--yes"); err != nil {
		t.Fatal(err)
	}
	calls := f.runner.calls
	// cosign version, cosign verify-blob, gh auth, gh attestation verify (the archive),
	// the staged check, the old doctor, the installed check, the new doctor
	if len(calls) != 8 || !strings.HasPrefix(calls[0], "/usr/bin/cosign version") ||
		!strings.HasPrefix(calls[1], "/usr/bin/cosign verify-blob ") || !strings.HasPrefix(calls[2], "/usr/bin/gh auth status") ||
		!strings.HasPrefix(calls[3], "/usr/bin/gh attestation verify ") {
		t.Fatalf("calls = %q", calls)
	}
	sig := strings.Fields(calls[1])
	if !strings.HasSuffix(sig[2], "checksums.txt") || sig[3] != "--bundle" || !strings.HasSuffix(sig[4], "checksums.txt.sigstore.json") ||
		!strings.Contains(calls[1], "--certificate-identity https://github.com/lukassto/zaslon/.github/workflows/release-please.yml@refs/heads/main") ||
		!strings.HasSuffix(calls[1], "--certificate-oidc-issuer https://token.actions.githubusercontent.com") {
		t.Fatalf("cosign call = %q", calls[1])
	}
	if !strings.Contains(calls[3], "--repo lukassto/zaslon") ||
		!strings.Contains(calls[3], "--signer-workflow lukassto/zaslon/.github/workflows/release-please.yml") ||
		!strings.Contains(calls[3], "--source-ref refs/heads/main --deny-self-hosted-runners") ||
		!strings.Contains(strings.Fields(calls[3])[3], "zaslon_1.2.0_linux_amd64.tar.gz") {
		t.Fatalf("gh call = %q", calls[3])
	}
	if !strings.HasSuffix(calls[5], " doctor --json") || !strings.HasSuffix(calls[7], " doctor --json") ||
		!strings.HasSuffix(calls[4], " version") || !strings.HasSuffix(calls[6], " version") {
		t.Fatalf("calls = %q", calls)
	}
}

func TestRefusals(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *fixture)
		args  []string
		want  error
	}{
		{"checksum mismatch", func(f *fixture) {
			f.files["checksums.txt"] = []byte(strings.Repeat("a", 64) + "  " + f.archiveName() + "\n")
		}, []string{"--yes"}, ErrChecksumMismatch},
		{"tampered archive", func(f *fixture) {
			n := f.archiveName()
			f.files[n] = append([]byte{}, f.files[n]...)
			f.files[n][len(f.files[n])-3] ^= 0xff
		}, []string{"--yes"}, ErrChecksumMismatch},
		{"missing checksum entry", func(f *fixture) {
			f.files["checksums.txt"] = []byte(strings.Repeat("a", 64) + "  unrelated.tar.gz\n")
		}, []string{"--yes"}, ErrChecksumMissing},
		{"broken checksums", func(f *fixture) { f.files["checksums.txt"] = []byte("nonsense\n") }, []string{"--yes"}, ErrBadChecksums},
		{"attestation failure", func(f *fixture) {
			f.failTool("gh", "attestation", "no attestations found")
		}, []string{"--yes"}, ErrAttestationFailed},
		{"wrong signature", func(f *fixture) { f.failTool("cosign", "verify-blob", "no matching signatures") }, []string{"--yes"}, ErrSignatureFailed},
		{"wrong identity", func(f *fixture) {
			f.failTool("cosign", "verify-blob", "none of the expected identities matched what was in the certificate")
		}, []string{"--yes"}, ErrSignatureFailed},
		{"tampered bundle", func(f *fixture) { f.failTool("cosign", "verify-blob", "bundle is not valid") }, []string{"--yes"}, ErrSignatureFailed},
		{"missing bundle", func(f *fixture) { delete(f.files, "checksums.txt.sigstore.json") }, []string{"--yes"}, ErrSignatureMissing},
		{"cosign missing", func(f *fixture) { f.finder = binFinder{"gh": "/usr/bin/gh"} }, []string{"--yes"}, ErrSignatureUnavailable},
		{"cosign too old", func(f *fixture) { f.cosignVersion = "v2.4.1" }, []string{"--yes"}, ErrSignatureUnavailable},
		{"skip does not skip the signature", func(f *fixture) { f.failTool("cosign", "verify-blob", "no matching signatures") }, []string{"--yes", "--skip-attestation"}, ErrSignatureFailed},
		{"downgrade", func(f *fixture) { f.version = "0.9.0"; f.publish() }, []string{"--yes"}, ErrDowngrade},
		{"agent session", func(f *fixture) { f.env["CLAUDECODE"] = "1" }, []string{"--yes"}, ErrAgentSession},
		{"agent entrypoint", func(f *fixture) { f.env["CLAUDE_CODE_ENTRYPOINT"] = "cli" }, []string{"--yes"}, ErrAgentSession},
		{"not a terminal", func(f *fixture) { f.prompter.interactive = false }, nil, ErrNotInteractive},
		{"declined", func(f *fixture) { f.prompter.answer = false }, nil, ErrNotConfirmed},
		{"bad flag", func(*fixture) {}, []string{"--nope"}, ErrUsage},
		{"stray argument", func(*fixture) {}, []string{"extra"}, ErrUsage},
		{"bad version flag", func(*fixture) {}, []string{"--version", "x"}, ErrUsage},
		{"unsupported platform", func(f *fixture) { f.platform = Platform{GOOS: "plan9", GOARCH: "386"} }, []string{"--yes"}, ErrUnsupportedPlatform},
		{"missing asset", func(f *fixture) { delete(f.files, "checksums.txt") }, []string{"--yes"}, ErrNoAsset},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, linux)
			tc.setup(f)
			_, err := f.run(tc.args...)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			var re *RenderedError
			if !errors.As(err, &re) || strings.Contains(re.Text, "[missing text]") || strings.Contains(re.Text, "{") {
				t.Fatalf("not rendered properly: %v", err)
			}
			if f.targetContent() != oldBinary {
				t.Fatal("target changed on a refusal")
			}
			if left := f.leftovers(); len(left) != 0 {
				t.Fatalf("leftovers: %v", left)
			}
		})
	}
}

func TestAgentRefusalHappensBeforeAnyRequest(t *testing.T) {
	f := newFixture(t, linux)
	f.env["CLAUDECODE"] = "1"
	f.srv.Close()
	if _, err := f.run("--yes"); !errors.Is(err, ErrAgentSession) {
		t.Fatalf("err = %v", err)
	}
}

func TestGhMissingIsReportedNotFatal(t *testing.T) {
	f := newFixture(t, linux)
	f.finder = binFinder{"cosign": "/usr/bin/cosign"}
	out, err := f.run("--yes")
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	want := "[warn] Attestation  not checked (gh is not installed)"
	if !strings.Contains(out, want) || f.targetContent() != newBinary {
		t.Fatalf("output:\n%s", out)
	}
}

func TestGhLoggedOutIsReportedNotFatal(t *testing.T) {
	f := newFixture(t, linux)
	f.failTool("gh", "auth", "You are not logged in")
	out, err := f.run("--yes")
	if err != nil || !strings.Contains(out, "[warn] Attestation  not checked (gh is not logged in)") {
		t.Fatalf("err = %v\n%s", err, out)
	}
}

func TestEveryCheckPassedIsNamed(t *testing.T) {
	f := newFixture(t, linux)
	out, err := f.run("--yes")
	if err != nil || strings.Contains(out, "not checked") {
		t.Fatalf("err = %v\n%s", err, out)
	}
	for _, want := range []string{"[ok]   Signature    cosign", "[ok]   Checksum     sha256", "[ok]   Attestation  GitHub"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestSkipAttestationNamesWhatIsStillVerified(t *testing.T) {
	f := newFixture(t, linux)
	out, err := f.run("--yes", "--skip-attestation")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"WARNING: the GitHub attestation of the archive is NOT verified (--skip-attestation). Still verified: the cosign signature of checksums.txt and the SHA-256 of the archive.",
		"[warn] Attestation  not checked (skipped by request)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for _, c := range f.runner.calls {
		if strings.Contains(c, "/gh ") {
			t.Errorf("gh ran although the attestation was skipped: %s", c)
		}
	}
}

func TestSkipAttestationStillChecksChecksum(t *testing.T) {
	f := newFixture(t, linux)
	f.files["checksums.txt"] = []byte(strings.Repeat("a", 64) + "  " + f.archiveName() + "\n")
	if _, err := f.run("--yes", "--skip-attestation"); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("err = %v", err)
	}
}

func TestRollbackAfterFailingVersionCheck(t *testing.T) {
	for _, plat := range []Platform{linux, {GOOS: "windows", GOARCH: "amd64"}} {
		t.Run(plat.GOOS, func(t *testing.T) {
			f := newFixture(t, plat)
			installed := 0
			f.runner.fn = func(path string, args []string) ([]byte, error) {
				if out, ok, err := f.verifierTool(path, args); ok {
					return out, err
				}
				if args[0] != "version" { // the post-install doctor
					return nil, nil
				}
				if installed++; installed == 2 { // the check of the installed binary
					return []byte("zaslon 9.9.9"), nil
				}
				return []byte("zaslon 1.2.0"), nil
			}
			if _, err := f.run("--yes"); !errors.Is(err, ErrVersionCheck) {
				t.Fatalf("err = %v", err)
			}
			if f.targetContent() != oldBinary {
				t.Fatalf("not rolled back: %q", f.targetContent())
			}
			if left := f.leftovers(); len(left) != 0 {
				t.Fatalf("leftovers: %v", left)
			}
		})
	}
}

func TestStagedBinaryThatDoesNotRunIsNeverInstalled(t *testing.T) {
	f := newFixture(t, linux)
	f.runner.fn = func(path string, args []string) ([]byte, error) {
		if out, ok, err := f.verifierTool(path, args); ok {
			return out, err
		}
		return nil, errors.New("exec format error")
	}
	if _, err := f.run("--yes"); !errors.Is(err, ErrVersionCheck) {
		t.Fatalf("err = %v", err)
	}
	if f.targetContent() != oldBinary || len(f.leftovers()) != 0 {
		t.Fatal("target touched or leftovers")
	}
}
