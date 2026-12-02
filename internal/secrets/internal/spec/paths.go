package spec

import (
	"errors"
	"fmt"
	"strings"
)

// Paths is the content of paths.yml.
type Paths struct {
	MaxPathLen              int               `yaml:"max_path_len"`
	TooLong                 Verdict           `yaml:"too_long"`
	MaxBraceAlternatives    int               `yaml:"max_brace_alternatives"`
	GlobSuffix              string            `yaml:"glob_suffix"`
	CaseInsensitivePlatform []string          `yaml:"case_insensitive_platforms"`
	HomeVars                []string          `yaml:"home_vars"`
	OtherHomes              OtherHomes        `yaml:"other_homes"`
	EnvPaths                map[string]string `yaml:"env_paths"`
	Entries                 []PathEntry       `yaml:"entries"`
}

// OtherHomes describes where the homes of other accounts live.
type OtherHomes struct {
	Prefixes []string `yaml:"prefixes"`
	Exact    []string `yaml:"exact"`
}

// PathEntry is one credential path rule of the catalogue.
type PathEntry struct {
	ID       string   `yaml:"id"`
	Category string   `yaml:"category"`
	Why      string   `yaml:"why"`
	Low      bool     `yaml:"low"`
	Patterns []string `yaml:"patterns"`
	Except   []string `yaml:"except"`
}

// Validate checks every field of p and reports all problems at once.
func (p *Paths) Validate() error {
	var errs []error
	errs = append(errs, positive("max_path_len", p.MaxPathLen)...)
	errs = append(errs, positive("max_brace_alternatives", p.MaxBraceAlternatives)...)
	errs = append(errs, p.TooLong.validate("too_long")...)
	if p.GlobSuffix == "" || len(p.HomeVars) == 0 || len(p.OtherHomes.Prefixes) == 0 {
		errs = append(errs, errors.New("glob_suffix, home_vars and other_homes.prefixes must not be empty"))
	}
	for k, v := range p.EnvPaths {
		if k != strings.ToUpper(k) || !strings.HasPrefix(v, "~") {
			errs = append(errs, fmt.Errorf("env_paths %q: names are upper case and values start with ~", k))
		}
	}
	ids := newIDSet("path rule")
	for i := range p.Entries {
		errs = append(errs, p.Entries[i].validate(ids)...)
	}
	if len(p.Entries) == 0 {
		errs = append(errs, errors.New("entries must not be empty"))
	}
	return joinProblems(errs)
}

func (e *PathEntry) validate(ids *idSet) []error {
	var errs []error
	if err := ids.add(e.ID); err != nil {
		errs = append(errs, err)
	}
	if e.Category == "" || e.Why == "" || len(e.Patterns) == 0 {
		errs = append(errs, fmt.Errorf("path rule %q needs a category, a reason and patterns", e.ID))
	}
	for _, pat := range append(append([]string{}, e.Patterns...), e.Except...) {
		if !rooted(pat) {
			errs = append(errs, fmt.Errorf("%s: pattern %q has no root (~/, / or **/)", e.ID, pat))
		}
		if strings.Contains(pat, `\`) || strings.Contains(pat, "//") {
			errs = append(errs, fmt.Errorf("%s: pattern %q is not in normal form", e.ID, pat))
		}
	}
	return errs
}

func rooted(p string) bool {
	return strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "**/")
}
