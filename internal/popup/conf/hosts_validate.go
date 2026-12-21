package conf

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Labels of a host action: it jumps to the exact session, or only raises the app.
const (
	LabelSession = "session"
	LabelApp     = "app"
	// ProgramPlaceholder stands for the first existing program of an action's list.
	ProgramPlaceholder = "{program}"
	maxActionTimeoutMS = 30000
	maxNameChars       = 40
)

// Placeholders are the only names a step may use. The hook fills each one from a
// validated value; a step with a value that is missing or fails its check is not offered.
var Placeholders = []string{"bundle_id", "scheme", "project_dir", "session_id", "session_uuid", "pane_id", "iterm_guid", "program"} //nolint:gochecknoglobals // read-only table, never modified

var (
	bundlePattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,127}$`)
	schemePattern      = regexp.MustCompile(`^[a-z][a-z0-9+.-]{0,31}$`)
	placeholderPattern = regexp.MustCompile(`\{([^{}]*)\}`)
	envNamePattern     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
)

// ValidBundleID reports whether s looks like a macOS bundle identifier.
func ValidBundleID(s string) bool { return bundlePattern.MatchString(s) }

func (h Hosts) validate() error {
	problems := make([]error, 0, 4+len(h.EnvPass)+len(h.Actions)+len(h.Apps))
	problems = append(problems,
		between("hosts.action_timeout_ms", h.ActionTimeoutMS, 1, maxActionTimeoutMS),
		envName("hosts.bundle_env", h.BundleEnv), envName("hosts.project_dir_env", h.ProjectDirEnv), envName("hosts.pane_env", h.PaneEnv), envName("hosts.iterm_env", h.ItermEnv))
	for _, n := range h.EnvPass {
		problems = append(problems, envName("hosts.env_pass", n))
	}
	for _, name := range sortedKeys(h.Actions) {
		problems = append(problems, h.Actions[name].validate(name))
	}
	for _, key := range sortedKeys(h.Apps) {
		problems = append(problems, h.Apps[key].validate(key, h.Actions))
	}
	return errors.Join(problems...)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func envName(what, name string) error {
	if !envNamePattern.MatchString(name) {
		return fmt.Errorf("%s: %q is not a variable name", what, name)
	}
	return nil
}

func (a HostAction) validate(name string) error {
	where := "hosts.actions." + name
	if a.Label != LabelSession && a.Label != LabelApp {
		return fmt.Errorf("%s.label must be %q or %q", where, LabelSession, LabelApp)
	}
	if len(a.Steps) == 0 {
		return fmt.Errorf("%s.steps is empty", where)
	}
	usesProgram := false
	var problems []error
	for i, step := range a.Steps {
		problems = append(problems, validateStep(fmt.Sprintf("%s.steps[%d]", where, i), step))
		usesProgram = usesProgram || (len(step) > 0 && step[0] == ProgramPlaceholder)
	}
	if usesProgram != (len(a.Programs) > 0) {
		problems = append(problems, fmt.Errorf("%s: programs and the {program} placeholder go together", where))
	}
	for _, p := range a.Programs {
		if !strings.HasPrefix(p, "/") {
			problems = append(problems, fmt.Errorf("%s.programs: %q is not an absolute path", where, p))
		}
	}
	return errors.Join(problems...)
}

func validateStep(where string, step []string) error {
	if len(step) == 0 {
		return fmt.Errorf("%s is empty", where)
	}
	var problems []error
	// An absolute path or the program placeholder: never a name looked up on PATH.
	if step[0] != ProgramPlaceholder && !strings.HasPrefix(step[0], "/") {
		problems = append(problems, fmt.Errorf("%s: the program must be an absolute path", where))
	}
	for _, arg := range step {
		for _, m := range placeholderPattern.FindAllStringSubmatch(arg, -1) {
			if !slices.Contains(Placeholders, m[1]) {
				problems = append(problems, fmt.Errorf("%s: unknown placeholder {%s}", where, m[1]))
			}
		}
	}
	return errors.Join(problems...)
}

func (a HostApp) validate(key string, actions map[string]HostAction) error {
	where := "hosts.apps." + key
	problems := []error{a.validateIdentity(where)}
	if len(a.Match) == 0 {
		problems = append(problems, fmt.Errorf("%s.match is empty", where))
	}
	for i, m := range a.Match {
		problems = append(problems, m.validate(fmt.Sprintf("%s.match[%d]", where, i)))
	}
	for _, name := range a.Actions {
		if _, ok := actions[name]; !ok {
			problems = append(problems, fmt.Errorf("%s.actions: no action %q", where, name))
		}
	}
	return errors.Join(problems...)
}

func (a HostApp) validateIdentity(where string) error {
	var problems []error
	if n := []rune(a.Name); len(n) == 0 || len(n) > maxNameChars || strings.ContainsFunc(a.Name, isControl) {
		problems = append(problems, fmt.Errorf("%s.name must be 1 to %d printable characters", where, maxNameChars))
	}
	if a.BundleID != "" && !bundlePattern.MatchString(a.BundleID) {
		problems = append(problems, fmt.Errorf("%s.bundle_id is not a bundle identifier", where))
	}
	if a.Scheme != "" && !schemePattern.MatchString(a.Scheme) {
		problems = append(problems, fmt.Errorf("%s.scheme is not a URL scheme", where))
	}
	return errors.Join(problems...)
}

func (m HostMatch) validate(where string) error {
	given := 0
	for _, ok := range []bool{m.Equals != "", m.Prefix != "", m.Set} {
		if ok {
			given++
		}
	}
	var problems []error
	if given != 1 {
		problems = append(problems, fmt.Errorf("%s needs exactly one of equals, prefix, set", where))
	}
	return errors.Join(append(problems, envName(where, m.Var))...)
}

func isControl(r rune) bool { return r < ' ' || r == 0x7f }
