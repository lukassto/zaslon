//go:build zaslon_bootstrap

package policy

// generatedTables is empty in the bootstrap build, which the generator uses so
// that it compiles even when the generated files do not match the types.
func generatedTables() *Tables { return nil }
