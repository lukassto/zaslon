package shell

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"go.yaml.in/yaml/v3"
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
	// Subcommand and Separator are for user wrappers: a program that runs
	// another command only after a given first word or after a "--".
	Subcommand string `yaml:"subcommand"`
	Separator  bool   `yaml:"separator"`
	// AssignFlags are options whose value is a NAME=value pair for the wrapped
	// command, like env -S does not but a secrets launcher does (--env).
	AssignFlags []string `yaml:"assign_flags"`
	// DirFlags are options whose value is the directory the wrapped command
	// runs in (env -C, sudo -D).
	DirFlags []string `yaml:"dir_flags"`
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
	// subcommand is the word that must follow the options for the program to
	// act as a wrapper at all ("run" in "tool --as x run -- cmd"). Any other
	// sub-command of the same program is an ordinary command.
	subcommand string
	// separator says the command starts after the first "--" and nowhere else.
	separator bool
	// assignFlags lists the options whose value is recorded as an assignment
	// of the wrapped command, so that rules on assignments see it.
	assignFlags nameSet
	// dirFlags lists the options whose value is the directory the wrapped
	// command runs in. The command reports it in [Command.Dirs].
	dirFlags nameSet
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
	spec := wrapperSpec{
		assigns: e.Assigns, positional: e.Positional, stdinArgs: e.StdinArgs,
		subcommand: e.Subcommand, separator: e.Separator,
	}
	if e.Subcommand != "" && !validWord(e.Subcommand) {
		return wrapperSpec{}, fmt.Errorf("%s: malformed subcommand %q", what, e.Subcommand)
	}
	if e.Separator && (len(e.NoCommand) > 0 || len(e.DynamicFlags) > 0 || e.StdinArgs) {
		return wrapperSpec{}, fmt.Errorf("%s: separator cannot be combined with no_command, dynamic_flags or stdin_args", what)
	}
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
	if spec.assignFlags, err = flagSet(what+" assign_flags", e.AssignFlags); err != nil {
		return spec, err
	}
	if spec.dirFlags, err = flagSet(what+" dir_flags", e.DirFlags); err != nil {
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

// fileOverlay names the user's wrapper table in error messages.
const fileOverlay = "wrappers overlay"

// addOverlay merges the user's wrapper table into the built-in one. The
// overlay can only add programs: a name that the built-in table already has is
// an error, because a changed option table for sudo or env could hide the
// command behind it. Nothing is merged when any entry is invalid.
func addOverlay(table map[string]wrapperSpec, raw []byte, known notes, maxBytes int) error {
	if len(raw) > maxBytes {
		return fmt.Errorf("%s: larger than %d bytes", fileOverlay, maxBytes)
	}
	var f wrappersFile
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: %w", fileOverlay, err)
	}
	add := make(map[string]wrapperSpec, len(f.Wrappers))
	for name, e := range f.Wrappers {
		if !validWord(name) {
			return fmt.Errorf("%s: malformed wrapper name %q", fileOverlay, name)
		}
		if _, dup := table[name]; dup {
			return fmt.Errorf("%s: %s is already a built-in wrapper and cannot be redefined", fileOverlay, name)
		}
		spec, err := compileWrapper(name, e, known)
		if err != nil {
			return fmt.Errorf("%s: %w", fileOverlay, err)
		}
		add[name] = spec
	}
	for name, spec := range add {
		table[name] = spec
	}
	return nil
}
