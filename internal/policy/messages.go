package policy

import "fmt"

// messages are the compiled engine-level texts of the config.
type messages struct {
	defaultAllow, taintEscalated, userAllowApplied      Template
	projectUnpinned, projectInvalid, projectAllowIgnore Template
	oversizeUnit, internalError, traceTruncated         Template
	unknownHost                                         Template
}

func compileMessages(c *Config) (messages, error) {
	allowed := messagePlaceholders()
	var m messages
	dst := map[string]*Template{
		"default_allow": &m.defaultAllow, "taint_escalated": &m.taintEscalated,
		"user_allow_applied": &m.userAllowApplied, "project_unpinned": &m.projectUnpinned,
		"project_invalid": &m.projectInvalid, "project_allow_ignored": &m.projectAllowIgnore,
		"oversize_unit": &m.oversizeUnit, "internal_error": &m.internalError,
		"trace_truncated": &m.traceTruncated, "unknown_host": &m.unknownHost,
	}
	for name, text := range c.messageTexts() {
		t, err := parseTemplate(text, allowed[name])
		if err != nil {
			return messages{}, fmt.Errorf("policy: message %s: %w", name, err)
		}
		*dst[name] = t
	}
	return m, nil
}
