package cli

import (
	"strings"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/shell"
)

// exactProblem says why a command cannot be the exact command of a grant, as
// the last word of its message key, or "" when it can. It must be one plain
// command with no redirect, assignment, code string or part that is only known
// at run time, and the command word must not be a path, so that a script that
// changes later is never granted. The one thing allowed behind it is the
// command that a wrapper such as ssh or sudo runs, as one command: the text is
// matched as a whole, so what runs is what the person read.
func (s shared) exactProblem(c config.Config, command string) string {
	raw, err := s.wrappers(c)
	if err != nil {
		return "dynamic"
	}
	az, err := shell.New(shell.Options{Wrappers: raw})
	if err != nil {
		return "dynamic"
	}
	an := az.Analyze(command)
	if an.Unparseable || an.Dynamic || an.Obscured || len(an.Commands) == 0 || !oneChain(an.Commands) {
		return chainReason(an)
	}
	for _, cm := range an.Commands {
		if why := commandProblem(cm); why != "" {
			return why
		}
	}
	return ""
}

// oneChain says that the commands are one command, or one command and the
// command that a wrapper of it runs.
func oneChain(cmds []shell.Command) bool {
	switch len(cmds) {
	case 1:
		return true
	case 2:
		return len(cmds[1].Wrappers) > 0 && cmds[1].Wrappers[0] == cmds[0].Name
	}
	return false
}

// chainReason is the reason code for an analysis that is not one chain.
func chainReason(an shell.Analysis) string {
	if an.Unparseable || an.Dynamic || an.Obscured || len(an.Commands) == 0 {
		return "dynamic"
	}
	return "several"
}

func commandProblem(cm shell.Command) string {
	switch {
	case unknownBeforeRun(cm):
		return "dynamic"
	case len(cm.Redirects) > 0:
		return "redirect"
	case len(cm.Assigns) > 0:
		return "assign"
	case cm.Interpreter != "" || cm.Code != "":
		return "code"
	case strings.Contains(cm.Path, "/"):
		return "path"
	}
	return ""
}

func unknownBeforeRun(cm shell.Command) bool {
	return cm.Dynamic || len(cm.DynamicArgs) > 0 || len(cm.GlobArgs) > 0 || cm.Sub != "" || cm.StdinArgs || cm.Name == ""
}
