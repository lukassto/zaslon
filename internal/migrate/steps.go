package migrate

import "go.yaml.in/yaml/v3"

// ConfigSteps is the chain of the user config file (config.yml).
//
//	0 to 1: version 0 is a file written before the version field existed. The
//	        keys are identical, so the step only has the engine add `version: 1`.
func ConfigSteps() []Step {
	return []Step{{From: 0, Apply: keepKeys}}
}

// PolicySteps is the chain of policy files. Policy files carried the version
// field from the start, so the chain begins at version 1 and is empty.
func PolicySteps() []Step { return nil }

// keepKeys is a step whose only change is the version stamp the engine adds.
func keepKeys(*yaml.Node) error { return nil }
