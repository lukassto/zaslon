package settings

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// Matcher is the default tool matcher of both hooks. It matches every tool,
// so a tool that no list knows still reaches the guard. It is kept for
// callers that need the string as a constant, and a unit test keeps it equal
// to defaults.yml.
const Matcher = "*"

// DefaultTimeoutSeconds is the host side timeout of the hook, kept equal to
// defaults.yml by a unit test.
const DefaultTimeoutSeconds = 10

// MinOnFailureVersion is the first Claude Code version with onFailure, kept
// equal to defaults.yml by a unit test.
const MinOnFailureVersion = "2.1.295"

// Options configure an install.
type Options struct {
	// Binary is the absolute path of the installed zaslon binary.
	Binary string
	// OnFailureBlock adds onFailure "block" to the hooks. Callers set it
	// unless they know the host is older than MinOnFailureVersion.
	OnFailureBlock bool
	// TimeoutSeconds overrides the default timeout when positive.
	TimeoutSeconds int
	// Matcher overrides the default matcher when not empty. The caller owns
	// its validity: the installer writes it as given.
	Matcher string
	// GOOS selects the hook form. The empty value means the shell form.
	GOOS string
}

// hookJSON and groupJSON fix the key order of what the installer writes.
type hookJSON struct {
	Type      string   `json:"type"`
	Command   string   `json:"command"`
	Args      []string `json:"args,omitempty"`
	Timeout   int      `json:"timeout"`
	OnFailure string   `json:"onFailure,omitempty"`
}

type groupJSON struct {
	Matcher string     `json:"matcher,omitempty"`
	Hooks   []hookJSON `json:"hooks"`
}

// Group returns the matcher group that Install registers for a hook
// subcommand.
func (c *Config) Group(opts Options, arg string) any {
	timeout := opts.TimeoutSeconds
	if timeout <= 0 {
		timeout = c.Hook.DefaultTimeoutSecs
	}
	h := hookJSON{Type: c.Hook.Type, Command: c.CommandLine(opts.Binary, arg), Timeout: timeout}
	if c.UsesExecForm(opts.GOOS) {
		argv := c.Argv(opts.Binary, arg)
		h.Command, h.Args = argv[0], argv[1:]
	}
	if c.IsObserver(c.EventFor(arg)) {
		return groupJSON{Hooks: []hookJSON{h}}
	}
	if opts.OnFailureBlock {
		h.OnFailure = c.Hook.OnFailureBlock
	}
	matcher := opts.Matcher
	if matcher == "" {
		matcher = c.Matcher()
	}
	return groupJSON{Matcher: matcher, Hooks: []hookJSON{h}}
}

// Install registers the hooks in the settings document data and returns the
// new document. An empty document is treated as {}. It never touches
// anything but Zaslon's own entries: key order, indentation and all other
// settings stay byte for byte as they were. Running it twice gives the same
// result as running it once.
func (c *Config) Install(data []byte, opts Options) ([]byte, error) {
	if err := c.validateOptions(opts); err != nil {
		return nil, err
	}
	doc, err := c.prepare(data)
	if err != nil {
		return nil, err
	}
	for _, ev := range c.Hook.Events {
		doc, err = c.installEvent(doc, ev, opts)
		if err != nil {
			return nil, c.errorf("err.event", err, "event", ev.Event)
		}
	}
	return finish(data, doc), nil
}

// Uninstall removes every Zaslon hook entry from the settings document and
// cleans up the arrays and the "hooks" object that the removal left empty.
// Entries of other tools are never touched, and a document without Zaslon
// entries is returned unchanged.
func (c *Config) Uninstall(data []byte) ([]byte, error) {
	if !c.hadOwn(data) {
		return data, nil
	}
	doc, err := c.prepare(data)
	if err != nil {
		return nil, err
	}
	for _, ev := range c.Hook.Events {
		doc, err = c.uninstallEvent(doc, ev)
		if err != nil {
			return nil, c.errorf("err.event", err, "event", ev.Event)
		}
	}
	return dropEmptyHooks(doc), nil
}

// uninstallEvent removes the entries of one event and its array if that is
// left empty.
func (c *Config) uninstallEvent(doc []byte, ev Event) ([]byte, error) {
	doc, err := c.removeOwn(doc, ev.Event, ev.Arg)
	if err != nil {
		return nil, err
	}
	loc, err := c.locate(doc, ev.Event)
	if err != nil {
		return nil, err
	}
	if loc.hasArray && len(elements(doc, loc.array)) == 0 {
		doc = removeChild(doc, loc.hooks, memberSpans(doc, loc.hooks), indexOf(doc, loc.hooks, ev.Event))
	}
	return doc, nil
}

// dropEmptyHooks removes the "hooks" object when the uninstall left it empty.
func dropEmptyHooks(doc []byte) []byte {
	root := rootValue(doc)
	if m, ok, _ := findMember(doc, root, "hooks"); ok && isKind(doc, m.val, '{') && len(members(doc, m.val)) == 0 {
		return removeChild(doc, root, memberSpans(doc, root), indexOf(doc, root, "hooks"))
	}
	return doc
}

// hadOwn reports whether the original document had a Zaslon entry, so that
// Uninstall does not remove an empty "hooks" object the user wrote.
func (c *Config) hadOwn(data []byte) bool {
	s, err := c.Inspect(data)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(s.Hooks, func(h HookEntry) bool { return h.Own })
}

func memberSpans(data []byte, obj span) []span {
	ms := members(data, obj)
	out := make([]span, len(ms))
	for i, m := range ms {
		out[i] = m.full
	}
	return out
}

func indexOf(data []byte, obj span, key string) int {
	for i, m := range members(data, obj) {
		if m.key == key {
			return i
		}
	}
	return -1
}

func (c *Config) validateOptions(opts Options) error {
	if !filepath.IsAbs(opts.Binary) {
		return c.errorf("err.binary_relative", nil, "path", Printable(opts.Binary))
	}
	if filepath.Clean(opts.Binary) != opts.Binary {
		return c.errorf("err.binary_unclean", nil, "path", Printable(opts.Binary))
	}
	if strings.IndexFunc(opts.Binary, unicode.IsControl) >= 0 {
		return c.errorf("err.binary_control", nil)
	}
	base := filepath.Base(opts.Binary)
	if !slices.Contains(c.Hook.BinaryNames, base) {
		return c.errorf("err.binary_name", nil, "names", strings.Join(c.Hook.BinaryNames, " or "), "name", Printable(base))
	}
	return nil
}

// prepare validates the document and returns a working copy. An empty
// document becomes {}.
func (c *Config) prepare(data []byte) ([]byte, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return []byte("{}"), nil
	}
	if !json.Valid(data) {
		return nil, c.errorf("err.not_json", nil)
	}
	doc := bytes.Clone(data)
	if !isKind(doc, rootValue(doc), '{') {
		return nil, c.errorf("err.not_object", nil)
	}
	return doc, nil
}

// finish restores the original framing when the document was empty, and
// ensures a trailing newline for a file that did not have content.
func finish(orig, doc []byte) []byte {
	if len(bytes.TrimSpace(orig)) == 0 {
		return append(doc, '\n')
	}
	return doc
}
