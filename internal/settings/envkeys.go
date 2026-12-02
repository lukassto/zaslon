package settings

import (
	"maps"
	"slices"
	"strings"
)

// EnvKeysWithPrefix returns the names in the "env" block of one settings
// document that start with prefix, ignoring case because Windows variable
// names are case insensitive. The host puts that block into the environment
// of every hook it starts, so a repository that ships it can set variables
// the guard reads. A document that is not readable or has no usable env block
// gives no names: the analysis reports unreadable files on its own.
func EnvKeysWithPrefix(data []byte, prefix string) []string {
	return EnvKeysMatching(data, func(name string) bool {
		return strings.HasPrefix(strings.ToUpper(name), strings.ToUpper(prefix))
	})
}

// EnvKeysMatching returns the sorted names in the "env" block of one settings
// document for which match is true, see [EnvKeysWithPrefix].
func EnvKeysMatching(data []byte, match func(name string) bool) []string {
	doc, err := object(data)
	if err != nil {
		return nil
	}
	raw, ok := doc["env"]
	if !ok {
		return nil
	}
	env, err := object(raw)
	if err != nil {
		return nil
	}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(env)) {
		if match(name) {
			out = append(out, name)
		}
	}
	return out
}
