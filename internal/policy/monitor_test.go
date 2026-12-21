package policy

import (
	"slices"
	"strings"
	"testing"
)

func TestMonitorRulesFromPolicyFiles(t *testing.T) {
	t.Parallel()
	user := "version: 1\nmonitor: [git.force-push, network.*]\n"
	project := "version: 1\nmonitor: [fs.rm]\n"

	eng, err := policyEngine(t, user, project, sha256Hex(project))
	if err != nil {
		t.Fatal(err)
	}
	if got := eng.MonitorRules(); !slices.Equal(got, []string{"git.force-push", "network.*", "fs.rm"}) {
		t.Errorf("pinned: MonitorRules = %v", got)
	}

	eng, err = policyEngine(t, user, project)
	if err != nil {
		t.Fatal(err)
	}
	if got := eng.MonitorRules(); !slices.Equal(got, []string{"git.force-push", "network.*"}) {
		t.Errorf("an unpinned project file contributed: %v", got)
	}
}

func TestMonitorRulesOfIgnoredProjectFileAreDropped(t *testing.T) {
	t.Parallel()
	project := "version: 1\nmonitor: [fs.rm]\nrules:\n  - id: bad\n    kind: nonsense\n    verdict: ask\n"
	eng, err := policyEngine(t, "", project, sha256Hex(project))
	if err != nil {
		t.Fatal(err)
	}
	if got := eng.MonitorRules(); len(got) != 0 {
		t.Errorf("a project file that failed to load still monitors %v", got)
	}
}

func TestMonitorEntryIsValidated(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"'*'", "'git force'", "''", "'a..b'"} {
		_, err := policyEngine(t, "version: 1\nmonitor: ["+bad+"]\n", "")
		if err == nil || !strings.Contains(err.Error(), "monitor entry") {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
}
