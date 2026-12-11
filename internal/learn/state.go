package learn

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"
)

// StateVersion is the on-disk version of the state file ("v"). A newer file
// is refused and every dismissal counts as absent, which only shows more
// suggestions, never creates an approval.
const StateVersion = 1

// ErrStateCorrupt means the state file exists but cannot be read. Readers show
// no dismissals, a writer refuses to replace it.
var ErrStateCorrupt = errors.New("learn: corrupt state file")

// Dismissal is a suggestion a person does not want to see again.
type Dismissal struct {
	ID      string `json:"id"`
	Rule    string `json:"rule"`
	Shape   string `json:"shape"`
	Project string `json:"project"`
	// At is when it was dismissed, Until when the dismissal ends. An empty
	// Until means for good, until `--undismiss`.
	At    string `json:"at"`
	Until string `json:"until,omitempty"`
}

// Active says whether the dismissal still hides its suggestion at now. An
// unreadable Until counts as ended, so a damaged value shows more, not less.
func (d Dismissal) Active(now time.Time) bool {
	if d.Until == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, d.Until)
	return err == nil && now.Before(t)
}

type stateDoc struct {
	Version   int         `json:"v"`
	Dismissed []Dismissal `json:"dismissed"`
}

// State is the file with the dismissals of a person.
type State struct {
	FS   StateFS
	Path string
}

// Dismissals returns every stored dismissal, ended ones included. A missing
// file is an empty list.
func (s State) Dismissals() ([]Dismissal, error) {
	data, err := s.FS.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("learn: read state: %w", err)
	}
	var d stateDoc
	if json.Unmarshal(data, &d) != nil || d.Version != StateVersion {
		return nil, ErrStateCorrupt
	}
	return d.Dismissed, nil
}

// Hidden returns the ids that are dismissed at now. A state that cannot be
// read hides nothing.
func (s State) Hidden(now time.Time) map[string]bool {
	list, _ := s.Dismissals()
	out := map[string]bool{}
	for _, d := range list {
		if d.Active(now) {
			out[d.ID] = true
		}
	}
	return out
}

// Dismiss stores a dismissal of the suggestion. A second one for the same id
// replaces the first. A zero for means for good.
func (s State) Dismiss(sg Suggestion, hide time.Duration, now time.Time) (Dismissal, error) {
	list, err := s.Dismissals()
	if err != nil {
		return Dismissal{}, err
	}
	d := Dismissal{ID: sg.ID, Rule: sg.Scope.Value, Shape: sg.Shape, Project: sg.Project, At: now.UTC().Format(time.RFC3339)}
	if hide > 0 {
		d.Until = now.UTC().Add(hide).Format(time.RFC3339)
	}
	list = append(slices.DeleteFunc(list, func(o Dismissal) bool { return o.ID == sg.ID }), d)
	return d, s.save(list)
}

// ErrNotDismissed means no dismissal has the given id.
var ErrNotDismissed = errors.New("learn: that suggestion is not dismissed")

// Undismiss removes a dismissal.
func (s State) Undismiss(id string) error {
	list, err := s.Dismissals()
	if err != nil {
		return err
	}
	n := len(list)
	list = slices.DeleteFunc(list, func(o Dismissal) bool { return o.ID == id })
	if len(list) == n {
		return ErrNotDismissed
	}
	return s.save(list)
}

func (s State) save(list []Dismissal) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if list == nil {
		list = []Dismissal{}
	}
	if err := enc.Encode(stateDoc{Version: StateVersion, Dismissed: list}); err != nil {
		return fmt.Errorf("learn: encode state: %w", err)
	}
	if err := s.FS.WriteFile(s.Path, buf.Bytes(), indexMode); err != nil {
		return fmt.Errorf("learn: write state: %w", err)
	}
	return nil
}
