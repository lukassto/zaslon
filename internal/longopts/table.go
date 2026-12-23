package longopts

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
)

// optionPattern is the spelling every listed long option must have.
var optionPattern = regexp.MustCompile(`^--[A-Za-z0-9]+(-[A-Za-z0-9]+)*$`)

// commandPattern is the spelling of a command word that names a file of a
// commands directory. Anything else cannot be a command of a listed tool.
var commandPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// table is the compiled option table of one tool.
type table struct {
	globalValue map[string]bool
	// common holds the options of every command, sorted. For a tool without
	// commands it is the whole table.
	common []string
	// byCommand holds the sorted options of each inline command, with the
	// common ones merged in.
	byCommand map[string][]string
	// dir is the commands directory, or "".
	dir string
	// fromDir caches the commands read from dir.
	fromDir map[string][]string
}

// hasCommands reports whether the tool has commands of its own, such as git push.
func (t *table) hasCommands() bool { return len(t.byCommand) > 0 || t.dir != "" }

// compileTable validates a table file and builds its lookup form.
func compileTable(name string, d *tableDoc) (*table, error) {
	common, err := sortedOptions(name+" common", d.Common)
	if err != nil {
		return nil, err
	}
	t := &table{common: common, byCommand: map[string][]string{}, globalValue: map[string]bool{}, dir: d.CommandsDir, fromDir: map[string][]string{}}
	for _, o := range d.GlobalValueOptions {
		if o == "" || o[0] != '-' {
			return nil, fmt.Errorf("%s: global value option %q is not an option", name, o)
		}
		t.globalValue[o] = true
	}
	for cmd, opts := range d.Commands {
		own, err := sortedOptions(name+" "+cmd, opts)
		if err != nil {
			return nil, err
		}
		t.byCommand[cmd] = mergeSorted(common, own)
	}
	if len(t.common) == 0 && !t.hasCommands() {
		return nil, fmt.Errorf("%s: the table lists no option", name)
	}
	return t, nil
}

// optionsOf returns the options of a command of the table, from the inline
// commands or the commands directory read through load.
func (t *table) optionsOf(cmd string, load func(dir, cmd string) ([]string, error)) ([]string, bool) {
	if opts, ok := t.byCommand[cmd]; ok {
		return opts, true
	}
	if t.dir == "" || !commandPattern.MatchString(cmd) {
		return nil, false
	}
	if opts, ok := t.fromDir[cmd]; ok {
		return opts, opts != nil
	}
	own, err := load(t.dir, cmd)
	if err != nil {
		t.fromDir[cmd] = nil
		return nil, false
	}
	opts := mergeSorted(t.common, own)
	t.fromDir[cmd] = opts
	return opts, true
}

// sortedOptions checks the spelling of the options and returns them sorted
// without duplicates.
func sortedOptions(what string, opts []string) ([]string, error) {
	out := slices.Clone(opts)
	for _, o := range out {
		if !optionPattern.MatchString(o) {
			return nil, fmt.Errorf("%s: %q is not a long option", what, o)
		}
	}
	sort.Strings(out)
	return slices.Compact(out), nil
}

func mergeSorted(a, b []string) []string {
	out := append(slices.Clone(a), b...)
	sort.Strings(out)
	return slices.Compact(out)
}
