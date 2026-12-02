package secrets

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// commandMatcher classifies commands from the table of commands.yml. It is
// read-only after construction.
type commandMatcher struct {
	byName map[string]*spec.Command
	eval   evaluator
}

func (r *Redactor) buildCommands() (*commandMatcher, error) {
	table, err := spec.LoadCommands(r.data)
	if err != nil {
		return nil, fmt.Errorf("secrets: %w", err)
	}
	m := &commandMatcher{byName: make(map[string]*spec.Command), eval: evaluator{cls: r.cls}}
	for i := range table.Commands {
		cmd := &table.Commands[i]
		for _, n := range cmd.Names {
			m.byName[n] = cmd
		}
	}
	return m, nil
}

// SecretCommand reports commands whose output is, or very likely contains, a
// secret dump: environment listings, secret store reads, token printers,
// keychain readers and container or cluster inspection that exposes
// environment variables. name is the command word as typed (a path is reduced
// to its base name, a .exe suffix is dropped, case is ignored) and args are
// the arguments without it.
//
// Reading credential files with cat, head or grep is not covered here, that is
// CredentialPath's job on the file operands. Wrapper commands (sudo, env cmd,
// xargs, time) are expected to be unwrapped by the caller.
//
// Matching is deliberately generous: a flag that takes a value may be mistaken
// for a sub command word, which can only add questions, never remove them.
// Benign siblings stay quiet, for example kubectl get secret without an output
// format prints names only. When the table cannot be loaded the answer is a
// match.
func (r *Redactor) SecretCommand(name string, args []string) (PathMatch, bool) {
	m, err := r.cmds.get(r.buildCommands)
	if err != nil {
		return r.unavailable(), true
	}
	return m.match(name, args)
}

func (m *commandMatcher) match(name string, args []string) (PathMatch, bool) {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(name, `\`, "/")))
	cmd, ok := m.byName[strings.TrimSuffix(base, ".exe")]
	if !ok {
		return PathMatch{}, false
	}
	parsed := newArgs(args)
	for i := range cmd.Rules {
		cr := &cmd.Rules[i]
		if cr.When != nil && !m.eval.eval(cr.When, parsed) {
			continue
		}
		if cr.Verdict == spec.VerdictAllow {
			return PathMatch{}, false
		}
		return PathMatch{
			Rule:     firstString(cr.Rule, cmd.Rule),
			Category: firstString(cr.Category, cmd.Category),
			Why:      cr.Why,
		}, true
	}
	return PathMatch{}, false
}

func firstString(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
