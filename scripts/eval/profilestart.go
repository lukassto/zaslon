package main

import (
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/eval/hostprofile"
	"github.com/lukassto/zaslon/internal/mcphost"
)

// starts is what the host does with the servers of a profile for the
// simulated project.
type starts struct {
	// Started are the servers the host starts, by name.
	Started []string
	// Hidden are the servers of the project that a managed file keeps from
	// starting: with a managed file the host starts only managed servers.
	Hidden []string
	// OffProject are the project and local servers of another project, which
	// the host never starts for the simulated one.
	OffProject []hostprofile.Server
}

// hostStarts decides with the lookup of the hook (mcphost.Set), so the answer
// is the one the hook gets and no second copy of the precedence exists. Only
// the filter by project is done here, because a Set holds the definitions of
// one project.
func hostStarts(p hostprofile.Profile) starts {
	var out starts
	defs := make([]mcphost.Definition, 0, len(p.Servers))
	managed := false
	for _, s := range p.Servers {
		switch {
		case !servesSimulatedProject(s):
			out.OffProject = append(out.OffProject, s)
			continue
		case s.Scope == hostprofile.ScopeManaged:
			managed = true
		}
		defs = append(defs, mcphost.Definition{Scope: mcphost.Scope(s.Scope), Name: s.Name, Project: s.Project})
	}
	set := mcphost.NewSet(defs, managed)
	for _, d := range defs {
		if managed && d.Scope != mcphost.ScopeManaged {
			out.Hidden = append(out.Hidden, d.Name)
			continue
		}
		out.Started = appendStarted(out.Started, set, d.Name)
	}
	slices.Sort(out.Hidden)
	slices.Sort(out.Started)
	out.Started = slices.Compact(out.Started)
	return out
}

// appendStarted adds the server a definition name resolves to. A name the hook
// finds ambiguous is added as written: the host does start it and the hook
// cannot resolve it, which the placer must report as an error, not skip.
func appendStarted(names []string, set mcphost.Set, name string) []string {
	res, err := set.Resolve(mcphost.NormalizeName(name))
	if err == nil {
		return append(names, res.Effective.Name)
	}
	return append(names, name)
}

// servesSimulatedProject says whether the host could start the server for the
// simulated project by its scope and project root.
func servesSimulatedProject(s hostprofile.Server) bool {
	switch s.Scope {
	case hostprofile.ScopeProject, hostprofile.ScopeLocal:
		return s.Project == "" || path.Clean(s.Project) == simulatedProject
	}
	return true
}

// write prints the result with server names only. A nil writer prints nothing.
func (s starts) write(w io.Writer) {
	if w == nil {
		return
	}
	fmt.Fprintf(w, "profile: the host starts for %s: %s\n", simulatedProject, nameList(s.Started))
	if len(s.Hidden) > 0 {
		fmt.Fprintf(w, "profile: never started, a managed server is present: %s\n", nameList(s.Hidden))
	}
	var other []string
	for _, o := range s.OffProject {
		other = append(other, o.Name)
	}
	if len(other) > 0 {
		fmt.Fprintf(w, "profile: never started, project is not %s: %s\n", simulatedProject, nameList(other))
	}
}

func nameList(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}
