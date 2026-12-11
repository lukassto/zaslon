//go:build zaslon_bootstrap

package mcphost

// generatedLimits is empty in the bootstrap build, which the generator uses
// so that it compiles even when the generated file does not match the types.
func generatedLimits() *Limits { return nil }
