package cli

import "github.com/lukassto/zaslon/internal/update"

// confirmWeakening asks on the controlling terminal before a command that
// changes what protects the machine from the agent. The question goes to
// /dev/tty and not to stdin, and no flag skips it: stdin is under the control
// of whatever started the process, and so are the environment variables that
// refuseAgent looks at. An agent that unsets them still has no terminal to
// answer on. Without a terminal the command refuses.
func (s shared) confirmWeakening(command string) bool {
	return s.confirmWith(command, s.Msg.Text("cli.confirm_weaken", "command", command))
}

// confirmWith is the terminal question of confirmWeakening with the question
// text already rendered. After a yes it asks for the possession factor when
// one is enabled or required, see requireFactor.
func (s shared) confirmWith(command, question string) bool {
	if s.Tty == nil {
		s.printf(s.Err, "cli.confirm_need_tty", "command", command)
		return false
	}
	tty, err := s.Tty()
	if err != nil {
		s.printf(s.Err, "cli.confirm_need_tty", "command", command)
		return false
	}
	defer func() { _ = tty.Close() }()
	s.line(s.Out, question)
	if answer := readLine(tty); answer != "y" && answer != "yes" {
		s.printf(s.Err, "cli.confirm_aborted", "command", command)
		return false
	}
	return s.requireFactor(command)
}

// changesBinary says whether `zaslon update` with these arguments installs a
// new binary. A check, a dry run and the help change nothing, and bad
// arguments are reported by the update itself as a usage error.
func changesBinary(args []string) bool {
	f, err := update.ParseFlags(args)
	return err == nil && !f.Help && !f.CheckOnly && !f.DryRun && !f.Notes
}
