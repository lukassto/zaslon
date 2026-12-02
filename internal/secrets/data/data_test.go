package data

import (
	"io/fs"
	"testing"
)

func TestFSHoldsTheDataFiles(t *testing.T) {
	for _, name := range []string{"limits.yml", "names.yml", "paths.yml", "commands.yml", "rules_extra.yml", "rules_gen.json"} {
		info, err := fs.Stat(FS(), name)
		if err != nil || info.Size() == 0 {
			t.Errorf("%s: missing or empty (%v)", name, err)
		}
	}
}
