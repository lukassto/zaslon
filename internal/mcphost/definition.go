package mcphost

import (
	"errors"
	"regexp"
	"strings"
)

// Scope says where a definition was found. The values are the scope names of
// the host, so they can be shown as they are.
type Scope string

// Scopes of a definition.
const (
	// ScopeUser is the mcpServers table at the top of the per-user file.
	ScopeUser Scope = "user"
	// ScopeLocal is the mcpServers table under one project entry of the
	// per-user file.
	ScopeLocal Scope = "local"
	// ScopeProject is the .mcp.json of a repository.
	ScopeProject Scope = "project"
	// ScopeManaged is the file an administrator places for the whole machine.
	ScopeManaged Scope = "managed"
)

// Errors of the readers and of the lookup.
var (
	// ErrTooLarge means the file is over the size cap.
	ErrTooLarge = errors.New("mcphost: config file too large")
	// ErrMalformed means the file is not a JSON object of the expected shape.
	ErrMalformed = errors.New("mcphost: config file is malformed")
	// ErrTooMany means the file holds more definitions than the limit.
	ErrTooMany = errors.New("mcphost: too many server definitions")
	// ErrNotFound means no definition has that server name.
	ErrNotFound = errors.New("mcphost: server not found in host config")
	// ErrAmbiguous means two names of the winning scope become the same
	// server name in a tool name.
	ErrAmbiguous = errors.New("mcphost: server name is ambiguous")
	// ErrInvalid means the definition could not be read, so it has no identity.
	ErrInvalid = errors.New("mcphost: server definition is invalid")
	// ErrKey means the digest key is missing or too short.
	ErrKey = errors.New("mcphost: digest key is too short")
)

// Definition is one server as the host config writes it. Values are kept as
// written: a ${VAR} reference is text here and is never expanded.
type Definition struct {
	Scope Scope
	// Name is the key in the table, as written.
	Name string
	// Project is the project path of a local definition, empty otherwise.
	Project string
	// Type is the transport as written, empty when the file has none.
	Type    string
	Command string
	Args    []string
	URL     string
	// HeaderNames are the names of the HTTP headers, sorted. Their values are
	// credentials and play no part in identity.
	HeaderNames []string
	// HeadersHelper is the command that the host runs to get headers.
	HeadersHelper string
	// Env maps the variable names to their values as written.
	Env map[string]string
	// Invalid is set when the entry could not be read; Reason says why,
	// without any value of the file.
	Invalid bool
	Reason  string
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// NormalizeName is how the host turns a server name into the middle part of
// mcp__<server>__<tool>: every character outside letters, digits, underscore
// and dash becomes an underscore.
func NormalizeName(name string) string {
	return unsafeName.ReplaceAllString(name, "_")
}

// ServerOfTool returns the server part of an mcp__<server>__<tool> name.
func ServerOfTool(tool string) (string, bool) {
	rest, ok := strings.CutPrefix(tool, "mcp__")
	if !ok {
		return "", false
	}
	server, _, ok := strings.Cut(rest, "__")
	if !ok || server == "" {
		return "", false
	}
	return server, true
}
