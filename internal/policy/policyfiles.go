package policy

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/ctxfacts"
	"github.com/lukassto/zaslon/internal/slashpath"
)

// Authority says how far a policy file is trusted.
type Authority string

// Authorities, from the strongest to the weakest.
const (
	// AuthorityUser is the user's own policy and the files of the user policy
	// directories. They need no pin: only the user can write them.
	AuthorityUser Authority = "user"
	// AuthorityTree is a policy file in a directory that the config marks as a
	// trusted tree. It has the rights of a user file and still needs a pin.
	AuthorityTree Authority = "trusted-tree"
	// AuthorityProject is any other policy file of a project or of a directory
	// above it. It needs a pin and may only ask or deny.
	AuthorityProject Authority = "project"
)

// userRights reports whether the file may add allows and relax verdicts.
func (a Authority) userRights() bool { return a != AuthorityProject }

// needsPin reports whether a person has to pin the file before it counts.
func (a Authority) needsPin() bool { return a != AuthorityUser }

func (a Authority) prefix() string {
	if a.userRights() {
		return userPrefix
	}
	return projectPrefix
}

// Lookup says where the engine finds policy files besides [Options.UserPolicy].
type Lookup struct {
	// Dirs are directories whose *.yml files are user policy files. They load in
	// the order of the list and, inside one directory, in name order.
	Dirs []string
	// ProjectDir is where the lookup of the project policy starts, and
	// ProjectRel the path of the policy file below each directory.
	ProjectDir, ProjectRel string
	// Ceiling is the highest directory the lookup climbs to, itself included.
	// Empty means the lookup stays in ProjectDir. A ProjectDir that is not below
	// the ceiling gets no ancestors either.
	Ceiling string
	// TrustedTrees are directories whose policy file has [AuthorityTree].
	TrustedTrees []string
}

// FileInfo is what the engine found out about one policy file, for
// `zaslon doctor`. A file that does not exist is not listed.
type FileInfo struct {
	Path      string
	Authority Authority
	// Hash is the SHA-256 of the content, empty when it could not be read.
	Hash string
	// NeedsPin and Pinned say whether the authority asks for a pin and whether
	// the file has one that matches.
	NeedsPin, Pinned bool
	// Loaded is true when the rules of the file are part of the engine.
	Loaded bool
	// Rules counts the rules the file brought in.
	Rules int
	// Problem says why the file was not loaded, or what was left out.
	Problem string
}

// PolicyFiles lists the policy files the engine looked at, in load order.
func (e *Engine) PolicyFiles() []FileInfo { return slices.Clone(e.files) }

// InspectPolicyFiles loads the policy files like [New] does, but a file that
// fails is reported and the others still load, so `zaslon doctor` can show
// every file. The built-in rules must build, or it returns the error.
func InspectPolicyFiles(opts Options) ([]FileInfo, error) {
	opts.tolerant = true
	b, err := newBaseEngine(opts)
	if err != nil {
		return nil, err
	}
	if err := b.engine.loadRules(b.opts.Registry, b.deps, b.opts); err != nil {
		return nil, err
	}
	return b.engine.PolicyFiles(), nil
}

// FileFactStatus is what reading one file fact found, see [ctxfacts.FileFactStatus].
type FileFactStatus = ctxfacts.FileFactStatus

// FactInspector is the part of a context provider that reads a file fact and
// reports what it found. [ctxfacts.Probes] implements it.
type FactInspector interface {
	Status(f ctxfacts.FileFact, req ctxfacts.Request, s ctxfacts.Settings) ctxfacts.FileFactStatus
}

// InspectFileFacts loads the policy files like [InspectPolicyFiles] and reads
// every declared file fact as the main session of a project would see it, so
// `zaslon doctor` can say which file is missing, which one cannot be trusted
// and which fact holds. A provider that cannot inspect gives no statuses.
func InspectFileFacts(opts Options, home, project string) ([]FileFactStatus, error) {
	opts.tolerant = true
	b, err := newBaseEngine(opts)
	if err != nil {
		return nil, err
	}
	if err := b.engine.loadRules(b.opts.Registry, b.deps, b.opts); err != nil {
		return nil, err
	}
	insp, ok := opts.Context.(FactInspector)
	if !ok {
		return nil, nil
	}
	s := b.engine.cfg.Context
	req := ctxfacts.Request{Home: home, Dir: project, Project: project}
	out := make([]FileFactStatus, 0, len(s.FileFacts))
	for _, f := range s.FileFacts {
		out = append(out, insp.Status(f, req, s))
	}
	return out, nil
}

// policySource is a policy file the lookup found, with the authority its place
// gives it. A problem found on the way, such as a link that leads out of its
// directory, is carried here and handled like a load error of the file.
type policySource struct {
	path    string
	auth    Authority
	problem string
	// nearest marks the project policy of the project directory itself.
	nearest bool
}

// sources lists the files to load in order: the user policy, the user
// directories, then the project policy files from the nearest directory to the
// farthest. A listing problem comes back as a policySource with a problem.
func (e *Engine) sources(opts Options) []policySource {
	var out []policySource
	if opts.UserPolicy != "" {
		out = append(out, policySource{path: opts.UserPolicy, auth: AuthorityUser})
	}
	for _, dir := range opts.Lookup.Dirs {
		out = append(out, e.dirSources(dir)...)
	}
	out = append(out, e.projectSources(opts)...)
	if len(out) > e.cfg.Limits.MaxPolicyFiles {
		return []policySource{{path: "policy files", auth: AuthorityUser, problem: fmt.Sprintf("more than %d policy files", e.cfg.Limits.MaxPolicyFiles)}}
	}
	return out
}

// dirSources lists the *.yml files of a user policy directory in name order.
// Names that start with a dot are skipped: they are editor and sync leftovers.
func (e *Engine) dirSources(dir string) []policySource {
	if !filepath.IsAbs(dir) {
		return []policySource{{path: dir, auth: AuthorityUser, problem: "a policy directory must be an absolute path"}}
	}
	names, err := e.fs.ReadDir(dir)
	if err != nil {
		return []policySource{{path: dir, auth: AuthorityUser, problem: fmt.Sprintf("read directory: %v", err)}}
	}
	slices.Sort(names)
	var out []policySource
	for _, n := range names {
		if strings.HasSuffix(n, ".yml") && !strings.HasPrefix(n, ".") {
			out = append(out, policySource{path: filepath.Join(dir, n), auth: AuthorityUser})
		}
	}
	return out
}

// projectSources finds the project policy of the project directory and, up
// to the ceiling, of the directories above it. Directories are compared by
// their real names, so a link cannot make a directory look like it is below the
// ceiling or inside a trusted tree.
func (e *Engine) projectSources(opts Options) []policySource {
	lk := opts.Lookup
	if lk.ProjectDir == "" {
		if opts.ProjectPolicy == "" {
			return nil
		}
		return []policySource{{path: opts.ProjectPolicy, auth: AuthorityProject, nearest: true}}
	}
	trees := e.realAll(lk.TrustedTrees)
	dirs := []string{lk.ProjectDir}
	if lk.Ceiling != "" && staysBelow(lk.ProjectRel) {
		dirs = append(dirs, e.ancestors(lk)...)
	}
	var out []policySource
	for i, dir := range dirs {
		c := policySource{path: filepath.Join(dir, lk.ProjectRel), auth: AuthorityProject, nearest: i == 0}
		if slices.Contains(trees, e.real(dir)) {
			c.auth = AuthorityTree
		}
		if i > 0 && !e.stays(c.path, dir) {
			c.problem = "the file is a link that leads out of its directory"
		}
		if i > 0 && c.problem == "" && !e.exists(c.path) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// staysBelow reports whether a policy file path lies below the directory it is
// joined to, so that no directory of the climb can reach above the ceiling.
func staysBelow(rel string) bool {
	c := filepath.Clean(rel)
	return c != "." && c != ".." && !strings.HasPrefix(c, ".."+string(filepath.Separator)) && !filepath.IsAbs(c)
}

// ancestors returns the directories above the project directory up to and
// including the ceiling, nearest first, by their real names. Windows paths get
// none: their links are not resolved, so the walk could not be trusted.
func (e *Engine) ancestors(lk Lookup) []string {
	if slashpath.IsWindows(lk.ProjectDir) || slashpath.IsWindows(lk.Ceiling) {
		return nil
	}
	start, ceiling := e.real(lk.ProjectDir), e.real(lk.Ceiling)
	if !slashpath.Inside(start, ceiling) {
		return nil
	}
	var out []string
	for dir := start; dir != ceiling; {
		dir = path.Dir(dir)
		out = append(out, dir)
	}
	return out
}

// real returns the real name of a directory, or the cleaned name when it cannot
// be resolved.
func (e *Engine) real(dir string) string {
	if r, err := e.fs.EvalSymlinks(dir); err == nil {
		return filepath.ToSlash(r)
	}
	return filepath.ToSlash(filepath.Clean(dir))
}

func (e *Engine) realAll(dirs []string) []string {
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = e.real(d)
	}
	return out
}

// exists reports whether a policy file may be there: only a clear "not found"
// says no, any other answer lets the loader read the file and report.
func (e *Engine) exists(file string) bool {
	_, err := e.fs.EvalSymlinks(file)
	return !errors.Is(err, fs.ErrNotExist)
}

// stays reports whether the file, with links resolved, lies inside dir. A file
// that cannot be resolved stays: the loader reads it next and reports.
func (e *Engine) stays(file, dir string) bool {
	r, err := e.fs.EvalSymlinks(file)
	if err != nil {
		return true
	}
	return slashpath.Inside(filepath.ToSlash(r), filepath.ToSlash(dir))
}
