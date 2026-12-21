package update

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/steps/stepstest"
)

func TestNotesFlag(t *testing.T) {
	long := "* **popup:** " + strings.Repeat("very long ", 10) + "([#9](u))"
	tests := []struct {
		name   string
		args   []string
		setup  func(f *fixture)
		want   []string
		absent []string
	}{
		{"short list with the release url", []string{"--notes"}, func(f *fixture) { f.notes = sampleNotes }, []string{
			"  New\n", "    Popup: add a sound\n", "    plain entry\n", "  Fixed\n", "    CLI: fix the thing\n", "/release\n",
		}, []string{"[#12]", "abc1234", "**", "Not counted", "Documentation"}},
		{"cut to the terminal width", []string{"--notes"}, func(f *fixture) {
			f.notes = "### Features\n" + long
			f.screen.Width = 30
		}, []string{"    Popup: very long very lon…\n"}, nil},
		{"no entries", []string{"--notes"}, func(f *fixture) { f.notes = "Fixes things." }, []string{"No notes for this release.", "/release"}, []string{"New"}},
		{"works when up to date", []string{"--notes"}, func(f *fixture) { f.version = "1.0.0"; f.publish(); f.notes = sampleNotes }, []string{"Popup: add a sound"}, nil},
		{"pinned version", []string{"--notes", "--version", "1.2.0"}, func(f *fixture) { f.notes = sampleNotes }, []string{"Popup: add a sound"}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, linux)
			tc.setup(f)
			out, err := f.run(tc.args...)
			if err != nil {
				t.Fatalf("err = %v\n%s", err, out)
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("output lacks %q:\n%s", w, out)
				}
			}
			for _, w := range tc.absent {
				if strings.Contains(out, w) {
					t.Errorf("output has %q:\n%s", w, out)
				}
			}
			if len(f.runner.calls) != 0 || len(f.prompter.asked) != 0 || f.targetContent() != oldBinary || len(f.leftovers()) != 0 {
				t.Error("--notes must install nothing and ask nothing")
			}
			if strings.ContainsRune(out, '\x1b') {
				t.Errorf("escape in plain output: %q", out)
			}
		})
	}
}

func TestNotesAgentSessionIsRefused(t *testing.T) {
	f := newFixture(t, linux)
	f.env["CLAUDECODE"] = "1"
	if _, err := f.run("--notes"); !errors.Is(err, ErrAgentSession) {
		t.Fatalf("err = %v", err)
	}
}

func TestHeaderFactsAndCounts(t *testing.T) {
	tests := []struct {
		name      string
		published string
		notes     string
		want      string
		absent    string
	}{
		{"date, size and counts", "2026-12-20T10:00:00Z", sampleNotes, "zaslon 1.0.0 to 1.2.0 (20 Dec 2026 · 0.0 MB)", ""},
		{"unknown date is left out", "", sampleNotes, "zaslon 1.0.0 to 1.2.0 (0.0 MB)", "Dec"},
		{"bad date is left out", "yesterday", sampleNotes, "zaslon 1.0.0 to 1.2.0 (0.0 MB)", "yesterday"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, linux)
			f.published, f.notes = tc.published, tc.notes
			out, err := f.run("--yes")
			if err != nil || !strings.Contains(out, tc.want) || !strings.Contains(out, "3 new, 1 fixed · what changed: zaslon update --notes") {
				t.Fatalf("err = %v\n%s", err, out)
			}
			if tc.absent != "" && strings.Contains(out, tc.absent) {
				t.Errorf("output has %q:\n%s", tc.absent, out)
			}
		})
	}
}

func TestCountsLine(t *testing.T) {
	tests := []struct {
		name, notes, want string
	}{
		{"both", "### Features\n* a\n### Bug Fixes\n* b\n* c\n", "1 new, 2 fixed"},
		{"a zero part is omitted", "### Bug Fixes\n* b\n", "1 fixed"},
		{"only new", "### Features\n* a\n", "1 new"},
		{"unparsable notes have no line", "Fixes things.", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, linux)
			f.notes = tc.notes
			out, err := f.run("--yes")
			if err != nil {
				t.Fatal(err)
			}
			has := strings.Contains(out, "what changed")
			if (tc.want != "") != has || tc.want != "" && !strings.Contains(out, tc.want+" · what changed") {
				t.Fatalf("want %q:\n%s", tc.want, out)
			}
		})
	}
}

func TestPlainFailureLineStopsTheUpdate(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *fixture)
		want  string
		err   error
	}{
		{"signature", func(f *fixture) { f.failTool("cosign", "verify-blob", "bad") }, "[fail] Signature    cosign signature does not match checksums.txt", ErrSignatureFailed},
		{"checksum", func(f *fixture) {
			f.files["checksums.txt"] = []byte(strings.Repeat("a", 64) + "  " + f.archiveName() + "\n")
		}, "[fail] Checksum     does not match", ErrChecksumMismatch},
		{"attestation", func(f *fixture) { f.failTool("gh", "attestation", "none") }, "[fail] Attestation  not verified", ErrAttestationFailed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, linux)
			tc.setup(f)
			out, err := f.run("--yes")
			if !errors.Is(err, tc.err) {
				t.Fatalf("err = %v", err)
			}
			if !strings.Contains(out, tc.want) || strings.Contains(out, "Installed") || f.targetContent() != oldBinary ||
				!strings.Contains(out, "Not updated. The installed 1.0.0 is unchanged.") {
				t.Fatalf("output:\n%s", out)
			}
		})
	}
}

func TestRichRunEndsWithTheFinalBlock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the target path of the fixture has a .exe suffix and backslashes there")
	}
	f := newFixture(t, linux)
	f.look.Animation.Tick = time.Hour
	home, _ := filepath.EvalSymlinks(f.dir)
	f.screen = Screen{Rich: true, Home: home}
	f.notes = sampleNotes
	withDoctor(f, doctorReply{out: report("a=ok")}, doctorReply{out: report("a=ok", "host.sandbox=warn"), code: 1})
	out, err := f.run("--yes")
	if err != nil {
		t.Fatalf("err = %v\n%s", err, out)
	}
	want := stepstest.Lines(
		"",
		"  ▀▀▀▀█",
		"   ▄▀    zaslon 1.0.0 → 1.2.0",
		"  █▄▄▄▄   20 Dec 2026 · 0.0 MB",
		"",
		"  3 new, 1 fixed · what changed: zaslon update --notes",
		"",
		"  ✓ Downloaded   0.0 MB in 0.0 s",
		"  ✓ Signature    cosign",
		"  ✓ Checksum     sha256",
		"  ✓ Attestation  GitHub",
		"  ✓ Installed    ~/bin/zaslon",
		"                 previous kept as zaslon.bak",
		"",
		"  ! doctor: 1 warning (host.sandbox), run zaslon doctor",
	)
	if got := stepstest.Screen(out); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(out, "\x1b[32m") || !strings.Contains(out, "\x1b[33m") {
		t.Error("no colour on a rich terminal")
	}
}

func TestRichRunShowsACrossAndStops(t *testing.T) {
	f := newFixture(t, linux)
	f.look.Animation.Tick = time.Hour
	f.screen = Screen{Rich: true, Home: f.dir}
	f.failTool("cosign", "verify-blob", "bad")
	out, err := f.run("--yes")
	if !errors.Is(err, ErrSignatureFailed) {
		t.Fatalf("err = %v", err)
	}
	got := stepstest.Screen(out)
	if !strings.Contains(got, "  ✗ Signature    cosign signature does not match checksums.txt") ||
		!strings.Contains(got, "  – Install      skipped") || !strings.Contains(got, "Not updated. The installed 1.0.0 is unchanged.") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestPromptDefaultPerTerminal(t *testing.T) {
	t.Run("terminal asks with yes as default", func(t *testing.T) {
		f := newFixture(t, linux)
		if _, err := f.run(); err != nil {
			t.Fatal(err)
		}
		if len(f.prompter.defaults) != 1 || !f.prompter.defaults[0] || !strings.Contains(f.prompter.asked[0], "[Y/n]") {
			t.Fatalf("asked %v defaults %v", f.prompter.asked, f.prompter.defaults)
		}
	})
	t.Run("no terminal never asks and needs --yes", func(t *testing.T) {
		f := newFixture(t, linux)
		f.prompter.interactive = false
		if _, err := f.run(); !errors.Is(err, ErrNotInteractive) || len(f.prompter.asked) != 0 {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("--yes does not ask", func(t *testing.T) {
		f := newFixture(t, linux)
		if _, err := f.run("--yes"); err != nil || len(f.prompter.asked) != 0 {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestReaderPrompterDefault(t *testing.T) {
	cfg, _ := DefaultConfig()
	tests := []struct {
		in         string
		defaultYes bool
		want       bool
	}{
		{"\n", true, true},
		{"\n", false, false},
		{"  \n", true, true},
		{"n\n", true, false},
		{"no\n", true, false},
		{"y\n", false, true},
		{"", true, false}, // end of input is never an Enter
	}
	for _, tc := range tests {
		var out strings.Builder
		got, err := NewReaderPrompter(cfg, strings.NewReader(tc.in), &out, true).Confirm("Go?", tc.defaultYes)
		if err != nil || got != tc.want {
			t.Errorf("%q default %v: got %v %v", tc.in, tc.defaultYes, got, err)
		}
	}
}

func TestNotesConfigIsValidated(t *testing.T) {
	good := string(defaultsYAML)
	tests := map[string]string{
		"no sections": strings.Replace(good, "new_sections: [Features]", "new_sections: []", 1),
		"no fixes":    strings.Replace(good, "fixed_sections: [Bug Fixes]", "fixed_sections: []", 1),
		"zero width":  strings.Replace(good, "default_width: 80", "default_width: 0", 1),
		"no ellipsis": strings.Replace(good, `ellipsis: "…"`, `ellipsis: ""`, 1),
		"unknown key": good + "\n  nope: 1\n",
	}
	for name, doc := range tests {
		if _, err := ParseConfig([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
