//go:build zaslon_bootstrap

package mcp

// The generated tables are empty in the bootstrap build, which the generator
// uses so that it compiles even when the generated files do not match the
// types.
func generatedCatalog() *Catalog { return nil }

func generatedDefaults() *Settings { return nil }
