//go:build !zaslon_bootstrap

package policy

import "testing"

func TestScriptAccessesNamesFilesOfFileCalls(t *testing.T) {
	t.Parallel()
	code := "import json\nwith open('/tmp/x/out.json', 'w') as f:\n    json.dump({}, f)\n"
	var wrote, read bool
	for _, a := range ScriptAccesses(code) {
		if a.Path != "/tmp/x/out.json" {
			t.Errorf("unexpected path %q", a.Path)
		}
		wrote = wrote || a.Write
		read = read || !a.Write
	}
	if !wrote || !read {
		t.Errorf("wrote=%v read=%v, want both", wrote, read)
	}
	if got := ScriptAccesses("print('hello')"); len(got) != 0 {
		t.Errorf("a script without file calls names %v", got)
	}
}
