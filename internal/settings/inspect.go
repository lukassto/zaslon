package settings

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
)

// HookEntry is one command hook found in a settings document.
type HookEntry struct {
	Event     string
	Matcher   string
	Type      string
	Command   string
	Args      []string
	OnFailure string
	Timeout   *float64
	// Own is true for Zaslon's hooks. Binary and Arg are set then.
	Own    bool
	Binary string
	Arg    string
}

// Summary is what Inspect finds in one settings document.
type Summary struct {
	Hooks []HookEntry
	// DisableAllHooks and AllowManagedHooksOnly are nil when the key is absent.
	DisableAllHooks       *bool
	AllowManagedHooksOnly *bool
}

// object decodes a JSON object into its raw members. Go's struct decoding
// matches keys case-insensitively, but Claude Code does not, so a key like
// "Command" must not count as "command". Reading members from a map keeps
// the match exact.
func object(raw json.RawMessage) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err //nolint:wrapcheck // callers add the catalogue context
	}
	return m, nil
}

// Inspect reads the hook related parts of a settings document. Keys that
// have the wrong type make it fail: the host would reject or drop them, and
// the doctor should say so instead of guessing.
func (c *Config) Inspect(data []byte) (Summary, error) {
	var s Summary
	if len(bytes.TrimSpace(data)) == 0 {
		return s, nil
	}
	doc, err := object(data)
	if err != nil {
		return s, c.errorf("inspect.not_readable", err)
	}
	if s.DisableAllHooks, err = c.boolKey(doc, "disableAllHooks"); err != nil {
		return s, err
	}
	if s.AllowManagedHooksOnly, err = c.boolKey(doc, "allowManagedHooksOnly"); err != nil {
		return s, err
	}
	if raw, ok := doc["hooks"]; ok && string(raw) != "null" {
		s.Hooks, err = c.hookEntries(raw)
	}
	return s, err
}

// hookEntries reads settings["hooks"].
func (c *Config) hookEntries(raw json.RawMessage) ([]HookEntry, error) {
	var events map[string][]json.RawMessage
	if err := json.Unmarshal(raw, &events); err != nil {
		return nil, c.errorf("inspect.hooks_shape", err)
	}
	var out []HookEntry
	// Map iteration order is random, so walk the events sorted to keep the
	// result stable.
	for _, ev := range slices.Sorted(maps.Keys(events)) {
		for _, g := range events[ev] {
			entries, err := c.groupEntries(ev, g)
			if err != nil {
				return nil, c.errorf("inspect.hooks_event", err, "event", ev)
			}
			out = append(out, entries...)
		}
	}
	return out, nil
}

// groupEntries reads one matcher group.
func (c *Config) groupEntries(event string, raw json.RawMessage) ([]HookEntry, error) {
	g, err := object(raw)
	if err != nil {
		return nil, c.errorf("inspect.not_readable", err)
	}
	var matcher string
	if m, ok := g["matcher"]; ok {
		if err := json.Unmarshal(m, &matcher); err != nil {
			return nil, c.errorf("inspect.matcher_string", nil)
		}
	}
	var hooks []json.RawMessage
	if h, ok := g["hooks"]; ok {
		if err := json.Unmarshal(h, &hooks); err != nil {
			return nil, c.errorf("inspect.hooks_array", nil)
		}
	}
	var out []HookEntry
	for _, h := range hooks {
		if e, ok := c.hookEntry(event, matcher, h); ok {
			out = append(out, e)
		}
	}
	return out, nil
}

func (c *Config) hookEntry(event, matcher string, raw json.RawMessage) (HookEntry, bool) {
	rh, ok := parseHook(raw)
	if !ok {
		return HookEntry{}, false
	}
	e := HookEntry{Event: event, Matcher: matcher, Type: rh.Type, Command: rh.Command, Args: rh.Args, OnFailure: rh.OnFailure, Timeout: rh.Timeout}
	// A Zaslon command under another event is not Zaslon's registration:
	// "hook pre" only makes sense for PreToolUse, and the installer only
	// manages its own events.
	if bin, arg, own := c.ParseOwn(rh.Command, rh.Args); own && rh.Type == c.Hook.Type && c.EventFor(arg) == event {
		e.Own, e.Binary, e.Arg = true, bin, arg
	}
	return e, true
}

// rawHook is the part of a hook object that Zaslon looks at.
type rawHook struct {
	Type      string
	Command   string
	Args      []string
	OnFailure string
	Timeout   *float64
}

// parseHook reads a hook object with exact key matching. Values of the wrong
// type are treated as absent, the host would not run such a hook as written.
func parseHook(raw json.RawMessage) (rawHook, bool) {
	m, err := object(raw)
	if err != nil {
		return rawHook{}, false
	}
	var h rawHook
	_ = json.Unmarshal(m["type"], &h.Type)
	_ = json.Unmarshal(m["command"], &h.Command)
	_ = json.Unmarshal(m["args"], &h.Args)
	_ = json.Unmarshal(m["onFailure"], &h.OnFailure)
	_ = json.Unmarshal(m["timeout"], &h.Timeout)
	return h, true
}

// boolKey reads an optional boolean. The pointer is nil when the key is
// absent or null.
func (c *Config) boolKey(doc map[string]json.RawMessage, name string) (*bool, error) {
	var b *bool
	if raw := doc[name]; len(raw) != 0 && string(raw) != "null" {
		var v bool
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, c.errorf("inspect.not_boolean", nil, "name", name)
		}
		b = &v
	}
	return b, nil
}
