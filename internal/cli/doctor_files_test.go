package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/policy"
)

func TestDoctorListsEveryPolicyFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		files []policy.FileInfo
		err   error
		want  []string
		fail  bool
	}{
		{"none", nil, nil, []string{"No policy file beyond the built-in rules"}, false},
		{"all fine", []policy.FileInfo{
			{Path: "/u/pol.d/a.yml", Authority: policy.AuthorityUser, Loaded: true, Rules: 3},
			{Path: "/w/.zaslon/policy.yml", Authority: policy.AuthorityTree, NeedsPin: true, Pinned: true, Loaded: true, Rules: 2},
			{Path: "/w/r/.zaslon/policy.yml", Authority: policy.AuthorityProject, NeedsPin: true, Pinned: true, Loaded: true, Rules: 1},
		}, nil, []string{"/u/pol.d/a.yml (user, no pin needed, 3 rules)", "/w/.zaslon/policy.yml (trusted-tree, pinned, 2 rules)", "(project, pinned, 1 rules)"}, false},
		{"unpinned project file only warns", []policy.FileInfo{
			{Path: "/w/r/.zaslon/policy.yml", Authority: policy.AuthorityProject, NeedsPin: true, Problem: "not pinned"},
		}, nil, []string{"(project, not pinned) is not used: not pinned"}, false},
		{"broken user file fails", []policy.FileInfo{
			{Path: "/u/pol.d/a.yml", Authority: policy.AuthorityUser, Problem: "rule user.x: bad"},
		}, nil, []string{"/u/pol.d/a.yml (user, no pin needed) is not used: rule user.x: bad"}, true},
		{"unpinned trusted tree file fails", []policy.FileInfo{
			{Path: "/w/.zaslon/policy.yml", Authority: policy.AuthorityTree, NeedsPin: true, Problem: "must be pinned"},
		}, nil, []string{"(trusted-tree, not pinned) is not used"}, true},
		{"listing error", nil, errors.New("boom"), []string{"boom"}, true},
	}
	for _, tc := range tests {
		h := newHarness(t)
		h.env.PolicyFiles = func(EngineInput) ([]policy.FileInfo, error) { return tc.files, tc.err }
		code := h.run("doctor")
		h.mustContain(tc.name, h.out.String(), append([]string{"Policy files"}, tc.want...)...)
		if tc.fail && code != 2 {
			t.Errorf("%s: exit code %d, want 2", tc.name, code)
		}
	}
}

func TestDoctorReportsFileFacts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		facts  []policy.FileFactStatus
		err    error
		want   []string
		mark   string
		absent []string
	}{
		{"none declared", nil, nil, []string{"No file fact is declared"}, "[ ok ]", nil},
		{"holds", []policy.FileFactStatus{{Name: "window_deploy", Path: "/h/e.json", Holds: true}}, nil, []string{"window_deploy holds (/h/e.json)"}, "[ ok ]", []string{"cannot be trusted"}},
		{"does not hold", []policy.FileFactStatus{{Name: "window_deploy", Path: "/h/e.json"}}, nil, []string{"window_deploy does not hold"}, "[ ok ]", nil},
		{"no file is normal", []policy.FileFactStatus{{Name: "window_deploy", Path: "/h/e.json", Missing: true}}, nil, []string{"window_deploy has no file (/h/e.json), so it is false"}, "[ ok ]", []string{"cannot be trusted"}},
		{"a file that cannot be trusted warns", []policy.FileFactStatus{
			{Name: "window_deploy", Path: "/h/e.json", Holds: true},
			{Name: "switch_x", Path: "/h/s.json", Defect: "is writable by its group or by others"},
		}, nil, []string{"switch_x cannot be trusted, /h/s.json is writable by its group or by others", "no rule relaxes on it"}, "[warn]", nil},
		{"listing error fails", nil, errors.New("boom"), []string{"boom"}, "[FAIL]", nil},
	}
	for _, tc := range tests {
		h := newHarness(t)
		h.env.FileFacts = func(EngineInput, string, string) ([]policy.FileFactStatus, error) { return tc.facts, tc.err }
		h.run("doctor")
		h.mustContain(tc.name, h.out.String(), tc.want...)
		for _, a := range tc.absent {
			if strings.Contains(h.out.String(), a) {
				t.Errorf("%s: output has %q", tc.name, a)
			}
		}
		if !strings.Contains(h.out.String(), tc.mark+" File facts") {
			t.Errorf("%s: want the status %q, output:\n%s", tc.name, tc.mark, h.out.String())
		}
	}
}
