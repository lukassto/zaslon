package shell

import (
	"fmt"
	"strings"
)

// valueKind says what the value of an option or variable is.
type valueKind uint8

const (
	// valShell is text for sh -c.
	valShell valueKind = iota + 1
	// valArgv is a command line the tool starts with one more argument.
	valArgv
	// valProgram is one program name, started with one unknown operand.
	valProgram
	// valWritePath is a file the tool writes.
	valWritePath
	// valExBang is an Ex command of vim: the text after "!" is shell text.
	valExBang
	// valSed is a sed script, read by the parser in sed_script.go.
	valSed
)

// valueKinds maps the value names of commands.yml to their kind.
func valueKinds() map[string]valueKind {
	return map[string]valueKind{
		"shell": valShell, "argv": valArgv, "program": valProgram,
		"write_path": valWritePath, "ex_bang": valExBang, "sed_script": valSed,
	}
}

// optionSpec is one entry of the option_exec table, compiled.
type optionSpec struct {
	kind    valueKind
	options nameSet
	// keys and skip are lower case, they are compared without case.
	keys    nameSet
	skip    nameSet
	env     nameSet
	strip   string
	cluster bool
}

// plusOption is the spelling of an Ex command given as "+cmd".
const plusOption = "+"

func validOptionSpelling(s string) bool { return s == plusOption || validFlag(s) }

// compileOptionExec builds the per-command lists of the option_exec table.
func compileOptionExec(f *commandsFile, out *commands) error {
	out.optionExec = map[string][]optionSpec{}
	kinds := valueKinds()
	for i, e := range f.OptionExec {
		what := fmt.Sprintf("option_exec entry %d", i+1)
		kind, ok := kinds[e.Value]
		if !ok {
			return fmt.Errorf("%s: unknown value kind %q", what, e.Value)
		}
		spec, err := compileOptionSpec(what, kind, &e)
		if err != nil {
			return err
		}
		names, err := wordSet(what+" commands", e.Commands)
		if err == nil && len(names) == 0 {
			err = fmt.Errorf("%s: commands must be a non-empty list of names", what)
		}
		if err != nil {
			return err
		}
		for name := range names {
			out.optionExec[name] = append(out.optionExec[name], spec)
		}
	}
	return nil
}

func compileOptionSpec(what string, kind valueKind, e *optionExecEntry) (optionSpec, error) {
	spec := optionSpec{kind: kind, strip: e.Strip, cluster: e.Cluster}
	if kind == valSed {
		if len(e.Options)+len(e.Env)+len(e.Keys) > 0 {
			return spec, fmt.Errorf("%s: a sed_script entry takes no options, variables or keys", what)
		}
		return spec, nil
	}
	if (len(e.Options) == 0) == (len(e.Env) == 0) {
		return spec, fmt.Errorf("%s: name either options or env", what)
	}
	if len(e.Keys) > 0 && len(e.Options) == 0 || e.Strip != "" && len(e.Env) == 0 {
		return spec, fmt.Errorf("%s: keys belong to options, strip to env", what)
	}
	return spec, spec.compileSets(what, e)
}

// compileSets builds the name sets of an entry.
func (s *optionSpec) compileSets(what string, e *optionExecEntry) error {
	var err error
	if s.options, err = buildSet(what+" options", e.Options, validOptionSpelling); err != nil {
		return err
	}
	if s.env, err = wordSet(what+" env", e.Env); err != nil {
		return err
	}
	if s.keys, err = lowerSet(what+" keys", e.Keys); err != nil {
		return err
	}
	s.skip, err = lowerSet(what+" skip_values", e.Skip)
	return err
}

// lowerSet is wordSet with the words in lower case.
func lowerSet(what string, list []string) (nameSet, error) {
	low := make([]string, len(list))
	for i, w := range list {
		low[i] = strings.ToLower(w)
	}
	return wordSet(what, low)
}
