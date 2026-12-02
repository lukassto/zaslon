package spec

import (
	"fmt"
	"io/fs"
)

// LoadLimits reads and validates limits.yml.
func LoadLimits(fsys fs.FS) (Limits, error) {
	return loadValid[Limits](fsys, FileLimits, ReadYAML[Limits])
}

// LoadNames reads and validates names.yml.
func LoadNames(fsys fs.FS) (Names, error) {
	return loadValid[Names](fsys, FileNames, ReadYAML[Names])
}

// LoadPaths reads and validates paths.yml.
func LoadPaths(fsys fs.FS) (Paths, error) {
	return loadValid[Paths](fsys, FilePaths, ReadYAML[Paths])
}

// LoadCommands reads and validates commands.yml.
func LoadCommands(fsys fs.FS) (Commands, error) {
	return loadValid[Commands](fsys, FileCommands, ReadYAML[Commands])
}

// LoadRules reads both rule files and validates them together, so ids are
// unique across the generated and the hand-written rules.
func LoadRules(fsys fs.FS) (GenRules, ExtraRules, error) {
	gen, err := ReadJSON[GenRules](fsys, FileRulesGen)
	if err != nil {
		return gen, ExtraRules{}, err
	}
	extra, err := ReadYAML[ExtraRules](fsys, FileRulesExtra)
	if err != nil {
		return gen, extra, err
	}
	if err := ValidateRules(&gen, &extra); err != nil {
		return gen, extra, fmt.Errorf("rules: %w", err)
	}
	return gen, extra, nil
}

type validator interface{ Validate() error }

func loadValid[T any, PT interface {
	*T
	validator
}](fsys fs.FS, name string, read func(fs.FS, string) (T, error)) (T, error) {
	v, err := read(fsys, name)
	if err != nil {
		return v, err
	}
	if err := PT(&v).Validate(); err != nil {
		return v, fmt.Errorf("%s: %w", name, err)
	}
	return v, nil
}
