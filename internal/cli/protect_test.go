package cli

import (
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// Every file the engine reads with the authority of the person is a guard path:
// config, trust store, wrapper table, the state directory with the sidecars
// that sit in it. The policy files themselves (user file, directories, trusted
// trees) are added by the engine from its lookup, see the policy tests.
func TestEngineInputProtectsTheFilesLoadedWithUserAuthority(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host")
	}
	h := newHarness(t)
	wrappers := filepath.Join(h.root, "w", "table.yml")
	state := filepath.Join(h.root, "state")
	h.fs.files[wrappers] = []byte("wrappers: {}\n")
	h.setConfig("version: 1\nshell:\n  wrappers_file: " + wrappers + "\npolicy:\n  user_file: " + filepath.Join(h.root, "u", "policy.yml") + "\n")
	s := shared{Env: h.env}
	res, err := s.resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	in, err := s.engineInputFor(res.Config, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		s.configPath(), filepath.Join(state, "trust.json"), wrappers, state + "/**",
	} {
		if !slices.Contains(in.ProtectedPaths, want) {
			t.Errorf("ProtectedPaths lacks %s: %v", want, in.ProtectedPaths)
		}
	}
	if in.UserPolicy != filepath.Join(h.root, "u", "policy.yml") {
		t.Errorf("UserPolicy = %s", in.UserPolicy)
	}
}

// The parent lookup is off by default: it probes every directory up to the home
// directory on each hook call, and a person opts in with policy.ancestors.
func TestPolicyLookupHasNoParentDirectoriesByDefault(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	s := shared{Env: h.env}
	res, err := s.resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Config.Policy.Ancestors {
		t.Error("policy.ancestors is on by default")
	}
	if lk := s.policyLookup(res.Config, true); lk.Ceiling != "" {
		t.Errorf("default lookup climbs to %q", lk.Ceiling)
	}
	h.setConfig("version: 1\npolicy:\n  ancestors: true\n")
	res, err = s.resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if lk := s.policyLookup(res.Config, true); lk.Ceiling != s.Platform.Home {
		t.Errorf("opted in: ceiling = %q, want the home directory %q", lk.Ceiling, s.Platform.Home)
	}
}
