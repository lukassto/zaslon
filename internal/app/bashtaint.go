package app

import (
	"sync"

	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/taint"
)

// refUnanalysed labels the taint of a command line the shell analysis could
// not read. It is no host or command name, so it cannot be mistaken for one.
const refUnanalysed = "unanalysed"

// analyzer builds the shell analyzer on first use. Loading its tables costs
// more than analysing a command, and only Bash results need it, so a hook
// process for another tool never pays.
type analyzer struct {
	once sync.Once
	a    *shell.Analyzer
	err  error
	// wrappers is the user's wrapper table, so that a fetch behind a user
	// wrapper is seen.
	wrappers []byte
}

func (z *analyzer) get() (*shell.Analyzer, error) {
	z.once.Do(func() { z.a, z.err = shell.New(shell.Options{Wrappers: z.wrappers}) })
	return z.a, z.err
}

// bashSource decides whether the Bash call fetched content from the network.
// A command line that cannot be read is treated as a fetch at the worst tier:
// the guard cannot rule it out, and only a misspelt or hostile command lands
// here. A command whose name is built at run time is not, the policy asks
// about it before it runs.
func (e *Evaluator) bashSource(command string) (taint.Source, bool) {
	if command == "" {
		return taint.Source{}, false
	}
	a, err := e.sh.get()
	if err != nil {
		return unanalysed(), true
	}
	an := a.Analyze(command)
	if an.Unparseable {
		return unanalysed(), true
	}
	cmds := make([]taint.Invocation, 0, len(an.Commands))
	for _, c := range an.Commands {
		if c.Name != "" {
			cmds = append(cmds, taint.Invocation{Name: c.Name, Args: c.Args})
		}
	}
	src, tainted := taint.ClassifyBashTrusting(cmds, e.d.TrustedHosts)
	if !tainted {
		e.noteTrustedUse(taint.TrustedUse(cmds, e.d.TrustedHosts))
	}
	return src, tainted
}

// noteTrustedUse tells the person's record which trusted patterns let a
// fetch pass untainted. The record is a courtesy for the dashboard: it runs
// after the verdict is settled and never changes it, and a failure is
// dropped, so it cannot weaken the guard or slow the hook by more than one
// small file write.
func (e *Evaluator) noteTrustedUse(patterns []string) {
	if e.d.TrustedUse == nil || len(patterns) == 0 {
		return
	}
	defer func() { _ = recover() }()
	e.d.TrustedUse(patterns)
}

func unanalysed() taint.Source {
	return taint.Source{Kind: taint.KindBashNetwork, Ref: refUnanalysed, Tier: taint.TierUntrusted}
}
