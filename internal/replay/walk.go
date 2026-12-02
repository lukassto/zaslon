package replay

import (
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

// source is one transcript file and the format that reads it.
type source struct {
	path   string
	format Format
}

// discover lists the transcript files to replay, oldest directory order as
// the file system returns it (sorted by name). A file older than since is
// skipped by its modification time, which is cheap and never drops a file
// that still holds a newer call.
func discover(o Options) ([]source, error) {
	var out []source
	for _, r := range o.roots() {
		files, err := o.walk(r.path)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			out = append(out, source{path: f, format: o.formatFor(f, r.format)})
		}
	}
	return out, nil
}

type root struct {
	path   string
	format *Format // nil means choose per file
}

func (o Options) roots() []root {
	if o.Path != "" {
		return []root{{path: o.Path, format: o.named()}}
	}
	var out []root
	for _, f := range o.Formats {
		if o.Agent == "auto" || o.Agent == f.Name {
			path := filepath.Join(o.Home, f.Root)
			if p := o.RootOverrides[f.Name]; p != "" {
				path = p
			}
			out = append(out, root{path: path, format: &f})
		}
	}
	return out
}

// named returns the format of an explicit --agent, or nil for auto.
func (o Options) named() *Format {
	for _, f := range o.Formats {
		if f.Name == o.Agent {
			return &f
		}
	}
	return nil
}

// formatFor picks the format of one file: the root's, else the first format
// whose Match accepts the file name. Formats are ordered so that the
// catch-all comes last.
func (o Options) formatFor(path string, fixed *Format) Format {
	if fixed != nil {
		return *fixed
	}
	base := filepath.Base(path)
	for _, f := range o.Formats {
		if f.Match(base) {
			return f
		}
	}
	return o.Formats[len(o.Formats)-1]
}

// walk returns the transcript files below path, or path itself when it is a
// file. Symbolic links are not followed, so a link cannot lead a read-only
// tool out of the tree or into a loop. A missing default root is not an error.
func (o Options) walk(path string) ([]string, error) {
	info, err := o.FS.Stat(path)
	if err != nil {
		if o.Path == "" {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return []string{path}, nil
	}
	var out []string
	err = o.descend(path, &out)
	return out, err
}

func (o Options) descend(dir string, out *[]string) error {
	entries, err := o.FS.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		switch {
		case e.Type()&fs.ModeSymlink != 0:
		case e.IsDir():
			if err := o.descend(p, out); err != nil {
				return err
			}
		case strings.HasSuffix(e.Name(), o.Config.FileSuffix) && o.fresh(e):
			*out = append(*out, p)
		}
	}
	return nil
}

func (o Options) fresh(e fs.DirEntry) bool {
	if o.Since.IsZero() {
		return true
	}
	info, err := e.Info()
	return err != nil || !info.ModTime().Before(o.Since.Add(-time.Minute))
}
