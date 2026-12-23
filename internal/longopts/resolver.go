package longopts

import (
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"
)

// Resolver expands abbreviated long options. It reads the index on first use
// and each table when its tool is first met, so a command line without a long
// option costs nothing. It is safe for concurrent use.
type Resolver struct {
	fsys fs.FS

	mu     sync.Mutex
	index  map[string]*toolEntry
	tables map[string]*table
	err    error
}

// New returns a Resolver that reads its data from fsys, which holds the
// files under the directory "data".
func New(fsys fs.FS) *Resolver {
	return &Resolver{fsys: fsys, tables: map[string]*table{}}
}

// NewDefault returns a Resolver on the embedded data.
func NewDefault() *Resolver { return New(dataFS) }

// Validate reads the index and every table, so a broken data set is found
// before it is used.
func (r *Resolver) Validate() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.loadIndexLocked(); err != nil {
		return err
	}
	for _, e := range r.index {
		if e.Table == "" {
			continue
		}
		t, err := r.tableLocked(e.Table)
		if err != nil {
			return err
		}
		if err := r.validateDirLocked(t); err != nil {
			return err
		}
	}
	return nil
}

// validateDirLocked reads every command file of the commands directory of t.
func (r *Resolver) validateDirLocked(t *table) error {
	if t.dir == "" {
		return nil
	}
	entries, err := fs.ReadDir(r.fsys, path.Join(dataDir, t.dir))
	if err != nil {
		return fmt.Errorf("read %s: %w", t.dir, err)
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".yml")
		if name == e.Name() || !commandPattern.MatchString(name) {
			return fmt.Errorf("%s/%s: not a command file", t.dir, e.Name())
		}
		doc, err := decodeStrict[commandDoc](r.fsys, path.Join(t.dir, e.Name()))
		if err != nil {
			return err
		}
		if _, err := sortedOptions(t.dir+" "+name, doc.Options); err != nil {
			return err
		}
	}
	return nil
}

// Tools lists the lower-case names of the tools that accept abbreviations.
func (r *Resolver) Tools() ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.loadIndexLocked(); err != nil {
		return nil, err
	}
	var out []string
	for n, e := range r.index {
		if e.Table != "" {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (r *Resolver) loadIndexLocked() error {
	if r.index != nil || r.err != nil {
		return r.err
	}
	r.index, r.err = loadIndex(r.fsys)
	return r.err
}

func (r *Resolver) tableLocked(name string) (*table, error) {
	if t, ok := r.tables[name]; ok {
		return t, nil
	}
	t, err := loadTable(r.fsys, name)
	if err != nil {
		return nil, err
	}
	r.tables[name] = t
	return t, nil
}

// commandOptions returns the options of one command of a table, reading its
// file on first use.
func (r *Resolver) commandOptions(t *table, cmd string) ([]string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return t.optionsOf(cmd, func(dir, name string) ([]string, error) {
		doc, err := decodeStrict[commandDoc](r.fsys, path.Join(dir, name+".yml"))
		if err != nil {
			return nil, err
		}
		return sortedOptions(dir+" "+name, doc.Options)
	})
}

// tableOf returns the table of a tool, or nil when the tool reads its options
// as written, is unknown or the data cannot be read.
func (r *Resolver) tableOf(tool string) *table {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.loadIndexLocked() != nil {
		return nil
	}
	e := r.index[strings.ToLower(tool)]
	if e == nil || e.Table == "" {
		return nil
	}
	t, err := r.tableLocked(e.Table)
	if err != nil {
		return nil
	}
	return t
}
