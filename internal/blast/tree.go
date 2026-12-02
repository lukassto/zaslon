package blast

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
)

// TreeResult counts the files below the targets of a command.
type TreeResult struct {
	Files int
	Bytes int64
	// AtLeast is true when the walk stopped at a cap, so the numbers are lower bounds.
	AtLeast bool
}

// special is the set of file types that are never counted: devices, pipes,
// sockets and anything irregular. Reading their size means nothing and
// touching them can block.
const special = fs.ModeDevice | fs.ModeCharDevice | fs.ModeNamedPipe | fs.ModeSocket | fs.ModeIrregular

type walkItem struct {
	path  string
	depth int
}

// Tree counts the files and bytes under targets. Symlinks are counted as
// entries and never followed. A directory is entered only when recursive is
// true, otherwise it is ErrNotApplicable. An error of any kind, including the
// deadline of ctx, means the caller drops the line.
func (m Measurer) Tree(ctx context.Context, targets []string, recursive bool) (TreeResult, error) {
	w := walker{m: m, ctx: ctx}
	for _, t := range targets {
		if err := w.target(t, recursive); err != nil {
			return TreeResult{}, err
		}
		if w.res.AtLeast {
			break
		}
	}
	return w.res, nil
}

type walker struct {
	m       Measurer
	ctx     context.Context
	res     TreeResult
	visited int
}

func (w *walker) target(path string, recursive bool) error {
	info, err := w.m.FS.Lstat(path)
	if err != nil {
		return fmt.Errorf("blast: %w", err)
	}
	if !info.IsDir() {
		w.count(info)
		return nil
	}
	if !recursive {
		return ErrNotApplicable
	}
	return w.descend(path)
}

func (w *walker) count(info fs.FileInfo) {
	if info.Mode()&special != 0 {
		return
	}
	w.res.Files++
	w.res.Bytes += info.Size()
}

// descend walks a directory tree depth first with an explicit stack, so a deep
// tree cannot grow the call stack.
func (w *walker) descend(root string) error {
	stack := []walkItem{{path: root}}
	for len(stack) > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		room := w.m.Limits.MaxEntries - w.visited
		entries, err := w.m.FS.ReadDirN(it.path, room+1)
		if err != nil {
			return fmt.Errorf("blast: %w", err)
		}
		for _, e := range entries {
			sub, enter, err := w.visit(it, e)
			if err != nil || w.visited > w.m.Limits.MaxEntries {
				return err
			}
			if enter {
				stack = append(stack, sub)
			}
		}
	}
	return nil
}

// visit counts one entry of the directory it. A subdirectory that is still
// within the depth cap is returned with enter true so the caller walks it.
func (w *walker) visit(it walkItem, e fs.DirEntry) (sub walkItem, enter bool, err error) {
	if err := w.ctx.Err(); err != nil {
		return walkItem{}, false, fmt.Errorf("blast: %w", err)
	}
	w.visited++
	switch {
	case w.visited > w.m.Limits.MaxEntries:
		w.res.AtLeast = true
	case !e.IsDir():
		err = w.entry(e)
	case it.depth+1 > w.m.Limits.MaxDepth:
		w.res.AtLeast = true
	default:
		return walkItem{path: join(it.path, e.Name()), depth: it.depth + 1}, true, nil
	}
	return walkItem{}, false, err
}

func (w *walker) entry(e fs.DirEntry) error {
	if e.Type()&special != 0 {
		return nil
	}
	info, err := e.Info()
	if errors.Is(err, fs.ErrNotExist) {
		return nil // removed while walking, nothing to count
	}
	if err != nil {
		return fmt.Errorf("blast: %w", err)
	}
	w.count(info)
	return nil
}

func join(dir, name string) string {
	if dir != "" && dir[len(dir)-1] == '/' {
		return dir + name
	}
	return dir + "/" + name
}
