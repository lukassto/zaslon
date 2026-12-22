package cli

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/auth"
)

// authRig drives the possession factor with a fake terminal: the questions go
// to Tty, the secrets to TtySecret, and the clock is the test's.
type authRig struct {
	*harness
	now     time.Time
	secrets []string // answers of TtySecret, consumed in order
	prompts []string
}

func newAuthRig(t *testing.T) *authRig {
	t.Helper()
	r := &authRig{harness: newHarness(t), now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	r.env.Now = func() time.Time { return r.now }
	r.env.TtySecret = func(prompt string) (string, error) {
		r.prompts = append(r.prompts, prompt)
		if len(r.secrets) == 0 {
			return "", nil
		}
		s := r.secrets[0]
		r.secrets = r.secrets[1:]
		return s, nil
	}
	return r
}

var secretLine = regexp.MustCompile(`secret: ([A-Z2-7]+)`)

// enableTOTP runs `auth enable` and returns the secret it printed.
func (r *authRig) enableTOTP() []byte {
	r.t.Helper()
	cfg, _ := auth.DefaultConfig()
	// The code of the first step is only known after the secret exists, so the
	// fake reads it from the output printed before the prompt.
	r.env.TtySecret = func(string) (string, error) {
		raw, _ := auth.DecodeSecret(secretLine.FindStringSubmatch(r.out.String())[1])
		return cfg.Code(raw, cfg.Step(r.now)), nil
	}
	if code := r.run("auth", "enable"); code != ExitOK {
		r.t.Fatalf("enable exit %d: %s", code, r.errb)
	}
	raw, err := auth.DecodeSecret(secretLine.FindStringSubmatch(r.out.String())[1])
	if err != nil {
		r.t.Fatal(err)
	}
	r.env.TtySecret = func(prompt string) (string, error) {
		r.prompts = append(r.prompts, prompt)
		s := r.secrets[0]
		r.secrets = r.secrets[1:]
		return s, nil
	}
	r.out.Reset()
	r.errb.Reset()
	r.now = r.now.Add(time.Minute)
	return raw
}

func (r *authRig) codeAt(secret []byte, at time.Time) string {
	cfg, _ := auth.DefaultConfig()
	return cfg.Code(secret, cfg.Step(at))
}

func TestAuthTOTPGuardsWeakeningCommands(t *testing.T) {
	t.Parallel()
	r := newAuthRig(t)
	secret := r.enableTOTP()
	r.secrets = []string{r.codeAt(secret, r.now)}
	if code := r.run("config", "set", "preset", "strict"); code != ExitOK {
		t.Fatalf("right code: exit %d: %s", code, r.errb)
	}
	if len(r.prompts) != 1 || !strings.Contains(r.prompts[0], "code") {
		t.Errorf("prompts %q", r.prompts)
	}
	// The same code again is a replay.
	r.errb.Reset()
	r.secrets = []string{r.codeAt(secret, r.now)}
	if code := r.run("config", "set", "preset", "balanced"); code != ExitFail {
		t.Fatalf("replay accepted: exit %d", code)
	}
	r.mustContain("stderr", r.errb.String(), "already used")
}

func TestAuthWrongCodeBacksOff(t *testing.T) {
	t.Parallel()
	r := newAuthRig(t)
	secret := r.enableTOTP()
	for range 3 {
		r.secrets = []string{"000000"}
		if code := r.run("config", "set", "preset", "strict"); code != ExitFail {
			t.Fatalf("wrong code accepted")
		}
	}
	r.mustContain("stderr", r.errb.String(), "code is wrong")
	r.errb.Reset()
	r.secrets = []string{"000000"}
	r.run("config", "set", "preset", "strict") // the fourth failure starts the wait
	r.errb.Reset()
	r.secrets = []string{r.codeAt(secret, r.now)}
	if code := r.run("config", "set", "preset", "strict"); code != ExitFail {
		t.Fatal("a good code inside the wait was accepted")
	}
	r.mustContain("stderr", r.errb.String(), "too many wrong codes")
	r.now = r.now.Add(time.Hour)
	r.errb.Reset()
	r.secrets = []string{r.codeAt(secret, r.now)}
	if code := r.run("config", "set", "preset", "strict"); code != ExitOK {
		t.Fatalf("after the wait: exit %d: %s", code, r.errb)
	}
}

func TestAuthPassphraseAndDisable(t *testing.T) {
	t.Parallel()
	r := newAuthRig(t)
	r.secrets = []string{"correct horse battery", "correct horse battery"}
	if code := r.run("auth", "enable", "--passphrase"); code != ExitOK {
		t.Fatalf("enable: %d %s", code, r.errb)
	}
	r.mustContain("status", r.statusOut(), "method passphrase")
	r.secrets = []string{"nope nope nope nope"}
	if code := r.run("config", "set", "preset", "strict"); code != ExitFail {
		t.Fatal("wrong passphrase accepted")
	}
	r.secrets = []string{"correct horse battery"}
	if code := r.run("auth", "disable"); code != ExitOK {
		t.Fatalf("disable: %d %s", code, r.errb)
	}
	r.mustContain("status", r.statusOut(), "factor: off")
	if code := r.run("config", "set", "preset", "strict"); code != ExitOK {
		t.Fatalf("without the factor: %d %s", code, r.errb)
	}
}

func (r *authRig) statusOut() string {
	r.out.Reset()
	r.run("auth", "status")
	return r.out.String()
}

func TestAuthMismatchedPassphrasesChangeNothing(t *testing.T) {
	t.Parallel()
	r := newAuthRig(t)
	r.secrets = []string{"correct horse battery", "something else entirely"}
	if code := r.run("auth", "enable", "--passphrase"); code != ExitFail {
		t.Fatalf("exit %d", code)
	}
	r.mustContain("status", r.statusOut(), "factor: off")
}

func TestAuthRequiredByManagedConfig(t *testing.T) {
	t.Parallel()
	r := newAuthRig(t)
	r.env.Platform.ManagedConfig = filepath.Join(r.root, "managed", "zaslon.yml")
	r.fs.files[r.env.Platform.ManagedConfig] = []byte("auth:\n  required: true\n")
	if code := r.run("config", "set", "preset", "strict"); code != ExitFail {
		t.Fatalf("weakening without a factor passed: %d", code)
	}
	r.mustContain("stderr", r.errb.String(), "managed config requires it")
	r.errb.Reset()
	r.secrets = []string{"correct horse battery", "correct horse battery"}
	if code := r.run("auth", "enable", "--passphrase"); code != ExitOK {
		t.Fatalf("enable under required: %d %s", code, r.errb)
	}
	r.secrets = []string{"correct horse battery"}
	if code := r.run("auth", "disable"); code != ExitFail {
		t.Fatalf("disable under required: %d", code)
	}
	r.mustContain("stderr", r.errb.String(), "auth.required")
	r.secrets = []string{"correct horse battery"}
	if code := r.run("config", "set", "preset", "strict"); code != ExitOK {
		t.Fatalf("with the factor: %d %s", code, r.errb)
	}
}

func TestAuthRefusesInAgentSessionAndWithoutSecretTerminal(t *testing.T) {
	t.Parallel()
	r := newAuthRig(t)
	r.vars["CLAUDECODE"] = "1"
	if code := r.run("auth", "enable"); code != ExitFail {
		t.Fatal("enable in an agent session")
	}
	delete(r.vars, "CLAUDECODE")
	r.secrets = []string{"correct horse battery", "correct horse battery"}
	r.run("auth", "enable", "--passphrase")
	r.env.TtySecret = nil
	if code := r.run("config", "set", "preset", "strict"); code != ExitFail {
		t.Fatal("a code is required but no terminal can read it")
	}
}

func TestAuthDoctorReportsStatus(t *testing.T) {
	t.Parallel()
	r := newAuthRig(t)
	r.run("doctor")
	r.mustContain("doctor", r.out.String(), "Possession factor")
}
