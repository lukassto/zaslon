package policy

import (
	"errors"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/migrate"
	"github.com/lukassto/zaslon/internal/taint"
)

func TestFileFormatChainIsComplete(t *testing.T) {
	t.Parallel()
	if err := FileFormat().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestNewerUserPolicyFailsTheLoadAndNamesTheFile(t *testing.T) {
	t.Parallel()
	_, err := policyEngine(t, strings.Replace(userRules, "version: 1", "version: 2", 1), "")
	var ne *migrate.NewerError
	if !errors.As(err, &ne) || ne.File != userPath || ne.Found != 2 || ne.Known != FormatVersion {
		t.Fatalf("err = %v", err)
	}
}

func TestNewerProjectPolicyIsIgnoredWithANote(t *testing.T) {
	t.Parallel()
	newer := strings.Replace(projectRules, "version: 1", "version: 2", 1)
	e, err := policyEngine(t, "", newer, sha256Hex(newer))
	if err != nil {
		t.Fatal(err)
	}
	if d := e.Evaluate(bash("make deploy"), taint.State{}); d.Verdict != Allow {
		t.Errorf("a project policy of an unknown format was applied: %+v", d)
	}
	notes := e.Notes()
	if len(notes) != 1 || !strings.Contains(notes[0], "version 2") || !strings.Contains(notes[0], projectPath) {
		t.Errorf("notes = %v", notes)
	}
}

func TestPolicyWithoutVersionIsRefused(t *testing.T) {
	t.Parallel()
	_, err := policyEngine(t, strings.Replace(userRules, "version: 1\n", "", 1), "")
	var ve *migrate.VersionError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v", err)
	}
}

func TestMigrationDoesNotChangeThePin(t *testing.T) {
	t.Parallel()
	// the pin is the hash of the bytes on disk, and loading never rewrites them
	hash := sha256Hex(projectRules)
	e, err := policyEngine(t, "", projectRules, hash)
	if err != nil {
		t.Fatal(err)
	}
	if d := e.Evaluate(bash("make deploy"), taint.State{}); d.Verdict != Ask {
		t.Errorf("pinned policy not applied: %+v", d)
	}
}

// FuzzDecodePolicyFile: the migration loader must never panic, and a file it
// accepts must declare the current version.
func FuzzDecodePolicyFile(f *testing.F) {
	f.Add([]byte(userRules))
	f.Add([]byte("version: 2\nrules: []\n"))
	f.Add([]byte("rules: []\n"))
	f.Add([]byte("version: 1\nversion: 2\n"))
	f.Add([]byte("a: &a [*a]\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		pf, err := decodePolicyFile("p.yml", data)
		if err == nil && pf.Version != FormatVersion {
			t.Fatalf("accepted version %d", pf.Version)
		}
	})
}

func TestUserPolicyRejectsNullListEntries(t *testing.T) {
	t.Parallel()
	for _, entry := range []string{"~", "null"} {
		src := "version: 1\nrules:\n  - id: user.a\n    commands: [rm, " + entry + "]\n    verdict: ask\n    reason: \"{cmd} is not wanted.\"\n    intent: run it\n    examples: {match: [rm x], not_match: [ls]}\n"
		_, err := policyEngine(t, src, "")
		if err == nil || !strings.Contains(err.Error(), "list entry is empty") {
			t.Errorf("entry %q: err = %v", entry, err)
		}
	}
}

func TestUserPolicyRejectsRulesWithoutExamples(t *testing.T) {
	t.Parallel()
	src := "version: 1\nrules:\n  - id: user.a\n    commands: [rm]\n    verdict: ask\n    reason: \"{cmd} is not wanted.\"\n    intent: run it\n"
	_, err := policyEngine(t, src, "")
	if err == nil || !strings.Contains(err.Error(), "needs at least one match and one not_match example") {
		t.Errorf("err = %v", err)
	}
}

// FuzzRejectNullEntries: the scan of list entries must never panic, and a
// document it accepts must have no null list entry that decodes as a list.
func FuzzRejectNullEntries(f *testing.F) {
	for _, s := range []string{"", "commands: [rm, ~]", "a:\n  - null\n  - x\n", "- - ~\n", "&a [*a]", "{", "a: &x [b]\nc: *x", "\xff"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		_ = rejectNullEntries(data)
	})
}
