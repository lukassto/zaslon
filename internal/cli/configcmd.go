package cli

import (
	"context"
	"errors"
	"io/fs"

	"github.com/lukassto/zaslon/internal/config"
)

// configCmd is `zaslon config get|set|list|path`. The config file is a guard
// file, so the command refuses to run in an agent session as a defence in
// depth next to the policy.
type configCmd struct{ shared }

func (c configCmd) Run(_ context.Context, args []string) int {
	if len(args) == 0 {
		return c.usageError("cli.usage.config", "")
	}
	switch args[0] {
	case "-h", "--help", "help":
		c.print(c.Out, "cli.usage.config")
		return ExitOK
	}
	if c.refuseAgent("config", c.guardConfig()) {
		return ExitFail
	}
	return c.dispatch(args[0], args[1:])
}

// dispatch runs a subcommand with its arguments.
func (c configCmd) dispatch(sub string, rest []string) int {
	switch {
	case sub == "path" && len(rest) == 0:
		c.line(c.Out, c.configPath())
		return ExitOK
	case sub == "list" && len(rest) == 0:
		return c.list()
	case sub == "get" && len(rest) == 1:
		return c.get(rest[0])
	case sub == "set" && len(rest) == 2:
		if !c.confirmWeakening("config set") {
			return ExitFail
		}
		return c.set(rest[0], rest[1])
	}
	return c.usageError("cli.usage.config", "")
}

func (c configCmd) list() int {
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	for _, r := range res.Rows() {
		c.printf(c.Out, "cli.config.row", "key", r.Key, "value", r.Value, "origin", string(r.Origin))
	}
	return ExitOK
}

func (c configCmd) get(name string) int {
	key, ok := config.Lookup(name)
	if !ok {
		return c.fail(&config.KeyError{Key: name, Code: config.CodeUnknownKey, Value: name})
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	c.line(c.Out, key.Get(res.Config))
	return ExitOK
}

func (c configCmd) set(name, value string) int {
	key, ok := config.Lookup(name)
	if !ok {
		return c.fail(&config.KeyError{Key: name, Code: config.CodeUnknownKey, Value: name})
	}
	path := c.configPath()
	data, err := c.FS.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return c.fail(err)
	}
	out, err := config.SetInFile(data, key, value)
	if err != nil {
		return c.fail(err)
	}
	if err := c.FS.WriteFile(path, out, privateFileMode); err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.config.set", "key", name, "value", value, "path", path)
	return ExitOK
}
