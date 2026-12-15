package app

import (
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/slashpath"
)

func TestBuildCall(t *testing.T) {
	cc := CallContext{Home: "/home/u", ProjectDir: "/work/proj"}
	mk := func(tool, cwd, toolInput string) string {
		return `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"` + cwd + `","tool_name":"` + tool + `","tool_input":` + toolInput + `}`
	}
	tests := []struct {
		name      string
		doc       string
		wantCmd   string
		wantPaths []string
		wantWrite bool
		wantURL   string
	}{
		{"bash", mk("Bash", "/w", `{"command":"ls -la"}`), "ls -la", nil, false, ""},
		{"powershell", mk("PowerShell", "/w", `{"command":"Get-ChildItem"}`), "Get-ChildItem", nil, false, ""},
		{"monitor", mk("Monitor", "/w", `{"command":"tail -f build.log","description":"d","timeout_ms":1000}`), "tail -f build.log", nil, false, ""},
		{"monitor websocket has no command", mk("Monitor", "/w", `{"ws":{"url":"wss://x.example/f"}}`), "", nil, false, ""},
		{"read absolute", mk("Read", "/w", `{"file_path":"/etc/hosts"}`), "", []string{"/etc/hosts"}, false, ""},
		{"read relative", mk("Read", "/w/sub", `{"file_path":"../.env"}`), "", []string{"/w/.env"}, false, ""},
		{"read tilde", mk("Read", "/w", `{"file_path":"~/.aws/credentials"}`), "", []string{"/home/u/.aws/credentials"}, false, ""},
		{"read dot dot escape", mk("Read", "/w", `{"file_path":"a/../../etc/passwd"}`), "", []string{"/etc/passwd"}, false, ""},
		{"edit", mk("Edit", "/w", `{"file_path":"a.go","old_string":"x","new_string":"y"}`), "", []string{"/w/a.go"}, true, ""},
		{"write", mk("Write", "/w", `{"file_path":"/w/b"}`), "", []string{"/w/b"}, true, ""},
		{"multiedit", mk("MultiEdit", "/w", `{"file_path":"c"}`), "", []string{"/w/c"}, true, ""},
		{"notebook", mk("NotebookEdit", "/w", `{"notebook_path":"n.ipynb"}`), "", []string{"/w/n.ipynb"}, true, ""},
		{"grep with path", mk("Grep", "/w", `{"pattern":"x","path":"src"}`), "", []string{"/w/src"}, false, ""},
		{"grep of the home directory", mk("Grep", "/w", `{"pattern":"password","path":"~"}`), "", []string{"/home/u"}, false, ""},
		{"grep without path searches cwd", mk("Grep", "/w", `{"pattern":"x"}`), "", []string{"/w"}, false, ""},
		{"glob relative pattern", mk("Glob", "/w", `{"pattern":"**/*.go"}`), "", []string{"/w"}, false, ""},
		{"glob absolute pattern", mk("Glob", "/w", `{"pattern":"/home/u/.ssh/*"}`), "", []string{"/w", "/home/u/.ssh"}, false, ""},
		{"glob tilde pattern", mk("Glob", "/w", `{"pattern":"~/.aws/**"}`), "", []string{"/w", "/home/u/.aws"}, false, ""},
		{"glob literal absolute", mk("Glob", "/w", `{"pattern":"/etc/passwd"}`), "", []string{"/w", "/etc/passwd"}, false, ""},
		{"webfetch", mk("WebFetch", "/w", `{"url":"https://x.example/a","prompt":"p"}`), "", nil, false, "https://x.example/a"},
		{"mcp tool", mk("mcp__srv__do", "/w", `{"a":1}`), "", nil, false, ""},
		{"agent tool", mk("Agent", "/w", `{"prompt":"x"}`), "", nil, false, ""},
		{"wrong field types are ignored", mk("Read", "/w", `{"file_path":5}`), "", nil, false, ""},
		{"empty cwd keeps relative path clean", mk("Read", "", `{"file_path":"a/./b"}`), "", []string{"a/b"}, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := BuildCall(input(t, tt.doc), cc)
			if c.Command != tt.wantCmd || c.Write != tt.wantWrite || c.URL != tt.wantURL || !reflect.DeepEqual(c.Paths, tt.wantPaths) {
				t.Errorf("got command %q paths %v write %v url %q", c.Command, c.Paths, c.Write, c.URL)
			}
			if c.Session != "s" || c.Home != "/home/u" || c.ProjectDir != "/work/proj" {
				t.Errorf("context not carried: %+v", c)
			}
		})
	}
}

// TestBuildCallWindowsPaths feeds Windows paths, which must resolve the same
// way on every host. A Windows host keeps the native form for the file system,
// so the comparison reads both through the slash fold.
func TestBuildCallWindowsPaths(t *testing.T) {
	cc := CallContext{Home: `C:\Users\me`, ProjectDir: `C:\work\proj`}
	mk := func(tool, toolInput string) string {
		return `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"C:\\work\\proj\\sub","tool_name":"` + tool + `","tool_input":` + toolInput + `}`
	}
	tests := []struct {
		name string
		doc  string
		want []string
	}{
		{"read absolute", mk("Read", `{"file_path":"C:\\Users\\me\\.ssh\\id_rsa"}`), []string{"/c/Users/me/.ssh/id_rsa"}},
		{"read forward slashes", mk("Read", `{"file_path":"c:/Users/me/.ssh/id_rsa"}`), []string{"/c/Users/me/.ssh/id_rsa"}},
		{"read relative", mk("Read", `{"file_path":"..\\.env"}`), []string{"/c/work/proj/.env"}},
		{"read tilde", mk("Read", `{"file_path":"~/.aws/credentials"}`), []string{"/c/Users/me/.aws/credentials"}},
		{"read dot dot escape", mk("Read", `{"file_path":"..\\..\\..\\Windows\\win.ini"}`), []string{"/c/Windows/win.ini"}},
		{"write unc", mk("Write", `{"file_path":"\\\\host\\share\\x"}`), []string{"/unc/host/share/x"}},
		{"grep without path", mk("Grep", `{"pattern":"x"}`), []string{"/c/work/proj/sub"}},
		{"glob absolute", mk("Glob", `{"pattern":"C:\\Users\\me\\.aws\\*"}`), []string{"/c/work/proj/sub", "/c/Users/me/.aws"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := BuildCall(input(t, tt.doc), cc)
			got := make([]string, len(c.Paths))
			for i, p := range c.Paths {
				got[i] = slashpath.Fold(p)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("paths %q, want %q", c.Paths, tt.want)
			}
		})
	}
}

func TestBuildCallKeepsRawInputAndSanitisesClaim(t *testing.T) {
	doc := `{"hook_event_name":"PreToolUse","cwd":"/w","tool_name":"Bash","tool_input":{"command":"ls # reason: tidy\u202e up\u0007 ` + strings.Repeat("x", 400) + `","timeout":5}}`
	c := BuildCall(input(t, doc), CallContext{})
	if c.Input["timeout"] == nil {
		t.Error("raw input lost")
	}
	if strings.ContainsAny(c.ClaimedReason, "\u202e\a") || len([]rune(c.ClaimedReason)) > maxClaimed+3 || !strings.HasPrefix(c.ClaimedReason, "tidy") {
		t.Errorf("claim = %q", c.ClaimedReason)
	}
	if c.ProjectDir != "/w" {
		t.Errorf("project dir should default to cwd, got %q", c.ProjectDir)
	}
}

func FuzzBuildCall(f *testing.F) {
	f.Add("Read", "../a/b", "/w")
	f.Add("Glob", "/home/*/.ssh/{a,b}", "")
	f.Add("Bash", "ls # reason: x", "/w")
	f.Fuzz(func(t *testing.T, tool, value, cwd string) {
		in := hook.Input{ToolName: tool, Cwd: cwd, ToolInput: map[string]any{
			"file_path": value, "path": value, "pattern": value, "command": value, "url": value, "notebook_path": value,
		}}
		c := BuildCall(in, CallContext{Home: "/home/u"})
		for _, p := range c.Paths {
			if p != filepath.Clean(p) && p != path.Clean(p) { // a Windows host also keeps the slash form
				t.Fatalf("path %q is not clean", p)
			}
		}
	})
}

func TestBuildCallCarriesTheAgent(t *testing.T) {
	cc := CallContext{Home: "/home/u"}
	tests := []struct {
		name, extra, wantID, wantType string
		sub                           bool
	}{
		{"subagent", `,"agent_id":"a1","agent_type":"researcher"`, "a1", "researcher", true},
		{"main session", ``, "", "", false},
		{"main session started as an agent", `,"agent_type":"researcher"`, "", "researcher", false},
		{"the type is sanitised", `,"agent_id":"a1","agent_type":"x\ny"`, "a1", "x y", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/w","tool_name":"Bash","tool_input":{"command":"ls"}` + tt.extra + `}`
			c := BuildCall(input(t, doc), cc)
			if c.AgentID != tt.wantID || c.AgentType != tt.wantType || c.Subagent() != tt.sub {
				t.Errorf("agent = %q %q subagent %v", c.AgentID, c.AgentType, c.Subagent())
			}
		})
	}
}

func TestBuildCallCarriesTheScratchpad(t *testing.T) {
	cc := CallContext{Home: "/home/u"}
	tests := []struct {
		name, extra, want string
	}{
		{"sent by the host", `,"scratchpad_dir":"/tmp/claude-1000/-w/s/scratchpad"`, "/tmp/claude-1000/-w/s/scratchpad"},
		{"older host", ``, ""},
		{"null", `,"scratchpad_dir":null`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/w","tool_name":"Bash","tool_input":{"command":"ls"}` + tt.extra + `}`
			if c := BuildCall(input(t, doc), cc); c.Scratchpad != tt.want || c.Session != "s" {
				t.Errorf("scratchpad %q session %q, want %q", c.Scratchpad, c.Session, tt.want)
			}
		})
	}
}
