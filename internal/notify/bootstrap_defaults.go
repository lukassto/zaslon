//go:build zaslon_bootstrap

package notify

// The bootstrap build of the generator has no compiled tables, so the defaults
// come from the embedded YAML.

func generatedConfig() Config { return Config{} }

func generatedTexts() Texts { return Texts{} }
