package longopts

import (
	"strings"
	"testing"
)

// FuzzSession feeds arbitrary arguments to the command word search and the
// expansion. It must never panic, and an expansion must keep the spelling or
// return options that start with it.
func FuzzSession(f *testing.F) {
	f.Add("push --forc", 1)
	f.Add("-C dir push --mirr --", 3)
	f.Add("-c -c push --no-", 2)
	f.Add("-- push --x", 2)
	f.Add("", 0)
	r := NewDefault()
	f.Fuzz(func(t *testing.T, line string, at int) {
		args := strings.Fields(line)
		for _, tool := range []string{"git", "rm", "npm"} {
			s := r.Session(tool, args)
			name := "--x"
			if at >= 0 && at < len(args) {
				name = args[at]
			}
			names, certain := s.Expand(at, name)
			if len(names) == 0 {
				t.Fatalf("no result for %q", name)
			}
			if len(names) > 1 && certain {
				t.Fatalf("several candidates for %q are certain", name)
			}
			for _, n := range names {
				if !strings.HasPrefix(n, name) && n != name {
					t.Fatalf("%q expanded to %q", name, n)
				}
			}
		}
	})
}
