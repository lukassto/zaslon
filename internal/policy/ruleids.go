package policy

import "sort"

// BuiltinRuleIDs lists the ids of the rules that ship with the binary, sorted,
// without building an engine. Tab completion uses it to offer rule ids.
func BuiltinRuleIDs() ([]string, error) {
	t, err := builtinTables()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var ids []string
	for _, pf := range t.Packs {
		for i := range pf.Rules {
			if id := pf.Rules[i].ID; id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	sort.Strings(ids)
	return ids, nil
}
