package migrate

import (
	"testing"

	"go.yaml.in/yaml/v3"
)

// FuzzUpgrade feeds arbitrary bytes through both real shapes of chain. The
// invariants: no panic, a successful upgrade yields a current document that
// decodes again, and upgrading it twice changes nothing.
func FuzzUpgrade(f *testing.F) {
	f.Add([]byte("preset: strict\n"))
	f.Add([]byte("version: 1\n"))
	f.Add([]byte("version: 99\n"))
	f.Add([]byte("# c\nhook:\n  timeout: 2s\n"))
	f.Add([]byte("a: &a [1]\nb: *a\n"))
	f.Add([]byte("- a\n"))
	f.Add([]byte(""))
	formats := []Format{configFormat(), chainFormat()}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, format := range formats {
			out, rep, err := format.UpgradeBytes("f.yml", data)
			if err != nil {
				continue
			}
			var doc yaml.Node
			if err := yaml.Unmarshal(out, &doc); err != nil {
				t.Fatalf("%s: output does not decode: %v\n%s", format.Name, err, out)
			}
			again, rep2, err := format.UpgradeBytes("f.yml", out)
			if err != nil || rep2.Changed() || string(again) != string(out) {
				t.Fatalf("%s: second upgrade changed the document (%+v, %v)", format.Name, rep, err)
			}
		}
	})
}
