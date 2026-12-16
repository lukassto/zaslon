package bashread

import (
	"os"
	"path/filepath"
	"strings"
)

const maxLinkDepth = 40

// Realpath resolves symbolic links and ".." like os.path.realpath does: a path
// that does not exist keeps its remaining components as they are.
func Realpath(path string) string {
	return resolve(path, 0)
}

func resolve(path string, depth int) string {
	if depth > maxLinkDepth {
		return filepath.Clean(path)
	}
	cur := string(filepath.Separator)
	for _, comp := range strings.Split(path, string(filepath.Separator)) {
		switch comp {
		case "", ".":
			continue
		case "..":
			cur = filepath.Dir(cur)
			continue
		}
		next := filepath.Join(cur, comp)
		info, err := os.Lstat(next)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			cur = next
			continue
		}
		target, err := os.Readlink(next)
		if err != nil {
			cur = next
			continue
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(cur, target)
		}
		cur = resolve(target, depth+1)
	}
	return cur
}

// Inside says whether path is root or below it.
func Inside(path, root string) bool {
	return path == root || strings.HasPrefix(path, strings.TrimRight(root, "/")+"/")
}

// PathShape is the shape for file tools: the resolved parent directory, which
// must lie inside the project.
func PathShape(raw any, cwd, root string) ShapeResult {
	p, ok := raw.(string)
	if !ok || p == "" || strings.ContainsRune(p, 0) || root == "" {
		return refused(RefusePath)
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	resolved := Realpath(filepath.Dir(p))
	if !Inside(resolved, Realpath(root)) {
		return refused(RefusePath)
	}
	return ShapeResult{Shape: resolved}
}

// Request is what the shape of a request depends on.
type Request struct {
	Tool      string
	Input     map[string]any
	Cwd, Root string
	MCPServer string
}

// Compute returns the window shape for a request, or why none is offered.
func (r ShapeRules) Compute(req Request) ShapeResult {
	if req.Root == "" {
		return refused(RefuseNoProj)
	}
	if req.Tool == r.BashTool {
		command, ok := req.Input["command"].(string)
		if !ok {
			return refused(RefuseParse)
		}
		return r.BashShape(command)
	}
	if field, ok := r.PathTools[req.Tool]; ok {
		return PathShape(req.Input[field], req.Cwd, req.Root)
	}
	if strings.HasPrefix(req.Tool, r.MCPPrefix) {
		server := req.MCPServer
		if server == "" {
			server, _, _ = strings.Cut(strings.TrimPrefix(req.Tool, r.MCPPrefix), "__")
		}
		return ShapeResult{Shape: server + ":" + req.Tool}
	}
	return refused(RefuseTool)
}
