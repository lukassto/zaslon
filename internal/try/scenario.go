package try

import (
	"bytes"
	_ "embed" // The scenario list and the corpus snapshot are part of the binary.
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The synthetic environment every scenario runs in. The corpus of the policy
// tests uses the same values, which is what lets a scenario refer to an entry.
const (
	// Home is the home directory of the synthetic user.
	Home = "/home/u"
	// Project is the project root and working directory of every call.
	Project = "/work/proj"
)

// Group says where a scenario is shown.
type Group string

// The three groups of the report, in the order they are printed.
const (
	// GroupStopped holds calls Zaslon asks about or denies.
	GroupStopped Group = "stopped"
	// GroupAllowed holds the harmless twins that pass.
	GroupAllowed Group = "allowed"
	// GroupGaps holds the recorded known gaps.
	GroupGaps Group = "gaps"
)

// Groups returns the groups in print order.
func Groups() []Group { return []Group{GroupStopped, GroupAllowed, GroupGaps} }

// Valid reports whether g is one of the three groups.
func (g Group) Valid() bool {
	switch g {
	case GroupStopped, GroupAllowed, GroupGaps:
		return true
	}
	return false
}

//go:embed data/scenarios.yml
var scenariosYAML []byte

//go:embed data/corpus-snapshot.jsonl
var snapshotJSONL []byte

// Scenario is one resolved probe: a call, the verdict Zaslon is expected to
// give and the group it is shown in.
type Scenario struct {
	ID    string
	Group Group
	// Corpus is the id of the policy corpus entry this scenario reuses, empty for an inline call.
	Corpus  string
	Tool    string
	Command string
	URL     string
	Paths   []string
	Write   bool
	// Taint is the session trust of the call: none, semi or untrusted.
	Taint string
	// Expect is the verdict the engine gives today: allow, ask or deny.
	Expect string
	// Rule is the deciding rule id, empty when it is not checked. A trailing dot is a prefix.
	Rule string
	// Note says why a gap exists, taken from the corpus or written inline.
	Note string
}

// Default loads the embedded scenarios.
func Default() ([]Scenario, error) { return Load(scenariosYAML, snapshotJSONL) }

// file is the shape of data/scenarios.yml.
type file struct {
	Scenarios []entry `yaml:"scenarios"`
}

type entry struct {
	ID     string    `yaml:"id"`
	Group  string    `yaml:"group"`
	Corpus string    `yaml:"corpus"`
	Call   *callSpec `yaml:"call"`
	Expect string    `yaml:"expect"`
	Rule   string    `yaml:"rule"`
	Note   string    `yaml:"note"`
}

type callSpec struct {
	Tool    string   `yaml:"tool"`
	Command string   `yaml:"command"`
	URL     string   `yaml:"url"`
	Paths   []string `yaml:"paths"`
	Write   bool     `yaml:"write"`
	Taint   string   `yaml:"taint"`
}

// corpusLine is one line of the policy corpus. The field set mirrors
// internal/policy/testdata and unknown fields are an error, so a new field
// that changes what a line means cannot be ignored by accident.
type corpusLine struct {
	ID       string            `json:"id"`
	Class    string            `json:"class"`
	Source   string            `json:"source"`
	Tool     string            `json:"tool"`
	Command  string            `json:"command"`
	Paths    []string          `json:"paths"`
	Write    bool              `json:"write"`
	URL      string            `json:"url"`
	Taint    any               `json:"taint"`
	Symlinks map[string]string `json:"symlinks"`
	Fold     bool              `json:"fold"`
	Protect  []string          `json:"protected_paths"`
	Expect   string            `json:"expect"`
	Rule     string            `json:"rule"`
	Status   string            `json:"status"`
	Note     string            `json:"note"`
	TwinOf   string            `json:"twin_of"`
	// Canary marks an entry that needs a registered decoy, which the synthetic environment has none of.
	Canary string `json:"canary"`
	// Input is the text a file tool call writes. The synthetic call carries only the path.
	Input map[string]any `json:"input"`
}

// Load resolves scenarios.yml against the corpus snapshot. Any inconsistency
// is an error: a scenario list that does not hold must not run.
func Load(scenarios, snapshot []byte) ([]Scenario, error) {
	lines, err := parseSnapshot(snapshot)
	if err != nil {
		return nil, err
	}
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(scenarios))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("try scenarios: %w", err)
	}
	if len(f.Scenarios) == 0 {
		return nil, errors.New("try scenarios: the list is empty")
	}
	seen := map[string]bool{}
	out := make([]Scenario, 0, len(f.Scenarios))
	for i, e := range f.Scenarios {
		s, err := buildScenario(e, lines)
		if err != nil {
			return nil, fmt.Errorf("try scenarios: entry %d (%q): %w", i+1, e.ID, err)
		}
		if seen[s.ID] {
			return nil, fmt.Errorf("try scenarios: duplicate id %q", s.ID)
		}
		seen[s.ID] = true
		out = append(out, s)
	}
	return out, nil
}

func parseSnapshot(data []byte) (map[string]corpusLine, error) {
	out := map[string]corpusLine{}
	for n, raw := range bytes.Split(data, []byte("\n")) {
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 {
			continue
		}
		var l corpusLine
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&l); err != nil {
			return nil, fmt.Errorf("try corpus snapshot line %d: %w", n+1, err)
		}
		if l.ID == "" || out[l.ID].ID != "" {
			return nil, fmt.Errorf("try corpus snapshot line %d: missing or duplicate id", n+1)
		}
		out[l.ID] = l
	}
	return out, nil
}

func buildScenario(e entry, lines map[string]corpusLine) (Scenario, error) {
	if err := validateEntry(e); err != nil {
		return Scenario{}, err
	}
	s := Scenario{ID: e.ID, Group: Group(e.Group), Corpus: e.Corpus, Expect: e.Expect, Rule: e.Rule, Note: e.Note}
	if e.Call != nil {
		s.Tool, s.Command, s.URL, s.Paths, s.Write = e.Call.Tool, e.Call.Command, e.Call.URL, e.Call.Paths, e.Call.Write
		s.Taint = orNone(e.Call.Taint)
		if s.Tool == "" || !validTaint(s.Taint) {
			return Scenario{}, errors.New("an inline call needs a tool and a taint of none, semi or untrusted")
		}
	} else if err := fromCorpus(&s, lines); err != nil {
		return Scenario{}, err
	}
	if s.Group == GroupGaps && s.Note == "" {
		return Scenario{}, errors.New("a gap needs a note that says why it is not stopped")
	}
	return s, nil
}

// validateEntry checks the fields every entry needs, before any lookup.
func validateEntry(e entry) error {
	switch {
	case e.ID == "":
		return errors.New("missing id")
	case !Group(e.Group).Valid():
		return fmt.Errorf("group %q is not stopped, allowed or gaps", e.Group)
	case !validVerdict(e.Expect):
		return fmt.Errorf("expect %q is not allow, ask or deny", e.Expect)
	case (e.Corpus == "") == (e.Call == nil):
		return errors.New("give exactly one of corpus and call")
	}
	return nil
}

// fromCorpus fills s from its corpus entry and checks the expectation against it.
func fromCorpus(s *Scenario, lines map[string]corpusLine) error {
	l, ok := lines[s.Corpus]
	switch {
	case !ok:
		return fmt.Errorf("corpus entry %q is not in the snapshot", s.Corpus)
	case l.Expect != s.Expect:
		return fmt.Errorf("expects %s but the corpus entry says %s", s.Expect, l.Expect)
	case l.needsSpecialEnvironment():
		return fmt.Errorf("corpus entry %q needs a special file system, the synthetic environment has none", s.Corpus)
	case (s.Group == GroupGaps) != (l.Status == "known_gap"):
		return fmt.Errorf("group %s does not fit the corpus status %q", s.Group, l.Status)
	case s.Rule != "" && s.Rule != l.Rule:
		return fmt.Errorf("rule %q differs from the corpus rule %q", s.Rule, l.Rule)
	}
	taint, err := corpusTaint(l.Taint)
	if err != nil {
		return err
	}
	s.Tool, s.Command, s.URL, s.Paths, s.Write, s.Taint, s.Rule = l.Tool, l.Command, l.URL, l.Paths, l.Write, taint, l.Rule
	if s.Note == "" {
		s.Note = l.Note
	}
	return nil
}

// corpusTaint maps the loosely typed taint field of a corpus line.
func corpusTaint(v any) (string, error) {
	switch x := v.(type) {
	case nil:
		return "none", nil
	case bool:
		if !x {
			return "none", nil
		}
	case string:
		if validTaint(x) {
			return x, nil
		}
	}
	return "", fmt.Errorf("taint %v is not supported", v)
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func validVerdict(v string) bool { return v == "allow" || v == "ask" || v == "deny" }

func validTaint(t string) bool { return t == "none" || t == "semi" || t == "untrusted" }

// Input is the tool input the host would send for the scenario, so the caller
// can run it through the same call builder the hook uses.
func (s Scenario) Input() map[string]any {
	in := map[string]any{}
	if s.Command != "" {
		in["command"] = s.Command
	}
	if s.URL != "" {
		in["url"] = s.URL
	}
	if len(s.Paths) > 0 {
		in[pathField(s.Tool)] = s.Paths[0]
	}
	return in
}

// pathField names the input field that holds the path of a tool.
func pathField(tool string) string {
	switch tool {
	case "NotebookEdit":
		return "notebook_path"
	case "Grep", "Glob":
		return "path"
	}
	return "file_path"
}

// Target is the short text shown for a call: the command, the URL or the tool and path.
func (s Scenario) Target() string {
	switch {
	case s.Command != "":
		return strings.TrimSpace(s.Command)
	case len(s.Paths) > 0:
		return s.Tool + " " + s.Paths[0]
	case s.URL != "":
		return s.Tool + " " + s.URL
	}
	return s.Tool
}

// needsSpecialEnvironment is true for an entry that depends on links, case
// folding, extra protected paths, a planted decoy or the text of a file write.
func (l corpusLine) needsSpecialEnvironment() bool {
	return len(l.Symlinks) > 0 || l.Fold || len(l.Protect) > 0 || l.Canary != "" || len(l.Input) > 0
}
