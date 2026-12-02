package policy

import (
	"fmt"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/migrate"
)

// FormatVersion is the version of the policy file format (user and project
// policy) this build reads. Policy files carried `version: 1` from the first
// release, so the migration chain starts at 1 and has no step yet. Raising it
// needs a step in internal/migrate and a fixture in tests/upgrade.
const FormatVersion = 1

// FileFormat describes a policy file for internal/migrate.
func FileFormat() migrate.Format {
	return migrate.Format{Name: "policy", Key: "version", Oldest: 1, Current: FormatVersion, Steps: migrate.PolicySteps()}
}

// decodePolicyFile brings a policy file to the current format in memory and
// decodes it strictly. The file on disk is never touched, and the project
// policy pin stays valid because it is a hash of the bytes on disk.
func decodePolicyFile(path string, raw []byte) (File, error) {
	cur, _, err := FileFormat().UpgradeBytes(path, raw)
	if err != nil {
		return File{}, err
	}
	if err := rejectNullEntries(cur); err != nil {
		return File{}, fmt.Errorf("policy file %s: %w", path, err)
	}
	var pf File
	if err := decodeStrict(cur, &pf); err != nil {
		return File{}, err
	}
	if pf.Version != FormatVersion {
		return File{}, fmt.Errorf("policy file %s: version %d after migration, want %d", path, pf.Version, FormatVersion)
	}
	return pf, nil
}

// rejectNullEntries refuses a list entry that is `~`, `null` or empty. YAML
// reads such an entry as the empty string, so `commands: [rm, ~]` would add a
// pattern that matches nothing or, worse, everything, and nobody would see it.
func rejectNullEntries(raw []byte) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("decode yaml: %w", err)
	}
	return walkNull(&doc)
}

func walkNull(n *yaml.Node) error {
	for _, c := range n.Content {
		if n.Kind == yaml.SequenceNode && c.Kind == yaml.ScalarNode && c.ShortTag() == "!!null" {
			return fmt.Errorf("line %d: a list entry is empty (~ or null), write the value or remove the entry", c.Line)
		}
		if err := walkNull(c); err != nil {
			return err
		}
	}
	return nil
}
