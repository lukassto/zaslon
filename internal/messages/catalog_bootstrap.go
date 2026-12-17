//go:build zaslon_bootstrap

package messages

// generatedTemplates is empty in the bootstrap build, which the generator uses
// so that it compiles even when the generated catalog is stale.
func generatedTemplates() map[string]string { return nil }

// generatedLocales is empty in the bootstrap build, like generatedTemplates.
func generatedLocales() map[string]map[string]string { return nil }
