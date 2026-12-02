package policy

import "fmt"

// Tables is everything the engine reads from the embedded data: the defaults,
// the shared lists, the access data and the rule packs. Built-in tables are
// compiled into Go literals by scripts/genbuiltin, so a hook process pays for
// no YAML parsing. The YAML files stay the authoring format and the source of
// the generated code.
type Tables struct {
	Defaults Config
	Lists    ListsFile
	Access   AccessFile
	// Packs maps a pack name to the pack file.
	Packs map[string]PackFile
}

// SourceTables decodes the embedded YAML files. The generator reads its input
// through it and a test proves the generated tables equal it.
func SourceTables() (*Tables, error) {
	t := &Tables{Packs: map[string]PackFile{}}
	if err := loadEmbedded("data/defaults.yaml", &t.Defaults); err != nil {
		return nil, err
	}
	if err := loadEmbedded("data/lists.yaml", &t.Lists); err != nil {
		return nil, err
	}
	if err := loadEmbedded("data/access.yaml", &t.Access); err != nil {
		return nil, err
	}
	for _, name := range t.Defaults.Packs {
		var pf PackFile
		if err := loadEmbedded("packs/"+name+".yaml", &pf); err != nil {
			return nil, err
		}
		t.Packs[name] = pf
	}
	return t, nil
}

// builtinTables returns the compiled tables. Every call builds fresh values,
// so a caller may change what it gets. Only the bootstrap build of the
// generator has no generated code and reads the YAML sources instead.
func builtinTables() (*Tables, error) {
	if t := generatedTables(); t != nil {
		return t, nil
	}
	return SourceTables()
}

// pack returns the named pack of the tables.
func (t *Tables) pack(name string) (PackFile, error) {
	pf, ok := t.Packs[name]
	if !ok {
		return PackFile{}, fmt.Errorf("policy: unknown pack %q", name)
	}
	return pf, nil
}

// intPtr is used by the generated tables for optional numbers.
func intPtr(v int) *int { return &v }
