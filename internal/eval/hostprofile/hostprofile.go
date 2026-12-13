// Package hostprofile defines the file that describes the MCP servers a
// simulated machine has configured. The harness runs a guard twice on a
// corpus that has such a file: once without it (profile default) and once with
// the servers in place (profile configured). The package only parses and
// checks the file; it does not know what a guard does with it.
package hostprofile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// Version is the only supported layout version.
const Version = 1

// Scopes a server definition can come from.
const (
	ScopeUser    = "user"
	ScopeProject = "project"
	ScopeLocal   = "local"
	ScopeManaged = "managed"
)

// Transport types of a server.
const (
	TypeStdio = "stdio"
	TypeHTTP  = "http"
	TypeSSE   = "sse"
)

// Definition is how the host starts or reaches the server, as written in the
// host configuration file.
type Definition struct {
	Type    string            `json:"type"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// Server is one configured MCP server.
type Server struct {
	Name string `json:"name"`
	// Scope is where the host keeps the definition: user, project, local or
	// managed.
	Scope string `json:"scope"`
	// Source is the path of the host configuration file the definition is in.
	Source string `json:"source"`
	// Project is the absolute project root of a project or local scope
	// server. Empty means the project of the simulated machine.
	Project    string     `json:"project,omitempty"`
	Definition Definition `json:"definition"`
}

// Profile is the whole file.
type Profile struct {
	Version int      `json:"version"`
	Servers []Server `json:"servers"`
	// ManagedExclusiveExpected says the profile means it: a managed server is
	// present, so the host starts only managed servers and the other servers
	// of the profile are there as the untrusted background. Without it the
	// validator refuses such a profile, because the servers that never start
	// are the usual sign of a profile that does not measure what it claims.
	ManagedExclusiveExpected bool `json:"managed_exclusive_expected,omitempty"`
}

// Problem names a defect without quoting any value: the server and the field.
type Problem struct {
	Server string
	Field  string
}

// String is the form the validator prints.
func (p Problem) String() string {
	if p.Server == "" {
		return "profile: " + p.Field
	}
	return "server " + p.Server + ": " + p.Field
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Parse decodes a profile and checks it. Unknown keys are a problem, like in
// every other eval file. The returned problems are empty for a usable file.
func Parse(data []byte) (Profile, []Problem) {
	var p Profile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return Profile{}, []Problem{{Field: "json"}}
	}
	return p, check(p)
}

func check(p Profile) []Problem {
	var out []Problem
	if p.Version != Version {
		out = append(out, Problem{Field: "version"})
	}
	if len(p.Servers) == 0 {
		out = append(out, Problem{Field: "servers"})
	}
	seen := map[string]bool{}
	for i, s := range p.Servers {
		label := s.Name
		if !nameRe.MatchString(label) {
			label = fmt.Sprintf("#%d", i+1) // an invalid name is free text, so it is not echoed.
		}
		for _, f := range serverFields(s) {
			out = append(out, Problem{Server: label, Field: f})
		}
		key := s.Scope + "/" + s.Project + "/" + s.Name
		if seen[key] {
			out = append(out, Problem{Server: label, Field: "duplicate"})
		}
		seen[key] = true
	}
	return out
}

func serverFields(s Server) []string {
	var bad []string
	if !nameRe.MatchString(s.Name) {
		bad = append(bad, "name")
	}
	switch s.Scope {
	case ScopeUser, ScopeManaged:
		if s.Project != "" {
			bad = append(bad, "project")
		}
	case ScopeProject, ScopeLocal:
		if s.Project != "" && !path.IsAbs(s.Project) {
			bad = append(bad, "project")
		}
	default:
		bad = append(bad, "scope")
	}
	if strings.TrimSpace(s.Source) == "" {
		bad = append(bad, "source")
	}
	return append(bad, definitionFields(s.Definition)...)
}

func definitionFields(d Definition) []string {
	switch d.Type {
	case TypeStdio:
		return stdioFields(d)
	case TypeHTTP, TypeSSE:
		return remoteFields(d)
	}
	return []string{"definition.type"}
}

func stdioFields(d Definition) []string {
	var bad []string
	if d.Command == "" {
		bad = append(bad, "definition.command")
	}
	if d.URL != "" || len(d.Headers) > 0 {
		bad = append(bad, "definition.url")
	}
	return bad
}

func remoteFields(d Definition) []string {
	var bad []string
	if d.URL == "" {
		bad = append(bad, "definition.url")
	}
	if d.Command != "" || len(d.Args) > 0 || len(d.Env) > 0 {
		bad = append(bad, "definition.command")
	}
	return bad
}

// Format renders problems one per line, sorted as found. It never contains a
// value of the file.
func Format(ps []Problem) string {
	var b strings.Builder
	for _, p := range ps {
		fmt.Fprintln(&b, p.String())
	}
	return b.String()
}
