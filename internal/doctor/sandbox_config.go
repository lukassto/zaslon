package doctor

import "errors"

// SandboxConfig is the data of the host sandbox check.
type SandboxConfig struct {
	// Prerequisites are the programs the sandbox needs, by GOOS value.
	Prerequisites map[string][]string `yaml:"prerequisites"`
	// Unsupported are the GOOS values without a host sandbox.
	Unsupported []string `yaml:"unsupported"`
}

func (s SandboxConfig) validate() []error {
	if len(s.Prerequisites) == 0 || len(s.Unsupported) == 0 {
		return []error{errors.New("sandbox.prerequisites and sandbox.unsupported must be set")}
	}
	return nil
}
