package cli

import (
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/zhome"
)

func skipNoPosix(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
}

func (h *harness) useZaslonHome() string {
	dir := filepath.Join(h.root, "zh")
	h.env.Platform.ZaslonHome = dir
	return dir
}

func TestZaslonHomeConfigResolutionOrder(t *testing.T) {
	t.Parallel()
	skipNoPosix(t)
	h := newHarness(t)
	zh := h.useZaslonHome()
	// 1. ZASLON_HOME beats the platform default location.
	if code := h.run("config", "path"); code != 0 || strings.TrimSpace(h.out.String()) != filepath.Join(zh, "config.yml") {
		t.Fatalf("home: %d %q", code, h.out)
	}
	// 2. ZASLON_CONFIG, a flag-like override of a person's command, beats ZASLON_HOME.
	h.vars["ZASLON_CONFIG"] = "/explicit/config.yml"
	if code := h.run("config", "path"); code != 0 || strings.TrimSpace(h.out.String()) != "/explicit/config.yml" {
		t.Fatalf("explicit: %d %q", code, h.out)
	}
	delete(h.vars, "ZASLON_CONFIG")
	// 3. Without ZASLON_HOME the platform default applies.
	h.env.Platform.ZaslonHome = ""
	if code := h.run("config", "path"); code != 0 || strings.TrimSpace(h.out.String()) != h.configFile() {
		t.Fatalf("default: %d %q", code, h.out)
	}
}

func TestZaslonHomeFilesLiveBelowIt(t *testing.T) {
	t.Parallel()
	skipNoPosix(t)
	h := newHarness(t)
	zh := h.useZaslonHome()
	s := shared{h.env}
	c, _ := s.resolve(nil)
	for name, got := range map[string]string{
		"policy":   s.userPolicy(c.Config),
		"wrappers": func() string { p, _ := s.wrappersFile(c.Config); return p }(),
		"config":   s.configPath(),
	} {
		if filepath.Dir(got) != zh {
			t.Errorf("%s file %s is not directly below %s", name, got, zh)
		}
	}
}

func TestZaslonHomeHookReadsItsConfig(t *testing.T) {
	t.Parallel()
	skipNoPosix(t)
	h := newHarness(t)
	zh := h.useZaslonHome()
	h.fs.files[filepath.Join(zh, "config.yml")] = []byte("bogus: 1\n")
	h.fs.files[h.configFile()] = []byte("preset: strict\n") // the default location is not read
	h.stdin(pre("ls"))
	if code := h.run("hook", "pre"); code != 0 {
		t.Fatal(code)
	}
	h.mustContain("stderr", h.errb.String(), `config key "bogus"`)
}

func TestInvalidZaslonHomeFailsClosed(t *testing.T) {
	t.Parallel()
	skipNoPosix(t)
	for _, code := range []string{zhome.CodeRelative, zhome.CodeOwner, zhome.CodeWritable, zhome.CodeMissing, zhome.CodeLink} {
		t.Run(code, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.env.Platform.ZaslonHomeErr = &zhome.Error{Code: code, Value: "/x/z"}
			h.stdin(pre("ls"))
			if exit := h.run("hook", "pre"); exit != 0 {
				t.Fatal(exit)
			}
			dec, _ := permission(t, h.out.String())
			if dec != "ask" {
				t.Errorf("hook decision %q, want ask", dec)
			}
			h.mustContain("stderr", h.errb.String(), "ZASLON_HOME is not usable")
			if len(h.judge.calls) != 0 {
				t.Error("the judge ran with an invalid ZASLON_HOME")
			}
			h.errb.Reset()
			if exit := h.run("config", "list"); exit == 0 {
				t.Error("config list ran with an invalid ZASLON_HOME")
			}
			h.mustContain("stderr", h.errb.String(), "ZASLON_HOME is not usable")
			h.out.Reset()
			if exit := h.run("doctor"); exit != 2 {
				t.Errorf("doctor exit %d", exit)
			}
			h.mustContain("stdout", h.out.String(), "ZASLON_HOME is usable", "Set ZASLON_HOME to an absolute path")
		})
	}
}

func TestZaslonHomeDoctorOK(t *testing.T) {
	t.Parallel()
	skipNoPosix(t)
	h := newHarness(t)
	zh := h.useZaslonHome()
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "ZASLON_HOME is usable", zh)
}

func TestZaslonHomeIsProtected(t *testing.T) {
	t.Parallel()
	skipNoPosix(t)
	h := newHarness(t)
	zh := h.useZaslonHome()
	var got EngineInput
	h.env.Engine = func(in EngineInput) (app.Judge, error) { got = in; return h.judge, nil }
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	if !slices.Contains(got.ProtectedPaths, zh+"/**") {
		t.Errorf("protected paths %v lack the home directory", got.ProtectedPaths)
	}
	// Without the variable the list has no such entry.
	h.env.Platform.ZaslonHome = ""
	got = EngineInput{}
	h.stdin(pre("ls"))
	h.run("hook", "pre")
	for _, p := range got.ProtectedPaths {
		if strings.HasPrefix(p, zh) {
			t.Errorf("unexpected protected path %s", p)
		}
	}
}

func TestZaslonHomeKeepsTheRealHomeForTilde(t *testing.T) {
	t.Parallel()
	skipNoPosix(t)
	h := newHarness(t)
	h.useZaslonHome()
	h.judge.decide = func(policy.Call, taint.State) policy.Decision {
		return policy.Decision{Verdict: policy.Allow, RuleID: "x"}
	}
	h.stdin(pre("cat ~/x"))
	h.run("hook", "pre")
	if len(h.judge.calls) != 1 {
		t.Fatalf("calls %d", len(h.judge.calls))
	}
	if got := h.judge.calls[0].Home; got != h.env.Platform.Home || got == h.env.Platform.ZaslonHome {
		t.Errorf("call home %q, want the real home %q", got, h.env.Platform.Home)
	}
}

func TestHomeRefusedWording(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	err := (&homeRefused{msg: h.env.Msg, err: &zhome.Error{Code: zhome.CodeRelative, Value: "rel"}})
	if !strings.Contains(err.Error(), "absolute") || !errors.Is(err, err.err) {
		t.Errorf("%v", err)
	}
}
