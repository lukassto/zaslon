package mcphost

import (
	"testing"
)

// FuzzParse feeds arbitrary bytes as a host config file. The file is written
// by repositories and by any process of the user, so parsing must never panic,
// must keep within the limits, and every definition it returns must get an
// identity or be marked invalid.
func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"", "{}", "[", "null", userFile, `{"mcpServers":{"a":{"command":"c","env":{"A":"${A}"}}}}`,
		`{"mcpServers":{"a":null}}`, `{"projects":{"/p":{"mcpServers":{"a":{"url":"u"}}}}}`,
		`{"mcpServers":{"a":{"command":"c","args":[1]}}}`, `{"mcpServers":{"":{"command":"c"}}}`,
		`{"projects":{"/p":[]}}`, `{"projects":null,"mcpServers":{"a":{"command":"\ud800"}}}`,
	} {
		f.Add([]byte(s), "/p")
	}
	lim := testLimits(f)
	lim.MaxConfigBytes = 1 << 16
	f.Fuzz(func(t *testing.T, data []byte, project string) {
		for _, kind := range []FileKind{FileUser, FileProject, FileManaged} {
			defs, err := Parse(kind, data, project, lim)
			if err != nil {
				if defs != nil {
					t.Fatalf("definitions returned with error %v", err)
				}
				continue
			}
			if len(defs) > lim.MaxServers {
				t.Fatalf("%d definitions over the limit", len(defs))
			}
			set := NewSet(defs, false)
			for _, d := range defs {
				e, err := Identify(d, testKey, lim)
				if err != nil || e.Invalid != d.Invalid || (e.Digest == "") != d.Invalid {
					t.Fatalf("identity of %+v: %+v, %v", d, e, err)
				}
				_, _ = set.Resolve(NormalizeName(d.Name))
			}
		}
	})
}
