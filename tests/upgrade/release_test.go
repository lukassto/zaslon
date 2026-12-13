package upgrade

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/mcp"
)

// release011 is the folder of a real 0.1.1 installation: the files its binary
// wrote and read, see the README there. The name is a release, not a format
// version, so TestEveryPastVersionHasAFixture keeps meaning v<N> = format N.
const release011 = "release-0.1.1"

func readRelease(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", release011, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// releaseWorld lays the files of the 0.1.1 installation out like newWorld does.
func releaseWorld(t *testing.T) *world {
	t.Helper()
	w := newWorldFrom(t, currentBinary(t), release011, readRelease(t, "config.yml"))
	w.write(filepath.Join(filepath.Dir(w.config), "mcp.yml"), readRelease(t, "mcp.yml"))
	return w
}

// preTool asks the hook about one call of any tool and returns its answer.
func (w *world) preTool(session, tool string, input any) answer {
	w.t.Helper()
	in, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "session_id": session, "cwd": "/work",
		"tool_name": tool, "tool_input": input,
	})
	if err != nil {
		w.t.Fatal(err)
	}
	out, _, _ := w.run(string(in), "hook", "pre")
	if strings.TrimSpace(out) == "" {
		return answer{"allow", ""}
	}
	var resp struct {
		Out struct {
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		w.t.Fatalf("hook output is not JSON: %q", out)
	}
	rule := ""
	if _, after, ok := strings.Cut(resp.Out.Reason, "["); ok {
		rule, _, _ = strings.Cut(after, "]")
	}
	return answer{resp.Out.Decision, rule}
}

type releaseCall struct {
	Session string         `json:"session"`
	Tool    string         `json:"tool"`
	Input   map[string]any `json:"input"`
	// Then is what 0.1.1 answered. Now is what this build answers: a
	// verdict that changed is a documented change of 0.2.0.
	Then, Now struct{ Verdict, Rule string }
}

func releaseCalls(t *testing.T) []releaseCall {
	t.Helper()
	var list []releaseCall
	if err := json.Unmarshal(readRelease(t, "expected.json"), &list); err != nil || len(list) == 0 {
		t.Fatalf("expected.json: %v", err)
	}
	return list
}

// The calls are the ones the 0.1.1 binary answered when the fixture was made.
// Where this build answers differently, the change is one the release notes
// name: MCP input fields are judged now, so a server that was allowed by name
// no longer carries a credential path, a destructive command or the cloud
// metadata address through an input field.
func TestRelease011VerdictsAndTheirDocumentedChanges(t *testing.T) {
	changed := 0
	for _, c := range releaseCalls(t) {
		w := releaseWorld(t) // a fresh state per call: no run depends on another
		got := w.preTool(sessionID(c.Session), c.Tool, c.Input)
		if got != (answer{c.Now.Verdict, c.Now.Rule}) {
			t.Errorf("%s %s %v: got %+v, expected %s %s (0.1.1 said %s %s)", c.Session, c.Tool, c.Input, got, c.Now.Verdict, c.Now.Rule, c.Then.Verdict, c.Then.Rule)
		}
		if c.Then != c.Now {
			changed++
			if !strings.HasPrefix(c.Tool, "mcp__") || c.Then.Verdict != "allow" {
				t.Errorf("%s %v: only an MCP call that 0.1.1 allowed may become stricter, got %v -> %v", c.Tool, c.Input, c.Then, c.Now)
			}
		}
	}
	if changed == 0 {
		t.Error("the fixture must contain calls whose verdict changed in 0.2.0")
	}
}

func TestRelease011DoctorReadsTheOldFiles(t *testing.T) {
	w := releaseWorld(t)
	out, _, _ := w.run("", "doctor")
	for _, want := range []string{"Configuration loads", "Policy loads", "MCP policy files load: the MCP policy files", "MCP trust records: the trust file loads. 0 record(s)"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor output lacks %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"does not load", "is broken"} {
		if strings.Contains(out, bad) {
			t.Errorf("doctor output has %q:\n%s", bad, out)
		}
	}
}

// entry011 is the audit entry of 0.1.1, copied from that release. A line is
// accepted by 0.1.1 when it decodes into this struct, encodes to the same
// bytes and carries the hash of its canonical form: that is parseLine of
// internal/audit at v0.1.1. The sealed audit entry gets no new field, so a
// 0.1.1 binary that reads a log which 0.2.0 appended to still verifies it.
type entry011 struct {
	Version       int    `json:"v"`
	Time          string `json:"time"`
	Session       string `json:"session,omitempty"`
	Event         string `json:"event"`
	Tool          string `json:"tool,omitempty"`
	Verdict       string `json:"verdict,omitempty"`
	Rule          string `json:"rule,omitempty"`
	Monitored     bool   `json:"monitored,omitempty"`
	Reason        string `json:"reason,omitempty"`
	InputSHA256   string `json:"input_sha256,omitempty"`
	Preview       string `json:"preview,omitempty"`
	Host          string `json:"host,omitempty"`
	ToolUse       string `json:"tool_use,omitempty"`
	Project       string `json:"project,omitempty"`
	Shape         string `json:"shape,omitempty"`
	Rewrite       string `json:"rewrite,omitempty"`
	Tainted       bool   `json:"tainted,omitempty"`
	Approval      string `json:"approval,omitempty"`
	ZaslonVersion string `json:"zaslon_version,omitempty"`
	Prev          string `json:"prev"`
	Hash          string `json:"hash,omitempty"`
}

func parseLine011(line []byte) (entry011, error) {
	var e entry011
	if err := json.Unmarshal(line, &e); err != nil {
		return entry011{}, err
	}
	if e.Version != 1 {
		return entry011{}, errors.New("bad version")
	}
	again, err := json.Marshal(e)
	if err != nil || !bytes.Equal(again, line) {
		return entry011{}, errors.New("not canonical")
	}
	claimed := e.Hash
	e.Hash = ""
	canon, err := json.Marshal(e)
	sum := sha256.Sum256(canon)
	if err != nil || hex.EncodeToString(sum[:]) != claimed {
		return entry011{}, errors.New("bad hash")
	}
	return e, nil
}

// 0.2.0 appends trust events and hook entries to a log that 0.1.1 wrote. The
// whole chain verifies with this build, and every line, old and new, is still
// a line that 0.1.1 accepts.
func TestRelease011AuditChainGrowsWithTrustEventsAnd011StillParsesIt(t *testing.T) {
	w := releaseWorld(t)
	path := filepath.Join(w.state, "audit.jsonl")
	before := readLines(t, path)
	out, _, code := w.run("", "audit", "verify")
	if code != 0 || !strings.Contains(out, "entries: 16") || !strings.Contains(out, "status: ok") {
		t.Fatalf("the 0.1.1 chain does not verify (%d):\n%s", code, out)
	}
	log, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	rec := mcp.TrustRecord{ID: "t-0a1b2c3d", Server: "github", Identity: mcp.TrustIdentity{Scope: "user", Digest: "9f8e7d6c5b4a39281716"}}
	for _, action := range []string{mcp.ActionGrant, mcp.ActionExtend, mcp.ActionSuspend, mcp.ActionExpire, mcp.ActionPinLearned, mcp.ActionRevoke} {
		if err := log.Append(app.TrustAuditEntry(action, mcp.ActorTTY, rec)); err != nil {
			t.Fatal(err)
		}
	}
	if got := w.preTool(freshID, "mcp__github__get_issue", map[string]any{"number": 1}); got.verdict != "allow" {
		t.Fatalf("verdict %+v", got)
	}
	after := readLines(t, path)
	if len(after) != len(before)+7 || strings.Join(after[:len(before)], "\n") != strings.Join(before, "\n") {
		t.Fatalf("the old lines changed or the new ones are missing: %d -> %d", len(before), len(after))
	}
	for i, line := range after {
		if _, err := parseLine011([]byte(line)); err != nil {
			t.Errorf("line %d is not accepted by 0.1.1: %v", i+1, err)
		}
	}
	out, _, code = w.run("", "audit", "verify")
	if code != 0 || !strings.Contains(out, "entries: 23") || !strings.Contains(out, "status: ok") {
		t.Fatalf("the grown chain does not verify (%d):\n%s", code, out)
	}
	stats, _, _ := w.run("", "audit", "stats")
	if strings.Contains(stats, "mcp.trust.") {
		t.Errorf("trust events count in the statistics:\n%s", stats)
	}
}

// oldMCPSettings is the schema of mcp.yml in 0.1.1: it knows no trust: block.
// The 0.1.1 loader decodes strictly, so a file that has one is refused as a
// whole and the hook asks for every MCP tool (mcp.config-invalid). Going back
// to 0.1.1 is therefore the strict direction, never a weaker one.
type oldMCPSettings struct {
	Version       int                       `yaml:"version"`
	UnknownServer string                    `yaml:"unknown_server"`
	Servers       map[string]map[string]any `yaml:"servers"`
	Rules         []map[string]any          `yaml:"rules"`
	Pins          map[string]string         `yaml:"pins"`
}

func TestRelease011DowngradeRefusesATrustBlock(t *testing.T) {
	decode := func(data []byte) error {
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		var s oldMCPSettings
		return dec.Decode(&s)
	}
	if err := decode(readRelease(t, "mcp.yml")); err != nil {
		t.Fatalf("the 0.1.1 file must decode with the 0.1.1 schema: %v", err)
	}
	withTrust := append(readRelease(t, "mcp.yml"), []byte("trust:\n  default_expiry: 720h\n")...)
	if err := decode(withTrust); err == nil {
		t.Error("the 0.1.1 schema must reject a trust block")
	}
	// This build reads both.
	w := releaseWorld(t)
	w.write(filepath.Join(filepath.Dir(w.config), "mcp.yml"), withTrust)
	if got := w.preTool(freshID, "mcp__github__get_issue", map[string]any{"number": 1}); got.verdict != "allow" {
		t.Errorf("this build must read its own trust block: %+v", got)
	}
}
