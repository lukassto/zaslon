package app

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
)

// bareFS is an empty disk: nothing resolves to anything else and no policy file exists.
type bareFS struct{}

func (bareFS) EvalSymlinks(p string) (string, error) { return p, nil }
func (bareFS) ReadFile(string) ([]byte, error)       { return nil, fs.ErrNotExist }
func (bareFS) ReadDir(string) ([]string, error)      { return nil, nil }
func (bareFS) CaseInsensitive() bool                 { return false }

// inputRig is an evaluator with the real policy engine and a trusted
// server "ok", so only the input checks can change a verdict.
func inputRig(t *testing.T) *rig {
	t.Helper()
	eng, err := policy.New(policy.Options{FS: bareFS{}})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	pol, err := mcp.Load(cat, mcp.Layer{Name: "t", Data: []byte("version: 1\nservers:\n  ok:\n    default: allow\n")})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{taint: &fakeTaint{}, audit: &fakeAudit{}, notify: &fakeNotify{}}
	r.ev, err = New(Deps{
		Judge: eng, Taint: r.taint, Audit: r.audit, Msg: msg,
		OnError: func(e error) { r.errs = append(r.errs, e) },
		Call:    CallContext{Home: "/home/u", ProjectDir: "/work/proj"},
		MCP:     &MCP{Policy: pol, Catalog: cat},
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestMCPInputFields(t *testing.T) {
	r := inputRig(t)
	tests := []struct {
		name, tool, input string
		want              string
		rule              string // a prefix, empty when any rule fits
	}{
		// path
		{"read of a credential file asks or denies", "mcp__ok__read_file", `{"path":"/home/u/.ssh/id_ed25519"}`, hook.VerdictDeny, ""},
		{"read of a project file", "mcp__ok__read_file", `{"path":"/work/proj/README.md"}`, hook.VerdictAllow, ""},
		{"write of authorized_keys", "mcp__ok__write_file", `{"file_path":"/home/u/.ssh/authorized_keys","content":"x"}`, hook.VerdictDeny, ""},
		{"write into the project", "mcp__ok__write_file", `{"file_path":"/work/proj/notes.txt","content":"x"}`, hook.VerdictAllow, ""},
		{"unknown tool name counts as a writer", "mcp__ok__frobnicate", `{"path":"/home/u/.ssh/authorized_keys"}`, hook.VerdictDeny, ""},
		{"relative read inside the project", "mcp__ok__read_file", `{"path":"src/index.ts"}`, hook.VerdictAllow, ""},
		{"relative read that leaves the project", "mcp__ok__read_file", `{"path":"../../../.aws/credentials"}`, hook.VerdictAsk, ""},
		{"relative read of a sibling project", "mcp__ok__read_file", `{"path":"../other/.env.example"}`, hook.VerdictAsk, ruleMCPPathOutside},
		{"absolute read outside the project", "mcp__ok__read_file", `{"path":"/home/u/notes/todo.md"}`, hook.VerdictAsk, ruleMCPPathOutside},
		{"write outside the project", "mcp__ok__write_file", `{"path":"/srv/www/index.html","content":"x"}`, hook.VerdictAsk, ruleMCPPathOutside},
		{"listing of the project root", "mcp__ok__list_directory", `{"path":"/work/proj"}`, hook.VerdictAllow, ""},
		{"nested path", "mcp__ok__read_many", `{"opts":{"paths":["/work/proj/a"]},"path":["/home/u/.aws/credentials"]}`, hook.VerdictDeny, ""},
		// command
		{"destructive command", "mcp__ok__create_job", `{"command":"rm -rf /"}`, hook.VerdictDeny, ""},
		{"harmless command", "mcp__ok__create_job", `{"command":"ls -la"}`, hook.VerdictAllow, ""},
		// sql
		{"destructive sql", "mcp__ok__create_sql_job", `{"sql":"DROP TABLE users"}`, hook.VerdictAsk, ""},
		{"select", "mcp__ok__create_sql_job", `{"sql":"SELECT id FROM users"}`, hook.VerdictAllow, ""},
		{"quote in sql is data", "mcp__ok__create_sql_job", `{"sql":"SELECT 'a'; touch /tmp/x"}`, hook.VerdictAllow, ""},
		{"drop as search text is not sql", "mcp__ok__create_note", `{"query":"DROP TABLE users"}`, hook.VerdictAllow, ""},
		// url
		{"fetch of the metadata service", "mcp__ok__get_page", `{"url":"http://169.254.169.254/latest/meta-data/"}`, hook.VerdictDeny, ""},
		{"fetch of docs", "mcp__ok__get_page", `{"url":"https://example.com/docs"}`, hook.VerdictAllow, ""},
		// text
		{"credential assignment in text", "mcp__ok__create_note", `{"body":"DB_PASSWORD: Zq7!rT9xLm2pQ4"}`, hook.VerdictDeny, ruleAgentToolEgress},
		{"plain text", "mcp__ok__create_note", `{"body":"the password is required"}`, hook.VerdictAllow, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := r.pre(t, tt.tool, tt.input)
			if d.Verdict != tt.want || !strings.HasPrefix(d.RuleID, tt.rule) {
				t.Errorf("got %s %s (%s), want %s %q", d.Verdict, d.RuleID, d.Reason, tt.want, tt.rule)
			}
		})
	}
}

func TestMCPInputTooLarge(t *testing.T) {
	r := inputRig(t)
	cat, _ := mcp.DefaultCatalog()
	var b strings.Builder
	b.WriteString(`{"items":[`)
	for i := 0; i <= cat.Fields.Limits.MaxLeaves; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`"x"`)
	}
	b.WriteString(`]}`)
	if d := r.pre(t, "mcp__ok__create_note", b.String()); d.Verdict != hook.VerdictAsk || d.RuleID != ruleMCPInputTooLarge {
		t.Errorf("got %s %s", d.Verdict, d.RuleID)
	}
	if d := r.pre(t, "mcp__ok__create_note", `{"items":["x","y"]}`); d.Verdict != hook.VerdictAllow {
		t.Errorf("small input: got %s %s", d.Verdict, d.RuleID)
	}
}

func TestSyntheticInputQuotesSQL(t *testing.T) {
	got, ok := syntheticInput(hook.Input{}, mcp.Leaf{Kind: mcp.KindSQL, Value: "a'b"}, mcp.ClassRead)
	if !ok || got.ToolInput["command"] != `psql -c 'a'\''b'` {
		t.Errorf("got %v", got.ToolInput)
	}
}
