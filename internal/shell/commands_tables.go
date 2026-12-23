package shell

// followKind says how the analysis follows what a command executes.
type followKind uint8

const (
	followShell followKind = iota + 1
	followEval
	followSource
	followTrap
	followSSH
	followDocker
	followKube
	followFind
	followWatch
	followSu
	followUnset
	followPrintf
	followRead
)

// kindNames maps the keys of the followers table to their kind.
func kindNames() map[string]followKind {
	return map[string]followKind{
		"shell": followShell, "eval": followEval, "source": followSource, "trap": followTrap,
		"ssh": followSSH, "docker": followDocker, "kube": followKube, "find": followFind,
		"watch": followWatch, "su": followSu, "unset": followUnset, "printf": followPrintf, "read": followRead,
	}
}

// commands is the compiled form of data/commands.yml.
type commands struct {
	// followers says which kind of follower handles a command name.
	followers map[string]followKind
	// subscript are the builtins that evaluate array subscripts.
	subscript nameSet
	// trapDeferred are the signals whose trap handler runs only at exit.
	trapDeferred nameSet
	// knownAssignVars are the variables whose unresolved use in the value of an
	// assignment is not an unknown entry: the policy reads them by name.
	knownAssignVars nameSet
	// shellOpts and sshOpts are the options that consume a word.
	shellOpts nameSet
	sshOpts   nameSet
	container containerTable
	docker    dockerTable
	kube      kubeTable
	find      findTable
	watch     watchTable
	// suFlags introduce the command string of su.
	suFlags nameSet
	// optionExec lists, per command name, what its options and environment
	// variables execute. A command can have several entries and also a
	// follower of its own.
	optionExec map[string][]optionSpec
}

type containerTable struct {
	execSubs   nameSet
	nestedSubs nameSet
	compose    string
}

type dockerTable struct {
	global        nameSet
	composeGlobal nameSet
	runOpts       nameSet
	entrypoint    string
}

type kubeTable struct {
	global   nameSet
	execOpts nameSet
}

type findTable struct {
	execFlags   nameSet
	terminators nameSet
	nameFlags   nameSet
}

type watchTable struct {
	optsWithArg nameSet
	execFlags   nameSet
}
