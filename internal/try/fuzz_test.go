package try

import "testing"

// FuzzLoad feeds the scenario loader arbitrary YAML. It must return an error
// or a list, never panic, and a list must hold what Load promises.
func FuzzLoad(f *testing.F) {
	f.Add(scenariosYAML)
	f.Add([]byte("scenarios:\n- {id: x, group: gaps, corpus: a-1, expect: ask}\n"))
	f.Add([]byte("scenarios: [\n"))
	f.Add([]byte(""))
	f.Fuzz(func(t *testing.T, data []byte) {
		list, err := Load(data, snapshotJSONL)
		if err != nil {
			return
		}
		seen := map[string]bool{}
		for _, s := range list {
			if s.ID == "" || seen[s.ID] || !s.Group.Valid() || !validVerdict(s.Expect) || s.Tool == "" || !validTaint(s.Taint) {
				t.Fatalf("invalid scenario %+v", s)
			}
			seen[s.ID] = true
		}
	})
}
