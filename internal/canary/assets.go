package canary

import _ "embed" // the embedded YAML files are the single source of formats, limits and text

//go:embed assets/config.yaml
var configYAML []byte

//go:embed assets/formats.yaml
var formatsYAML []byte

//go:embed assets/messages.yaml
var messagesYAML []byte
