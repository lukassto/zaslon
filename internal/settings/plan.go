package settings

import (
	"bytes"
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"time"
)

// ErrReadOnly is returned for a settings file that the owner cannot write.
// The installer never changes file modes to get around that.
var ErrReadOnly = errors.New("the settings file is read-only")

// Manager plans and applies changes to settings files. All access to the
// disk and to the clock goes through it, so it runs against a fake in tests.
type Manager struct {
	Config Config
	FS     FileSystem
	// Clock names backups. It defaults to the time given to Plan.Apply.
	Clock Clock
	// GOOS is the platform the binary runs on. The empty value is treated like
	// a platform with mode bits and the shell hook form.
	GOOS string
}

// NewManager builds a Manager with the embedded configuration.
func NewManager(fsys FileSystem, clock Clock) (*Manager, error) {
	cfg, err := Defaults()
	if err != nil {
		return nil, err
	}
	return &Manager{Config: cfg, FS: fsys, Clock: clock}, nil
}

// Plan is a prepared change to one settings file. Nothing is written until
// Apply is called, so the caller can show Diff first.
type Plan struct {
	// Path is the file the user named.
	Path string
	// Target is the file that is really written. It differs from Path when
	// Path is a symlink: the link stays and its target changes.
	Target string
	// Exists is false when the file will be created.
	Exists bool
	Mode   fs.FileMode
	Before []byte
	After  []byte
	// Changed is false when the file is already as wanted (Install ran
	// before, or Uninstall has nothing to remove).
	Changed bool
	// Diff is the unified diff from Before to After.
	Diff string
	// Notes are things the user should know about this scope.
	Notes []string

	m       *Manager
	dirMode fs.FileMode
}

// PlanInstall prepares the registration of the Zaslon hooks in the settings
// file at path. scope selects the notes and the file modes for a file that
// has to be created, it does not change the edit.
func (m *Manager) PlanInstall(path string, scope Scope, opts Options) (*Plan, error) {
	p, err := m.openPlan(path)
	if err != nil {
		return nil, err
	}
	if scope == ScopeManaged {
		p.Mode, p.dirMode = fs.FileMode(m.Config.Modes.ManagedFile), fs.FileMode(m.Config.Modes.ManagedDir)
	}
	p.After, err = m.Config.Install(p.Before, opts)
	if err != nil {
		return nil, m.Config.errorf("err.plan", err, "path", Printable(path))
	}
	p.Notes = m.Config.scopeNotes(scope, opts, filepath.Dir(path))
	p.finish(m.Config.Diff.ContextLines)
	return p, nil
}

// PlanUninstall prepares the removal of all Zaslon hooks from path. A
// missing file is a plan with no change.
func (m *Manager) PlanUninstall(path string) (*Plan, error) {
	p, err := m.openPlan(path)
	if err != nil {
		return nil, err
	}
	if !p.Exists {
		p.After = p.Before
		p.finish(m.Config.Diff.ContextLines)
		return p, nil
	}
	p.After, err = m.Config.Uninstall(p.Before)
	if err != nil {
		return nil, m.Config.errorf("err.plan", err, "path", Printable(path))
	}
	p.finish(m.Config.Diff.ContextLines)
	return p, nil
}

func (c *Config) scopeNotes(scope Scope, opts Options, dir string) []string {
	var notes []string
	switch scope {
	case ScopeProject:
		notes = append(notes, c.Text("note.project_committed"), c.Text("note.project_agent_edit"))
	case ScopeLocal:
		notes = append(notes, c.Text("note.local_agent_edit"))
	case ScopeUser:
		notes = append(notes, c.Text("note.user_agent_edit"))
	case ScopeManaged:
		notes = append(notes, c.Text("note.managed_system"))
		if c.Files.ManagedDropinSupported {
			notes = append(notes, c.Text("note.managed_dropin", "dir", dir))
		}
	}
	if !opts.OnFailureBlock {
		notes = append(notes, c.Text("note.on_failure_missing", "version", c.Hook.MinOnFailureVersion))
	}
	return notes
}

func (p *Plan) finish(context int) {
	p.Changed = !bytes.Equal(p.Before, p.After)
	p.Diff = unifiedDiff(Printable(p.Path), Printable(p.Path), p.Before, p.After, context, p.m.Config.Diff.MaxCells)
}

// openPlan reads the file, resolving a symlink and checking it is writable.
func (m *Manager) openPlan(path string) (*Plan, error) {
	c := &m.Config
	p := &Plan{
		Path: path, Target: path, m: m,
		Mode: fs.FileMode(c.Modes.File), dirMode: fs.FileMode(c.Modes.Dir),
	}
	if resolved, err := m.FS.EvalSymlinks(path); err == nil {
		p.Target = resolved
	}
	info, err := m.FS.Stat(p.Target)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return p, nil
	case err != nil:
		return nil, c.errorf("err.reading", err, "path", Printable(path))
	case !info.Mode().IsRegular():
		return nil, c.errorf("err.not_regular", nil, "path", Printable(path))
	case info.Mode().Perm()&0o200 == 0:
		return nil, c.errorf("err.read_only", ErrReadOnly, "path", Printable(path), "mode", info.Mode().Perm().String())
	}
	data, err := m.FS.ReadFile(p.Target)
	if err != nil {
		return nil, c.errorf("err.reading", err, "path", Printable(path))
	}
	p.Exists, p.Mode, p.Before = true, info.Mode().Perm(), data
	return p, nil
}

// Apply writes the planned change. It first checks that the file is still
// what the plan was based on, copies it to a timestamped backup next to it,
// then replaces it atomically with the original mode. It returns the backup
// path, empty if the file did not exist before. Apply of an unchanged plan
// does nothing.
func (p *Plan) Apply(now time.Time) (backup string, err error) {
	if !p.Changed {
		return "", nil
	}
	c := &p.m.Config
	if p.Exists {
		backup, err = p.backupExisting(now)
	} else {
		dir := filepath.Dir(p.Target)
		if merr := p.m.FS.MkdirAll(dir, p.dirMode); merr != nil {
			err = c.errorf("err.creating_dir", merr, "path", Printable(dir))
		}
	}
	if err != nil {
		return "", err
	}
	if err := p.m.FS.WriteFile(p.Target, p.After, p.Mode); err != nil {
		return backup, c.errorf("err.write", err, "path", Printable(p.Path))
	}
	return backup, nil
}

// Commit is Apply with the time of the manager's clock.
func (p *Plan) Commit() (backup string, err error) {
	if p.m.Clock == nil {
		return p.Apply(time.Time{})
	}
	return p.Apply(p.m.Clock())
}

// backupExisting checks that the file is unchanged since the plan and copies
// it to a backup.
func (p *Plan) backupExisting(now time.Time) (string, error) {
	c := &p.m.Config
	current, err := p.m.FS.ReadFile(p.Target)
	if err != nil {
		return "", c.errorf("err.rereading", err, "path", Printable(p.Path))
	}
	if !bytes.Equal(current, p.Before) {
		return "", c.errorf("err.changed", nil, "path", Printable(p.Path))
	}
	return p.m.writeBackup(p.Target, current, p.Mode, now)
}

// writeBackup copies data to <target>.zaslon-backup-<UTC time>, never
// overwriting an earlier backup.
func (m *Manager) writeBackup(target string, data []byte, perm fs.FileMode, now time.Time) (string, error) {
	c := &m.Config
	base := target + c.Files.BackupInfix + now.UTC().Format(c.Files.BackupTimeLayout)
	name := base
	for i := 1; ; i++ {
		err := m.FS.WriteFileExcl(name, data, perm)
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", c.errorf("err.backup_write", err, "path", Printable(name))
		}
		if i > c.Files.BackupAttempts {
			return "", c.errorf("err.backup_create", err, "path", Printable(name))
		}
		name = base + "-" + strconv.Itoa(i)
	}
}
