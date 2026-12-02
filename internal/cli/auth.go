package cli

import (
	"context"

	"github.com/lukassto/zaslon/internal/auth"
)

// authCmd is `zaslon auth enable|disable|status`, the possession factor for
// weakening commands. enable and disable change what protects the machine, so
// they refuse in an agent session and ask on the terminal.
type authCmd struct{ shared }

func (c authCmd) Run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		return c.usageError("cli.usage.auth", "")
	}
	switch args[0] {
	case "-h", "--help", "help":
		c.print(c.Out, "cli.usage.auth")
		return ExitOK
	case "status":
		return c.status(ctx, args[1:])
	case "enable":
		return c.enable(ctx, args[1:])
	case "disable":
		return c.disable(ctx, args[1:])
	}
	return c.usageError("cli.usage.auth", "")
}

func (c authCmd) status(ctx context.Context, args []string) int {
	if len(args) > 0 {
		return c.usageError("cli.usage.auth", "")
	}
	svc, err := c.authService(ctx)
	if err != nil {
		return c.fail(err)
	}
	st, err := svc.State()
	if err != nil {
		return c.fail(err)
	}
	required := c.yesNo(c.authRequired())
	if !st.Enabled {
		c.printf(c.Out, "cli.auth.status_off", "required", required)
		return ExitOK
	}
	where := "none"
	if st.Method == auth.MethodTOTP {
		where = svc.Vault.Name()
	}
	c.printf(c.Out, "cli.auth.status_on", "method", st.Method, "store", where, "required", required)
	if st.Method == auth.MethodTOTP && !svc.Vault.Protected() {
		c.print(c.Err, "cli.auth.weak_store")
	}
	return ExitOK
}

func (c authCmd) enable(ctx context.Context, args []string) int {
	fl := c.newFlags("auth enable")
	pass := fl.Bool("passphrase", false, "")
	if done, code := c.parse(fl, args, "cli.usage.auth"); done {
		return code
	}
	if fl.NArg() > 0 {
		return c.usageError("cli.usage.auth", "")
	}
	if c.refuseAgent("auth enable", c.guardConfig()) || !c.ttyAnswer("auth enable", "cli.auth.confirm_enable") {
		return ExitFail
	}
	svc, err := c.authService(ctx)
	if err != nil {
		return c.fail(err)
	}
	if *pass {
		return c.enablePassphrase(svc)
	}
	return c.enableTOTP(ctx, svc)
}

func (c authCmd) enableTOTP(ctx context.Context, svc auth.Service) int {
	en, err := svc.BeginTOTP(ctx)
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.auth.enrol", "uri", en.URI, "secret", en.Secret, "store", en.Store)
	if !en.Protected {
		c.print(c.Err, "cli.auth.weak_store")
	}
	if !c.askFactor(ctx, "auth enable", "cli.auth.prompt_first", svc.FinishEnrollment) {
		return ExitFail
	}
	c.print(c.Out, "cli.auth.enabled")
	return ExitOK
}

func (c authCmd) enablePassphrase(svc auth.Service) int {
	first, ok := c.readSecret("auth enable", c.Msg.Text("cli.auth.prompt_new"))
	if !ok {
		return ExitFail
	}
	again, ok := c.readSecret("auth enable", c.Msg.Text("cli.auth.prompt_again"))
	if !ok {
		return ExitFail
	}
	if first != again {
		c.print(c.Err, "cli.auth.mismatch")
		return ExitFail
	}
	if err := svc.EnablePassphrase(first); err != nil {
		return c.fail(err)
	}
	c.print(c.Out, "cli.auth.enabled")
	return ExitOK
}

func (c authCmd) disable(ctx context.Context, args []string) int {
	if len(args) > 0 {
		return c.usageError("cli.usage.auth", "")
	}
	if c.refuseAgent("auth disable", c.guardConfig()) {
		return ExitFail
	}
	if c.authRequired() {
		c.print(c.Err, "cli.auth.disable_managed")
		return ExitFail
	}
	svc, err := c.authService(ctx)
	if err != nil {
		return c.fail(err)
	}
	st, err := svc.State()
	if err != nil {
		return c.fail(err)
	}
	if !st.Enabled {
		c.print(c.Out, "cli.auth.already_off")
		return ExitOK
	}
	if !c.ttyAnswer("auth disable", "cli.auth.confirm_disable") || !c.askFactor(ctx, "auth disable", "cli.auth.prompt_"+st.Method, svc.Disable) {
		return ExitFail
	}
	c.print(c.Out, "cli.auth.disabled")
	return ExitOK
}

func (c authCmd) yesNo(b bool) string {
	if b {
		return c.Msg.Text("cli.auth.yes")
	}
	return c.Msg.Text("cli.auth.no")
}
