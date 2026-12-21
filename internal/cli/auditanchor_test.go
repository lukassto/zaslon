package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
)

// anchorExec is a fake for the programs of the anchor commands: a key store
// that remembers one secret, and a recorder for the anchor command.
type anchorExec struct {
	cmds  []string
	stdin [][]byte
}

func (e *anchorExec) Run(_ context.Context, name string, args []string, stdin []byte) ([]byte, error) {
	switch {
	case name == "sh":
		e.cmds = append(e.cmds, strings.Join(args, " "))
		e.stdin = append(e.stdin, stdin)
		return nil, nil
	case name == "secret-tool" && args[0] == "--version":
		return nil, errors.New("not installed") // the file vault is used
	}
	return nil, errors.New("unexpected program " + name)
}

func seedLog(t *testing.T, h *harness, n int) string {
	t.Helper()
	path := filepath.Join(h.root, "audit.jsonl")
	log, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		v := "allow"
		if i%2 == 1 {
			v = "ask"
		}
		if err := log.Append(audit.Entry{Event: "pre", Tool: "Bash", Verdict: v, Rule: "r" + string(rune('a'+i%3)), Session: "sess"}); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func anchorHarness(t *testing.T) (*harness, *anchorExec, string) {
	t.Helper()
	h := newHarness(t)
	ex := &anchorExec{}
	h.env.Exec = ex
	h.env.Platform.ManagedConfig = filepath.Join(h.root, "managed", "zaslon-managed.yml")
	return h, ex, seedLog(t, h, 6)
}

func TestKeygenAndSignedAnchorRoundTrip(t *testing.T) {
	t.Parallel()
	h, _, path := anchorHarness(t)
	if code := h.run("audit", "keygen"); code != 0 {
		t.Fatalf("keygen %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "key: created in file", "audit-key.pub")
	h.mustContain("stderr", h.errb.String(), "plain file")
	managed := filepath.Join(h.root, "managed", "audit-anchors.jsonl")
	if code := h.run("audit", "anchor", "--file", path, "--to-managed"); code != 0 {
		t.Fatalf("anchor %d: %s", code, h.errb)
	}
	if _, err := h.fs.ReadFile(managed); err != nil {
		t.Fatalf("anchor file not written: %v", err)
	}
	printed := strings.TrimSpace(h.out.String())
	if !strings.Contains(printed, `"count":6`) || !strings.Contains(printed, `"sig"`) {
		t.Errorf("printed anchor %q", printed)
	}
	copyAnchors(t, h, managed)
	if code := h.run("audit", "verify", "--file", path, "--anchor", managed); code != 0 {
		t.Fatalf("verify %d: %s %s", code, h.out, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "anchor: ok, 1 anchors checked, 1 signed", "status: ok")
	h.mustNotContain("stderr", h.errb.String(), "no public key is pinned")
}

// copyAnchors puts the in-memory anchor file on disk too, where the test
// tampers with the log and `verify --anchor` would read either.
func copyAnchors(t *testing.T, h *harness, p string) {
	t.Helper()
	raw, err := h.fs.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	h.fs.files[p] = raw
}

func TestVerifyAnchorCatchesWhatPlainVerifyMisses(t *testing.T) {
	t.Parallel()
	h, _, path := anchorHarness(t)
	if code := h.run("audit", "anchor", "--file", path, "--no-sign", "--to-file", "/anchors/a.jsonl"); code != 0 {
		t.Fatalf("anchor %d: %s", code, h.errb)
	}
	lines := strings.SplitAfter(readFile(t, path), "\n")
	writeReal(t, path, strings.Join(lines[:4], "")) // cut the tail
	if code := h.run("audit", "verify", "--file", path); code != 0 {
		t.Fatalf("a cut tail must pass the plain chain check, got %d", code)
	}
	if code := h.run("audit", "verify", "--file", path, "--anchor", "/anchors/a.jsonl"); code != 1 {
		t.Fatalf("anchored verify of a cut tail: %d", code)
	}
	h.mustContain("stdout", h.out.String(), "anchor_problem: anchor 1 counted 6 entries", "status: broken")
}

func TestVerifyAnchorByHash(t *testing.T) {
	t.Parallel()
	h, _, path := anchorHarness(t)
	h.run("audit", "verify", "--file", path)
	var head string
	for _, l := range strings.Split(h.out.String(), "\n") {
		if v, ok := strings.CutPrefix(l, "last_hash: "); ok {
			head = v
		}
	}
	if code := h.run("audit", "verify", "--file", path, "--anchor", head); code != 0 {
		t.Fatalf("known head: %d %s", code, h.out)
	}
	h.mustContain("stdout", h.out.String(), "is entry 6")
	if code := h.run("audit", "verify", "--file", path, "--anchor", strings.Repeat("ab", 32)); code != 1 {
		t.Fatalf("unknown head accepted: %d", code)
	}
	h.mustContain("stdout", h.out.String(), "is not in the log")
}

func TestAnchorToCommandAndPrint(t *testing.T) {
	t.Parallel()
	h, ex, path := anchorHarness(t)
	if code := h.run("audit", "anchor", "--file", path, "--no-sign", "--to-command", "logger -t zaslon"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	if len(ex.cmds) != 1 || ex.cmds[0] != "-c logger -t zaslon" || !strings.Contains(string(ex.stdin[0]), `"count":6`) {
		t.Errorf("command calls %v", ex.cmds)
	}
	if !strings.Contains(h.out.String(), `"head"`) {
		t.Error("the anchor was not printed")
	}
}

func TestAnchorAndKeygenGuards(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"audit", "anchor", "--no-sign"}, {"audit", "keygen"}} {
		t.Run("agent "+args[1], func(t *testing.T) {
			h, _, _ := anchorHarness(t)
			h.vars["CLAUDECODE"] = "1"
			if code := h.run(args...); code != 1 {
				t.Fatalf("exit %d", code)
			}
			h.mustContain("stderr", h.errb.String(), "refuses to run in an agent session")
		})
		t.Run("no terminal "+args[1], func(t *testing.T) {
			h, _, _ := anchorHarness(t)
			h.env.Tty = nil
			if code := h.run(args...); code != 1 {
				t.Fatalf("exit %d", code)
			}
			h.mustContain("stderr", h.errb.String(), "needs a terminal")
			if h.fs.writes != 0 {
				t.Error("wrote without confirmation")
			}
		})
		t.Run("declined "+args[1], func(t *testing.T) {
			h, _, _ := anchorHarness(t)
			h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("n\n")), nil }
			if code := h.run(args...); code != 1 || h.fs.writes != 0 {
				t.Fatalf("exit %d writes %d", code, h.fs.writes)
			}
		})
	}
	h, _, path := anchorHarness(t)
	if code := h.run("audit", "anchor", "--file", path); code != 1 {
		t.Errorf("signing without a key: %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "Run zaslon audit keygen")
	writeReal(t, path, "not json\n")
	if code := h.run("audit", "anchor", "--no-sign", "--file", path); code != 1 {
		t.Errorf("anchored a broken log: %d", code)
	}
	if code := h.run("audit", "anchor", "--to-file", "x", "--to-managed"); code != 2 {
		t.Errorf("two targets: %d", code)
	}
}

func TestShowStatsExport(t *testing.T) {
	t.Parallel()
	h, _, path := anchorHarness(t)
	if code := h.run("audit", "show", "--file", path, "--verdict", "ask"); code != 0 {
		t.Fatalf("show %d: %s", code, h.errb)
	}
	if n := strings.Count(h.out.String(), "\n"); n != 3 || strings.Contains(h.out.String(), " allow ") {
		t.Errorf("show output:\n%s", h.out)
	}
	h.run("audit", "show", "--file", path, "--limit", "2", "--session", "sess")
	if strings.Count(h.out.String(), "\n") != 2 {
		t.Errorf("limit/session:\n%s", h.out)
	}
	if code := h.run("audit", "show", "--file", path, "--since", "bogus"); code != 1 {
		t.Errorf("bad since: %d", code)
	}
	if code := h.run("audit", "show", "--file", path, "--since", "2h", "--rule", "ra", "--tool", "Bash", "--monitored"); code != 0 || h.out.Len() != 0 {
		t.Errorf("no monitored entries: %d %q", code, h.out)
	}
	h.run("audit", "stats", "--file", path)
	h.mustContain("stdout", h.out.String(), "entries: 6", "verdict allow: 3", "verdict ask: 3", "rule ra: 2", "ask rate 50.0%")
	h.run("audit", "export", "--file", path, "--format", "csv")
	if got := strings.Count(h.out.String(), "\n"); got != 7 {
		t.Errorf("csv lines %d", got)
	}
	h.run("audit", "export", "--file", path, "--format", "otlp-json", "--verdict", "ask")
	h.mustContain("stdout", h.out.String(), `"severityText": "WARN"`, "zaslon.rule")
	h.mustNotContain("stdout", h.out.String(), "preview")
	if code := h.run("audit", "export", "--file", path, "--format", "xml"); code != 1 {
		t.Errorf("bad format: %d", code)
	}
	if code := h.run("audit", "show", "--file", filepath.Join(h.root, "none")); code != 1 {
		t.Errorf("missing log: %d", code)
	}
}

func TestShowFollowPrintsNewEntriesAndStops(t *testing.T) {
	t.Parallel()
	h, _, path := anchorHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	rounds := 0
	h.env.Sleep = func(time.Duration) {
		rounds++
		switch rounds {
		case 1:
			_ = log.Append(audit.Entry{Event: "pre", Tool: "Bash", Verdict: "deny", Rule: "new.rule"})
		case 2:
			writeReal(t, path, "") // a truncation
		default:
			cancel()
		}
	}
	h.out.Reset()
	h.errb.Reset()
	if code := Run(ctx, h.env, []string{"audit", "show", "--file", path, "--limit", "1", "--follow"}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	out := h.out.String()
	if strings.Count(out, "\n") != 2 || !strings.Contains(out, "new.rule") {
		t.Errorf("follow output:\n%s", out)
	}
	h.mustContain("stderr", h.errb.String(), "became shorter")
}

func TestAuditViewHandlesBrokenChain(t *testing.T) {
	t.Parallel()
	h, _, path := anchorHarness(t)
	raw := readFile(t, path)
	writeReal(t, path, strings.Replace(raw, `"rule":"rb"`, `"rule":"xx"`, 1))
	if code := h.run("audit", "show", "--file", path); code != 0 {
		t.Errorf("exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "chain breaks at line")
	_ = os.Remove(path)
}

func TestDoctorReportsProtectionLevel(t *testing.T) {
	t.Parallel()
	h, _, _ := anchorHarness(t)
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "Audit log resists a rewrite", "there is no audit log yet")

	state := filepath.Join(h.root, "state", "audit.jsonl")
	if err := os.MkdirAll(filepath.Dir(state), 0o700); err != nil {
		t.Fatal(err)
	}
	log, err := audit.Open(state)
	if err != nil {
		t.Fatal(err)
	}
	_ = log.Append(audit.Entry{Event: "pre", Verdict: "allow", Rule: "r"})
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "chain-only")

	if code := h.run("audit", "anchor", "--no-sign", "--to-managed"); code != 0 {
		t.Fatalf("anchor %d: %s", code, h.errb)
	}
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "Protection level anchored")

	h.env.Now = func() time.Time { return time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC) }
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "days old and the limit is 7")

	_ = log.Append(audit.Entry{Event: "pre", Verdict: "allow", Rule: "r"})
	writeReal(t, state, "")
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "do not match the audit log")
}
