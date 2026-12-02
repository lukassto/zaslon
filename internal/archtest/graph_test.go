package archtest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const goListTimeout = 2 * time.Minute

// graph maps an import path to the packages it imports in non-test files.
// It holds our packages and every dependency, standard library included.
type graph map[string][]string

type listedPackage struct {
	ImportPath string
	Imports    []string
	Error      *struct{ Err string }
}

// repoRoot finds the directory with go.mod above the test's working directory.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod above the test directory")
		}
		dir = parent
	}
}

// loadGraph runs `go list -deps -json ./...` and returns the import graph of
// the whole module with all its dependencies. Test files are not included:
// the rules are about what ships.
func loadGraph(ctx context.Context, root string) (graph, error) {
	ctx, cancel := context.WithTimeout(ctx, goListTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "list", "-e", "-deps", "-json", "./...")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return decodeGraph(bytes.NewReader(out))
}

func decodeGraph(r io.Reader) (graph, error) {
	g := graph{}
	dec := json.NewDecoder(r)
	for {
		var p listedPackage
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return g, nil
		} else if err != nil {
			return nil, fmt.Errorf("decode go list output: %w", err)
		}
		if p.Error != nil {
			return nil, fmt.Errorf("package %s does not load: %s", p.ImportPath, strings.TrimSpace(p.Error.Err))
		}
		g[p.ImportPath] = p.Imports
	}
}

// groupOf maps an import path of this module to its group (internal/<name> or
// cmd). Everything else, such as the standard library, has no group.
func groupOf(module, importPath string) (string, bool) {
	rel, ok := strings.CutPrefix(importPath, module+"/")
	if !ok {
		return "", false
	}
	parts := strings.Split(rel, "/")
	switch {
	case parts[0] == "internal" && len(parts) >= 2:
		return "internal/" + parts[1], true
	case parts[0] == "cmd":
		return "cmd", true
	}
	return "", false
}

// ownPackages returns the packages of one of our groups, sorted.
func (g graph) ownPackages(module string) []string {
	var out []string
	for p := range g {
		if _, ok := groupOf(module, p); ok {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// findPath returns the shortest import chain from start to any package in
// targets, or nil. Packages for which blocked returns true are not entered,
// which lets a caller ask "can this reach the network without update?".
func (g graph) findPath(start string, targets map[string]bool, blocked func(string) bool) []string {
	prev := map[string]string{start: ""}
	queue := []string{start}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if targets[cur] {
			return chain(prev, cur)
		}
		for _, next := range g[cur] {
			if _, seen := prev[next]; seen || (blocked != nil && blocked(next)) {
				continue
			}
			prev[next] = cur
			queue = append(queue, next)
		}
	}
	return nil
}

func chain(prev map[string]string, end string) []string {
	var rev []string
	for p := end; p != ""; p = prev[p] {
		rev = append(rev, p)
	}
	out := make([]string, len(rev))
	for i, p := range rev {
		out[len(rev)-1-i] = p
	}
	return out
}
