package shell

import (
	"fmt"
	"io/fs"
	"strings"
)

const fileInterpreters = "interpreters.yml"

type interpretersFile struct {
	Interpreters  map[string]interpreterEntry `yaml:"interpreters"`
	VersionSuffix string                      `yaml:"version_suffix"`
	Aliases       map[string]string           `yaml:"aliases"`
}

// interpreterEntry is the data form of one interpreter.
type interpreterEntry struct {
	Flags        []string   `yaml:"flags"`
	Last         string     `yaml:"last"`
	WithArg      []string   `yaml:"with_arg"`
	Accumulate   bool       `yaml:"accumulate"`
	FirstOperand bool       `yaml:"first_operand"`
	FileFlag     string     `yaml:"file_flag"`
	Mask         *maskEntry `yaml:"mask"`
}

// interpreterSpec says how an interpreter takes code on the command line.
type interpreterSpec struct {
	lang string
	// flags are the options whose next word is the code.
	flags nameSet
	// last are letters that end an option cluster whose next word is code
	// (perl -ne, python -Sc).
	last string
	// withArg lists other options that consume a word.
	withArg nameSet
	// accumulate is true when several code options form one program.
	accumulate bool
	// firstOperand is true when the first operand is the program (awk).
	firstOperand bool
	// fileFlag names the program in a file, which is not visible.
	fileFlag string
	// mask tokenizes the code, off for a language whose code is not masked.
	mask maskLang
}

// interpreters is the compiled interpreter table.
type interpreters struct {
	specs         map[string]interpreterSpec
	versionSuffix string
	aliases       map[string]string
}

// lookup maps a command name to an interpreter name, accepting versioned
// names such as python3.12. It returns "" for any other command.
func (t *interpreters) lookup(name string) string {
	if lang, ok := t.aliases[strings.TrimRight(name, t.versionSuffix)]; ok {
		return lang
	}
	if _, ok := t.specs[name]; ok {
		return name
	}
	return ""
}

// loadInterpreters reads and compiles the interpreter table.
func loadInterpreters(fsys fs.FS) (*interpreters, error) {
	f, err := decodeStrict[interpretersFile](fsys, fileInterpreters)
	if err != nil {
		return nil, err
	}
	if len(f.Interpreters) == 0 {
		return nil, fmt.Errorf("%s: no interpreters", fileInterpreters)
	}
	out := &interpreters{
		specs: make(map[string]interpreterSpec, len(f.Interpreters)), versionSuffix: f.VersionSuffix, aliases: f.Aliases,
	}
	for name, e := range f.Interpreters {
		spec, err := compileInterpreter(name, e)
		if err != nil {
			return nil, err
		}
		out.specs[name] = spec
	}
	for alias, lang := range f.Aliases {
		if _, ok := out.specs[lang]; !ok || !validWord(alias) {
			return nil, fmt.Errorf("%s: alias %q names the unknown interpreter %q", fileInterpreters, alias, lang)
		}
	}
	return out, nil
}

// compileInterpreter validates one entry and turns its lists into sets.
func compileInterpreter(name string, e interpreterEntry) (interpreterSpec, error) {
	what := fileInterpreters + ": " + name
	if !validWord(name) {
		return interpreterSpec{}, fmt.Errorf("%s: malformed interpreter name", what)
	}
	spec := interpreterSpec{
		lang: name, last: e.Last, accumulate: e.Accumulate, firstOperand: e.FirstOperand, fileFlag: e.FileFlag,
	}
	var err error
	if spec.mask, err = compileMask(what, e.Mask); err != nil {
		return spec, err
	}
	if spec.flags, err = flagSet(what+" flags", e.Flags); err != nil {
		return spec, err
	}
	if spec.withArg, err = flagSet(what+" with_arg", e.WithArg); err != nil {
		return spec, err
	}
	if e.FileFlag != "" && !validFlag(e.FileFlag) {
		return spec, fmt.Errorf("%s: malformed file_flag %q", what, e.FileFlag)
	}
	if len(spec.flags) == 0 && !spec.firstOperand {
		return spec, fmt.Errorf("%s: needs flags or first_operand, otherwise it never yields code", what)
	}
	return spec, nil
}
