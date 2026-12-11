package ctxfacts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

// FileFact declares a fact that is read from a JSON file the person's own tools
// write, such as a time-limited permission or an on and off switch. Zaslon only
// reads the file.
type FileFact struct {
	// Name is the name used in the context map of a rule.
	Name string `yaml:"name"`
	// Path is the file: absolute, below "~/", or below "{project}/", the
	// project directory of the call.
	Path string `yaml:"path"`
	// When lists predicates over the JSON document, see [ParsePredicate]. The
	// fact holds when the file is sound and every predicate holds.
	When []string `yaml:"when"`
	// ForSubagents lets the fact hold in a call of a subagent. Without it the
	// fact is false there, so a window a person opened for their own session is
	// never one for an agent that works on its own instructions.
	ForSubagents bool `yaml:"for_subagents"`
}

// Template placeholders of a fact path.
const (
	homePrefix    = "~/"
	projectPrefix = "{project}/"
)

var factName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// Validate checks a declaration without touching the file system.
func (f FileFact) Validate() error {
	if !factName.MatchString(f.Name) {
		return fmt.Errorf("file fact name %q must be lower case letters, digits and _, starting with a letter, at most 40 characters", f.Name)
	}
	if _, builtin := KindOf(f.Name); builtin {
		return fmt.Errorf("file fact %s has the name of a built-in fact", f.Name)
	}
	if err := checkFactPath(f.Path); err != nil {
		return fmt.Errorf("file fact %s: %w", f.Name, err)
	}
	if len(f.When) == 0 {
		return fmt.Errorf("file fact %s needs at least one predicate in when", f.Name)
	}
	for _, w := range f.When {
		if _, err := ParsePredicate(w); err != nil {
			return fmt.Errorf("file fact %s: predicate %q: %w", f.Name, w, err)
		}
	}
	return nil
}

// checkFactPath keeps a path template to the forms the reader understands.
func checkFactPath(p string) error {
	var rest string
	switch {
	case strings.HasPrefix(p, "/"):
		rest = p
	case strings.HasPrefix(p, homePrefix):
		rest = p[len(homePrefix):]
	case strings.HasPrefix(p, projectPrefix):
		rest = p[len(projectPrefix):]
	default:
		return fmt.Errorf("path %q must be absolute or start with ~/ or {project}/", p)
	}
	if rest == "" || strings.HasSuffix(p, "/") || strings.ContainsAny(rest, "\x00*?[]{}\\") {
		return fmt.Errorf("path %q is not a plain file path", p)
	}
	for _, step := range strings.Split(rest, "/") {
		if step == ".." {
			return fmt.Errorf("path %q must not contain a parent step", p)
		}
	}
	return nil
}

// ExpandPath fills the template of a path with the home and project directory
// of a call. A template whose directory is unknown has no path.
func (f FileFact) ExpandPath(home, project string) (string, bool) {
	var p string
	switch {
	case strings.HasPrefix(f.Path, homePrefix):
		if !strings.HasPrefix(home, "/") {
			return "", false
		}
		p = home + "/" + f.Path[len(homePrefix):]
	case strings.HasPrefix(f.Path, projectPrefix):
		if !strings.HasPrefix(project, "/") {
			return "", false
		}
		p = project + "/" + f.Path[len(projectPrefix):]
	default:
		p = f.Path
	}
	return path.Clean(p), true
}

// FileMeta is what the reader learned about the file it opened: facts about
// the open file itself, never about a name that may have changed since.
type FileMeta struct {
	// Regular is true for a plain file. A link, a device or a directory is not.
	Regular bool
	// Size is the size in bytes.
	Size int64
	// Perm holds the permission bits.
	Perm uint32
	// Owner is the numeric user id of the owner, or -1 when the platform has none.
	Owner int
	// ParentDefect says why a directory above the file cannot be trusted, or is
	// empty. The fact is unknown then, whatever the file holds.
	ParentDefect string
}

// FileFactStatus says what reading one file fact found, for `zaslon doctor`.
type FileFactStatus struct {
	Name string
	// Path is the file that was looked at, empty when the template had no path.
	Path string
	// Missing is true when the file does not exist. That is a normal state, the
	// tool that writes it has not run, and the fact is then known and false.
	Missing bool
	// Defect says why the file cannot be trusted: it could not be read, is
	// malformed, too large, a link, owned by another user or writable by others.
	// The fact is unknown then.
	Defect string
	// Holds is the value of the fact when there is no defect and the file exists.
	Holds bool
}

// defaultFileFactBytes is the size limit of a file when the settings name none,
// which only a hand-built Settings does.
const defaultFileFactBytes = 16 << 10

// Status reads the file of a fact and tests it.
func (p *Probes) Status(f FileFact, req Request, s Settings) FileFactStatus {
	st := FileFactStatus{Name: f.Name}
	file, ok := f.ExpandPath(req.Home, req.Project)
	if !ok {
		st.Defect = "the directory of the path is not known"
		return st
	}
	st.Path = file
	limit := int64(s.FileFactMaxBytes)
	if limit <= 0 {
		limit = defaultFileFactBytes
	}
	if p.ReadFact == nil {
		st.Defect = "this build cannot read fact files"
		return st
	}
	data, meta, err := p.ReadFact(file, limit)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		st.Missing = true
		return st
	case err != nil:
		st.Defect = "cannot be read: " + err.Error()
		return st
	}
	if d := p.defect(meta, int64(len(data)), limit); d != "" {
		st.Defect = d
		return st
	}
	doc, err := decodeDoc(data)
	if err != nil {
		st.Defect = err.Error()
		return st
	}
	st.Holds = p.predicatesHold(f.When, doc)
	return st
}

// defect checks the open file against what an owner tool writes: a plain file
// of the person's own, that no one else can change, of a sensible size, behind
// directories that are sound. The owner and the mode do not separate the agent
// from the person, who run as one user: the guard rules for the file and its
// directories do, and these checks refuse what another user or a link could
// have put there.
func (p *Probes) defect(m FileMeta, read, limit int64) string {
	switch {
	case m.ParentDefect != "":
		return m.ParentDefect
	case !m.Regular:
		return "is not a regular file (a link is refused)"
	case m.Owner < 0 || m.Owner != p.Geteuid():
		return "is not owned by the user the guard runs as"
	case m.Perm&0o022 != 0:
		return "is writable by its group or by others"
	case m.Size > limit || read > limit:
		return fmt.Sprintf("is larger than %d bytes", limit)
	}
	return ""
}

func (p *Probes) predicatesHold(when []string, doc map[string]any) bool {
	now := 0.0
	if p.Now != nil {
		if t := p.Now(); !t.IsZero() {
			now = float64(t.UnixNano()) / 1e9
		}
	}
	for _, w := range when {
		pred, err := ParsePredicate(w)
		if err != nil || !pred.Holds(doc, now) {
			return false
		}
	}
	return true
}

// decodeDoc reads exactly one JSON object.
func decodeDoc(data []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil || doc == nil {
		return nil, errors.New("is not a JSON object")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("has data after the JSON object")
	}
	return doc, nil
}

// fileFact answers the probe of a declared fact.
func (p *Probes) fileFact(f FileFact, req Request, s Settings) Value {
	if req.Subagent && !f.ForSubagents {
		return Value{Known: true, Text: "main session only"}
	}
	st := p.Status(f, req, s)
	switch {
	case st.Defect != "":
		return Value{}
	case st.Missing:
		return Value{Known: true, Text: "no file"}
	}
	return Value{Known: true, Bool: st.Holds}
}

// FindFileFact returns the declaration of a name.
func (s Settings) FindFileFact(name string) (FileFact, bool) {
	for _, f := range s.FileFacts {
		if f.Name == name {
			return f, true
		}
	}
	return FileFact{}, false
}

// ValidateFileFacts checks the file facts of the settings and their bounds.
func (s Settings) ValidateFileFacts() error {
	if s.MaxFileFacts <= 0 || s.FileFactMaxBytes <= 0 {
		return errors.New("ctxfacts: max_file_facts and file_fact_max_bytes must be positive")
	}
	if len(s.FileFacts) > s.MaxFileFacts {
		return fmt.Errorf("ctxfacts: more than %d file facts", s.MaxFileFacts)
	}
	seen := map[string]struct{}{}
	for _, f := range s.FileFacts {
		if err := f.Validate(); err != nil {
			return fmt.Errorf("ctxfacts: %w", err)
		}
		if _, dup := seen[f.Name]; dup {
			return fmt.Errorf("ctxfacts: file fact %s is declared twice", f.Name)
		}
		seen[f.Name] = struct{}{}
	}
	return nil
}
