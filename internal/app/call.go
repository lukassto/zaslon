package app

import (
	"path"
	"runtime"
	"strings"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/slashpath"
)

// maxClaimed bounds the claimed reason that is kept on a call.
const maxClaimed = 200

// maxAgentType bounds the agent type that is kept on a call.
const maxAgentType = 60

// Names of the host tools that rules and mappings need by name. The tools that
// run a shell line are listed in tools.yml, see CallContext.isShell.
const (
	toolBash      = "Bash"
	toolRead      = "Read"
	toolEdit      = "Edit"
	toolWrite     = "Write"
	toolMultiEdit = "MultiEdit"
	toolNotebook  = "NotebookEdit"
	toolGrep      = "Grep"
	toolGlob      = "Glob"
	toolWebFetch  = "WebFetch"
)

// CallContext is what BuildCall needs besides the hook input.
type CallContext struct {
	// Home is the user's home directory, used to expand a leading "~".
	Home string
	// ProjectDir is the project root, the working directory if empty.
	ProjectDir string
	// tools is the evaluator's tool catalog, nil for a context built outside it.
	tools *toolCatalog
}

// BuildCall maps the hook input to a policy call. Relative paths are resolved
// against the working directory of the call and cleaned, so the engine sees
// the file the host will touch. The claimed reason and the agent type are
// sanitised, because both come from outside and end up in messages. Input keeps
// the raw tool input for rules that need a field this mapping does not cover.
func BuildCall(in hook.Input, cc CallContext) policy.Call {
	call := policy.Call{
		Tool:          in.ToolName,
		Session:       in.SessionID,
		Scratchpad:    in.ScratchpadDir,
		Cwd:           in.Cwd,
		ProjectDir:    cc.ProjectDir,
		Home:          cc.Home,
		ClaimedReason: hook.Sanitize(hook.ClaimedReason(in), maxClaimed),
		Input:         in.ToolInput,
		AgentID:       in.AgentID,
		AgentType:     hook.Sanitize(in.AgentType, maxAgentType),
	}
	if call.ProjectDir == "" {
		call.ProjectDir = in.Cwd
	}
	fillTool(&call, in, cc)
	return call
}

// fileTool says which input field holds the path of a file tool and whether
// the tool writes it.
func fileTool(tool string) (field string, write, ok bool) {
	switch tool {
	case toolRead:
		return "file_path", false, true
	case toolEdit, toolWrite, toolMultiEdit:
		return "file_path", true, true
	case toolNotebook:
		return "notebook_path", true, true
	}
	return "", false, false
}

// fillTool sets the tool specific fields of a call.
func fillTool(call *policy.Call, in hook.Input, cc CallContext) {
	if field, write, ok := fileTool(in.ToolName); ok {
		call.Paths, call.Write = resolveAll(*call, str(in.ToolInput, field)), write
		return
	}
	if cc.isShell(in.ToolName) {
		call.Command = str(in.ToolInput, "command")
		return
	}
	switch in.ToolName {
	case toolGrep:
		call.Paths = searchRoot(*call)
	case toolGlob:
		call.Paths = append(searchRoot(*call), globPrefix(*call, str(in.ToolInput, "pattern"))...)
	case toolWebFetch:
		call.URL = str(in.ToolInput, "url")
	}
}

// str reads a string field, the empty string for anything else.
func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// resolve makes p absolute and clean, see [slashpath.Resolve]. A path of
// the form the host understands (a Windows path on a Windows host) is handed
// on in that native form, so later file system calls work; everywhere else a
// Windows path stays in the folded slash form every rule reads. An empty path
// stays empty.
func resolve(c policy.Call, p string) string {
	out, win := slashpath.Resolve(p, c.Cwd, c.Home)
	if win && runtime.GOOS == "windows" {
		return slashpath.Native(out)
	}
	return out
}

func resolveAll(c policy.Call, paths ...string) []string {
	var out []string
	for _, p := range paths {
		if r := resolve(c, p); r != "" {
			out = append(out, r)
		}
	}
	return out
}

// searchRoot is the directory a Grep or Glob searches: the given path, or the
// working directory when the tool is called without one.
func searchRoot(c policy.Call) []string {
	if p := resolve(c, str(c.Input, "path")); p != "" {
		return []string{p}
	}
	if c.Cwd != "" {
		return []string{resolve(c, c.Cwd)}
	}
	return nil
}

// globPrefix returns the literal directory of an absolute or home relative
// glob pattern, because a pattern such as "/home/u/.aws/*" reaches outside the
// search root. Relative patterns stay below the root and add nothing.
func globPrefix(c policy.Call, pattern string) []string {
	if !slashpath.Rooted(pattern) && pattern != "~" && !strings.HasPrefix(pattern, "~/") {
		return nil
	}
	dir := pattern
	if i := strings.IndexAny(pattern, "*?[{"); i >= 0 {
		lit := pattern[:i] + "x"
		if slashpath.IsWindows(pattern) {
			lit = strings.ReplaceAll(lit, `\`, "/")
		}
		dir = path.Dir(lit)
	}
	return resolveAll(c, dir)
}
