package shell

import (
	"errors"
	"fmt"
	"io/fs"
)

// loadCommands reads, validates and compiles the follower tables.
func loadCommands(fsys fs.FS) (*commands, error) {
	f, err := decodeStrict[commandsFile](fsys, fileCommands)
	if err != nil {
		return nil, err
	}
	out := &commands{}
	steps := []func(*commandsFile, *commands) error{
		compileFollowers, compileSimple, compileContainer, compileDocker, compileKube, compileFind, compileWatch, compileOptionExec,
	}
	for _, step := range steps {
		if err := step(&f, out); err != nil {
			return nil, fmt.Errorf("%s: %w", fileCommands, err)
		}
	}
	return out, nil
}

// compileFollowers builds the command name to follower kind map. A name under
// two kinds, or a kind the code does not know, is an error.
func compileFollowers(f *commandsFile, out *commands) error {
	kinds := kindNames()
	out.followers = map[string]followKind{}
	for key, names := range f.Followers {
		kind, ok := kinds[key]
		if !ok {
			return fmt.Errorf("followers: unknown kind %q", key)
		}
		set, err := wordSet("followers "+key, names)
		if err != nil {
			return err
		}
		for name := range set {
			if _, dup := out.followers[name]; dup {
				return fmt.Errorf("followers: %q appears under more than one kind", name)
			}
			out.followers[name] = kind
		}
	}
	if len(out.followers) == 0 {
		return errors.New("followers: the table is empty")
	}
	return nil
}

// compileSimple handles the tables that are a plain list.
func compileSimple(f *commandsFile, out *commands) error {
	var err error
	if out.subscript, err = wordSet("subscript_builtins", f.SubscriptBuiltins); err != nil {
		return err
	}
	if out.trapDeferred, err = wordSet("trap deferred_signals", f.Trap.DeferredSignals); err != nil {
		return err
	}
	if out.knownAssignVars, err = wordSet("assign known_vars", f.Assign.KnownVars); err != nil {
		return err
	}
	if out.shellOpts, err = flagSet("shell opts_with_arg", f.Shell.OptsWithArg); err != nil {
		return err
	}
	if out.sshOpts, err = nonEmptyFlags("ssh opts_with_arg", f.SSH.OptsWithArg); err != nil {
		return err
	}
	out.suFlags, err = nonEmptyFlags("su command_flags", f.Su.CommandFlags)
	return err
}

func compileContainer(f *commandsFile, out *commands) error {
	var err error
	if out.container.execSubs, err = wordSet("container exec_subcommands", f.Container.ExecSubcommands); err != nil {
		return err
	}
	if out.container.nestedSubs, err = wordSet("container nested_subcommands", f.Container.NestedSubcommands); err != nil {
		return err
	}
	out.container.compose = f.Container.ComposeSubcommand
	if !validWord(out.container.compose) {
		return fmt.Errorf("container compose_subcommand: malformed %q", out.container.compose)
	}
	return nil
}

func compileDocker(f *commandsFile, out *commands) error {
	d := f.Docker
	var err error
	if out.docker.global, err = nonEmptyFlags("docker global_opts", d.GlobalOpts); err != nil {
		return err
	}
	if out.docker.composeGlobal, err = nonEmptyFlags("docker compose_global_opts", d.ComposeGlobalOpts); err != nil {
		return err
	}
	if out.docker.runOpts, err = nonEmptyFlags("docker run_opts", d.RunOpts); err != nil {
		return err
	}
	if !validFlag(d.EntrypointOpt) {
		return fmt.Errorf("docker entrypoint_opt: malformed %q", d.EntrypointOpt)
	}
	out.docker.entrypoint = d.EntrypointOpt
	return nil
}

func compileKube(f *commandsFile, out *commands) error {
	var err error
	if out.kube.global, err = nonEmptyFlags("kube global_opts", f.Kube.GlobalOpts); err != nil {
		return err
	}
	out.kube.execOpts, err = nonEmptyFlags("kube exec_opts", f.Kube.ExecOpts)
	return err
}

func compileFind(f *commandsFile, out *commands) error {
	var err error
	if out.find.execFlags, err = nonEmptyFlags("find exec_flags", f.Find.ExecFlags); err != nil {
		return err
	}
	if out.find.nameFlags, err = nonEmptyFlags("find name_flags", f.Find.NameFlags); err != nil {
		return err
	}
	out.find.terminators, err = wordSet("find terminators", f.Find.Terminators)
	if err == nil && len(out.find.terminators) == 0 {
		err = errors.New("find terminators: the list must not be empty")
	}
	return err
}

func compileWatch(f *commandsFile, out *commands) error {
	var err error
	if out.watch.optsWithArg, err = flagSet("watch opts_with_arg", f.Watch.OptsWithArg); err != nil {
		return err
	}
	out.watch.execFlags, err = nonEmptyFlags("watch exec_flags", f.Watch.ExecFlags)
	return err
}
