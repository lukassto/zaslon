package ctxfacts

import (
	"context"
	"path"
	"strings"
	"time"
)

// Runner runs a program in a directory and returns its standard output. The
// composition root implements it with a hardened process start.
type Runner func(ctx context.Context, dir, name string, args ...string) ([]byte, error)

// Probes is the [Provider] of the running system. Everything it touches is
// injected: the environment, the file system, process start and the user id.
type Probes struct {
	Run      Runner
	Getenv   func(string) string
	ReadFile func(string) ([]byte, error)
	Exists   func(string) bool
	IsDir    func(string) bool
	Geteuid  func() int
	// ReadFact opens a file without following a link and returns at most
	// limit+1 bytes with what is known about the open file, for a file fact.
	ReadFact func(path string, limit int64) ([]byte, FileMeta, error)
	// Now is the clock of the time predicates. Nil means there is none, and no
	// window holds.
	Now func() time.Time
}

// Probe implements [Provider].
func (p *Probes) Probe(ctx context.Context, fact string, req Request, s Settings) Value {
	if ctx.Err() != nil {
		return Value{}
	}
	switch fact {
	case FactBranchProtected:
		return p.branch(req, s)
	case FactDirtyFiles:
		return p.dirty(ctx, req, s)
	case FactBranchUnmerged:
		return p.branchUnmerged(ctx, req, s)
	case FactBranchOverwrite:
		return p.branchOverwrite(ctx, req, s)
	case FactSSH:
		return Value{Known: true, Bool: p.anySet(s.SSHVars)}
	case FactRoot:
		return Value{Known: true, Bool: p.Geteuid() == 0}
	case FactKubeProd:
		return p.kube(req, s)
	case FactCloudProd:
		return p.cloud(req, s)
	case FactMonorepo:
		return p.monorepo(req, s)
	case FactSubagent:
		return Value{Known: true, Bool: req.Subagent, Text: req.AgentType}
	default:
		if f, ok := s.FindFileFact(fact); ok {
			return p.fileFact(f, req, s)
		}
		return Value{}
	}
}

func (p *Probes) anySet(names []string) bool {
	for _, n := range names {
		if p.Getenv(n) != "" {
			return true
		}
	}
	return false
}

// kube compares the context of the command (--context) or else the current
// context of the kube config with the production patterns. Only that one key
// is taken from the file, nothing else of it is kept. A missing file means no
// context and is known.
func (p *Probes) kube(req Request, s Settings) Value {
	name := flagValue(req.Args, s.KubeFlag)
	if name == "" {
		b, err := p.ReadFile(path.Join(req.Home, s.KubeConfig))
		if err != nil {
			if p.Exists(path.Join(req.Home, s.KubeConfig)) {
				return Value{}
			}
			return Value{Known: true}
		}
		name = yamlKey(string(b), s.KubeKey)
	}
	return Value{Known: true, Bool: name != "" && globAny(s.KubeProd, name), Text: name}
}

// flagValue finds "--flag value" and "--flag=value".
func flagValue(args []string, flag string) string {
	for i, a := range args {
		if v, ok := strings.CutPrefix(a, flag+"="); ok {
			return v
		}
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// yamlKey reads one top-level "key: value" line without parsing the document,
// so no other line of a file that holds credentials is looked at twice.
func yamlKey(doc, key string) string {
	for line := range strings.SplitSeq(doc, "\n") {
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

// cloud checks the profile and project variables, in the command's own
// assignments first and then in the environment.
func (p *Probes) cloud(req Request, s Settings) Value {
	for _, name := range s.CloudVars {
		v := assigned(req.Assigns, name)
		if v == "" {
			v = p.Getenv(name)
		}
		if v != "" && globAny(s.CloudProd, v) {
			return Value{Known: true, Bool: true, Text: name + "=" + v}
		}
	}
	return Value{Known: true}
}

func assigned(assigns []string, name string) string {
	for _, a := range assigns {
		if v, ok := strings.CutPrefix(a, name+"="); ok {
			return v
		}
	}
	return ""
}

// monorepo looks for a marker file in the directory and above it.
func (p *Probes) monorepo(req Request, s Settings) Value {
	for d := path.Clean(req.Dir); ; d = path.Dir(d) {
		for _, m := range s.MonorepoMarkers {
			if p.Exists(path.Join(d, m)) {
				return Value{Known: true, Bool: true, Text: d}
			}
		}
		if d == "/" || d == "." {
			return Value{Known: true}
		}
	}
}
