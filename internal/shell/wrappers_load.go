package shell

import (
	"fmt"
	"io/fs"
)

const fileWrappers = "wrappers.yml"

type wrappersFile struct {
	Wrappers map[string]wrapperEntry `yaml:"wrappers"`
}

// wrapperEntry is the data form of one wrapper.
type wrapperEntry struct {
	WithArg      []string `yaml:"with_arg"`
	Assigns      bool     `yaml:"assigns"`
	Positional   int      `yaml:"positional"`
	NoCommand    []string `yaml:"no_command"`
	DynamicFlags []string `yaml:"dynamic_flags"`
	DynamicNote  string   `yaml:"dynamic_note"`
	StdinArgs    bool     `yaml:"stdin_args"`
}

// wrapperSpec describes how a wrapper command spells its options, so that the
// command it runs can be found.
type wrapperSpec struct {
	// withArg lists the options that consume the next word.
	withArg nameSet
	// assigns lets NAME=value words appear among the options (env, sudo).
	assigns bool
	// positional is how many non-option words precede the command (the
	// duration of timeout, the new root of chroot, the lock file of flock).
	positional int
	// noCommand lists the options that put the wrapper in a mode that runs
	// no command (command -v).
	noCommand nameSet
	// dynamicFlags lists the options that hand over a string that is not
	// followed (env -S), dynamicNote is the note for it.
	dynamicFlags nameSet
	dynamicNote  noteID
	// stdinArgs is true when the wrapper appends arguments from stdin.
	stdinArgs bool
}

// loadWrappers reads and compiles the wrapper table.
func loadWrappers(fsys fs.FS, known notes) (map[string]wrapperSpec, error) {
	f, err := decodeStrict[wrappersFile](fsys, fileWrappers)
	if err != nil {
		return nil, err
	}
	if len(f.Wrappers) == 0 {
		return nil, fmt.Errorf("%s: no wrappers", fileWrappers)
	}
	out := make(map[string]wrapperSpec, len(f.Wrappers))
	for name, e := range f.Wrappers {
		if !validWord(name) {
			return nil, fmt.Errorf("%s: malformed wrapper name %q", fileWrappers, name)
		}
		spec, err := compileWrapper(name, e, known)
		if err != nil {
			return nil, err
		}
		out[name] = spec
	}
	return out, nil
}

// compileWrapper validates one entry and turns its lists into sets.
func compileWrapper(name string, e wrapperEntry, known notes) (wrapperSpec, error) {
	what := fileWrappers + ": " + name
	if e.Positional < 0 {
		return wrapperSpec{}, fmt.Errorf("%s: positional must not be negative", what)
	}
	spec := wrapperSpec{assigns: e.Assigns, positional: e.Positional, stdinArgs: e.StdinArgs}
	var err error
	if spec.withArg, err = flagSet(what+" with_arg", e.WithArg); err != nil {
		return spec, err
	}
	if spec.noCommand, err = flagSet(what+" no_command", e.NoCommand); err != nil {
		return spec, err
	}
	if spec.dynamicFlags, err = flagSet(what+" dynamic_flags", e.DynamicFlags); err != nil {
		return spec, err
	}
	if err := checkDynamicNote(what, e, known); err != nil {
		return spec, err
	}
	spec.dynamicNote = noteID(e.DynamicNote)
	return spec, nil
}

// checkDynamicNote makes sure dynamic flags come with a note that exists, and
// that a note is not named without flags.
func checkDynamicNote(what string, e wrapperEntry, known notes) error {
	if (len(e.DynamicFlags) > 0) != (e.DynamicNote != "") {
		return fmt.Errorf("%s: dynamic_flags and dynamic_note belong together", what)
	}
	if e.DynamicNote == "" {
		return nil
	}
	if _, ok := known[noteID(e.DynamicNote)]; !ok {
		return fmt.Errorf("%s: dynamic_note %q is not in the notes catalogue", what, e.DynamicNote)
	}
	return nil
}
