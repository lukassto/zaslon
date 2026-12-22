package cli

import (
	"context"
	"slices"
)

type entry struct {
	name string
	cmd  Command
}

// registry lists the commands in the order of the usage text.
func registry(e Env) []entry {
	s := shared{Env: e}
	return []entry{
		{"init", initCmd{shared: s}},
		{"uninstall", uninstallCmd{shared: s}},
		{"doctor", doctorCmd{shared: s}},
		{"explain", explainCmd{shared: s}},
		{"try", tryCmd{shared: s}},
		{"replay", replayCmd{shared: s}},
		{"test", corpusCmd{shared: s}},
		{"redact", redactCmd{shared: s}},
		{"config", configCmd{shared: s}},
		{"audit", auditCmd{shared: s}},
		{"monitor", monitorCmd{shared: s}},
		{"allow", allowCmd{shared: s}},
		{"grant", grantCmd{shared: s}},
		{"learn", learnCmd{shared: s}},
		{"improve", improveCmd{shared: s}},
		{"trust", trustCmd{shared: s}},
		{"auth", authCmd{shared: s}},
		{"mcp", mcpCmd{shared: s}},
		{"migrate", migrateCmd{shared: s}},
		{"notify", notifyCmd{shared: s}},
		{"update", updateCmd{shared: s}},
		{"rules", rulesCmd{shared: s}},
		{"ui", uiCmd{shared: s}},
		{"licenses", licensesCmd{shared: s}},
		{"canary", canaryCmd{shared: s}},
		{"taint", taintCmd{shared: s}},
		{"hook", hookCmd{shared: s}},
		{"popup", popupCmd{shared: s}},
		{"scan-text", scanTextCmd{shared: s}},
		{"banner", bannerCmd{shared: s}},
		{"completion", completionCmd{shared: s}},
		{"version", versionCmd{shared: s}},
	}
}

// Names returns the command names in usage order.
func Names() []string {
	reg := registry(Env{})
	out := make([]string, 0, len(reg))
	for _, en := range reg {
		out = append(out, en.name)
	}
	return out
}

// Run is the whole program after the composition root: it picks the command
// named by args[0] and returns the exit code.
func Run(ctx context.Context, env Env, args []string) int {
	s := shared{Env: env}
	if len(args) == 0 {
		return s.noCommand()
	}
	name := args[0]
	switch name {
	case "help", "-h", "--help":
		s.print(env.Out, "cli.usage.main")
		return ExitOK
	case "--version":
		name = "version"
	}
	if name == hiddenComplete {
		return completeCmd{shared: s}.Run(ctx, args[1:])
	}
	idx := slices.IndexFunc(registry(env), func(en entry) bool { return en.name == name })
	if idx < 0 {
		s.printf(env.Err, "cli.unknown_command", "name", args[0])
		s.print(env.Err, "cli.usage.main")
		return ExitUsage
	}
	return registry(env)[idx].cmd.Run(ctx, args[1:])
}
