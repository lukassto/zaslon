package policy

import (
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// unitKind says what a [Unit] is.
type unitKind int

const (
	unitCommand  unitKind = iota // one simple command of a shell line
	unitShell                    // a whole shell line (pipelines, parse state)
	unitFile                     // one path a file tool reads or writes
	unitURL                      // one URL a fetch tool requests
	unitOversize                 // input over a limit, never analysed
	unitInput                    // the whole text of a call, judged once by the canary rules
)

// access is a path a command or tool reads or writes.
type access struct {
	path  string
	write bool
}

// Unit is the smallest thing a rule judges.
type unit struct {
	kind  unitKind
	call  *Call
	env   *pathEnv
	cfg   *Config
	data  *accessData
	creds Credentials
	// canary is the decoy registry of this call, nil when none is wired.
	canary CanaryChecker
	// grants is what relaxes a path rule for a write, nil when no grant may.
	grants GrantChecker
	// probes asks for context facts, nil when no provider is wired.
	probes *probeCtx

	an       *shell.Analysis
	children []*unit
	cmd      *shell.Command
	index    int

	path  string
	write bool
	url   string
	what  string

	accs     []access
	accsDone bool

	// findings are what the content analysers found in the text this unit
	// writes into a file, see content.go.
	findings []contentFinding

	// pathCreds caches the credential findings of the unit's paths, because
	// several credential rules ask for them and each lookup walks the catalogue.
	pathCreds     []credHit
	pathCredsDone bool
}

// accesses lists the paths the unit reads or writes.
func (u *unit) accesses() []access {
	if u.accsDone {
		return u.accs
	}
	u.accsDone = true
	switch u.kind {
	case unitFile:
		u.accs = []access{{path: u.path, write: u.write}}
	case unitCommand:
		u.accs = commandAccesses(u.cmd, u.data, u.cfg.Limits.MaxPathBytes)
		if name := lowerBase(u.cmd.Name); u.an != nil && u.data.lists(u.cmd, name) && u.data.feedsReader(u.an, u.index) {
			fed := argAccesses(u.cmd, name, u.data, u.cfg.Limits.MaxPathBytes)
			if len(fed) == 0 {
				// A listing without an operand lists the working directory.
				fed = []access{{path: "."}}
			}
			// The reader gets every file below the directory, so the directory
			// counts as the glob of its files: ~/.aws is read as ~/.aws/*, which
			// the catalogue judges by the strictest entry that lies inside.
			for _, a := range fed {
				u.accs = append(u.accs, a, access{path: strings.TrimRight(a.path, "/") + "/*"})
			}
		}
	case unitShell, unitURL, unitOversize, unitInput:
	}
	return u.accs
}

// hosts lists the hosts the unit talks to. Tokens with a scheme or a user@
// prefix are found in all arguments. With bare set, the operands are read as
// possible hosts too (nc, curl without a scheme).
func (u *unit) hosts(bare bool, ops []operand) []string {
	var out []string
	switch u.kind {
	case unitURL:
		out = appendHost(out, u.url, true)
	case unitCommand:
		for _, a := range u.cmd.Args {
			out = appendHost(out, a, false)
		}
		if bare {
			for _, op := range ops {
				out = appendHost(out, op.val, true)
			}
		}
	case unitShell, unitFile, unitOversize, unitInput:
	}
	return out
}

func appendHost(out []string, tok string, bare bool) []string {
	if h, ok := hostOf(tok, bare); ok {
		return append(out, h)
	}
	return out
}

// commandName is the lower-case command word without a ".exe" suffix.
func (u *unit) commandName() string {
	if u.cmd == nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.cmd.Name), ".exe")
}

// subject names what acts: the command word of a command unit, else the tool.
func (u *unit) subject() string {
	if u.cmd != nil {
		return u.commandName()
	}
	return u.call.Tool
}
