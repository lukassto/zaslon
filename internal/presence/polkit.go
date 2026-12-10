package presence

import "context"

// polkitProvider asks polkit through pkcheck whether this process is
// authorized for an action that needs the account owner, with the
// authentication agent of the login session showing the prompt. The prompt
// shows the wording of the polkit action, not the text of ours, because
// polkit takes messages only from installed action files. The action text goes
// to the audit log.
type polkitProvider struct {
	run Runner
	cfg Config
	pid string
}

// NewPolkit returns the Linux provider. pid is the process to authorize,
// normally our own.
func NewPolkit(r Runner, cfg Config, pid string) Provider {
	return polkitProvider{run: r, cfg: cfg, pid: pid}
}

// Available says that pkcheck is installed. Whether an authentication agent
// runs cannot be asked without showing a prompt, so a missing agent shows up
// as exit code 2 of Check, which is reported as "no_agent".
func (p polkitProvider) Available(ctx context.Context) bool {
	if p.run == nil || p.pid == "" {
		return false
	}
	_, exit, err := p.run.Run(ctx, p.cfg.Polkit.Tool, []string{"--version"})
	return err == nil && exit == 0
}

// Exit codes of pkcheck(1): 0 authorized, 1 not authorized, 2 no agent or no
// interaction possible, 3 the person dismissed the dialog.
func (p polkitProvider) Check(ctx context.Context, _ Action) (Result, string) {
	if p.run == nil || p.pid == "" {
		return Unavailable, "no_runner"
	}
	_, exit, err := p.run.Run(ctx, p.cfg.Polkit.Tool, []string{"--action-id", p.cfg.Polkit.ActionID, "--process", p.pid, "--allow-user-interaction"})
	if err != nil {
		return Unavailable, "start_failed"
	}
	switch exit {
	case 0:
		return Granted, "ok"
	case 1, 3:
		return Denied, "denied"
	case 2:
		return Unavailable, "no_agent"
	}
	return Unavailable, "unavailable"
}
