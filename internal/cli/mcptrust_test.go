package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/mcp"
)

const hostFileTwo = `{"mcpServers":{"gh":{"command":"npx","args":["gh-mcp"],"env":{"TOKEN":"literal-secret-value"}},"docs":{"type":"http","url":"https://docs.example.test/mcp"}}}`

// trustHarness has a host config with two servers and a state directory.
func trustHarness(t *testing.T) (*harness, *mcp.TrustStore) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.fs.files[filepath.Join(h.env.Platform.Home, hostUserConfigName)] = []byte(hostFileTwo)
	if err := os.MkdirAll(h.vars["ZASLON_STATE_DIR"], 0o700); err != nil {
		t.Fatal(err)
	}
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return h, mcp.OpenTrust(h.fs, filepath.Join(h.vars["ZASLON_STATE_DIR"], mcpTrustFileName), cat.Limits, h.env.Now)
}

func TestMCPTrustGrantsAndShowsTheLaunchLine(t *testing.T) {
	t.Parallel()
	h, st := trustHarness(t)
	if code := h.run("mcp", "trust", "gh"); code != 0 {
		t.Fatalf("trust: %d %s", code, h.errb)
	}
	asked := h.out.String()
	for _, want := range []string{"npx gh-mcp", "[env: TOKEN]", "read,write", "2026-12-31"} {
		if !strings.Contains(asked, want) {
			t.Errorf("the question must show %q: %s", want, asked)
		}
	}
	if strings.Contains(asked, "literal-secret-value") {
		t.Error("the question shows an env value")
	}
	f, err := st.Load()
	if err != nil || len(f.Records) != 1 {
		t.Fatalf("records: %+v %v", f, err)
	}
	r := f.Records[0]
	if r.Server != "gh" || r.State != mcp.StateActive || r.Via != mcp.ActorTTY || strings.Join(r.Classes, ",") != "read,write" || r.Identity.Scope != "user" {
		t.Errorf("record: %+v", r)
	}
	if r.Expires != "2026-12-31T12:00:00Z" {
		t.Errorf("expires %s", r.Expires)
	}
	if _, ok := h.fs.files[filepath.Join(h.vars["ZASLON_STATE_DIR"], mcpTrustKeyName)]; !ok {
		t.Error("the key file was not created")
	}
	h.mustContain("stdout", asked, "trusted gh (read,write) until")
	if strings.Contains(string(h.fs.files[filepath.Join(h.vars["ZASLON_STATE_DIR"], mcpTrustFileName)]), "literal-secret-value") {
		t.Error("the trust file holds an env value")
	}
}

func TestMCPTrustRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		setup func(h *harness)
		args  []string
		code  int
		err   string
	}{
		{"no terminal", func(h *harness) { h.env.Tty = nil }, []string{"gh"}, 1, "terminal"},
		{"agent session", func(h *harness) { h.vars["CLAUDECODE"] = "1" }, []string{"gh"}, 1, "refuses to run in an agent session"},
		{"answer no", func(h *harness) { h.env.Tty = ttyWith("n\n") }, []string{"gh"}, 1, ""},
		{"unknown server", nil, []string{"nope"}, 1, "cannot be trusted"},
		{"danger class", nil, []string{"gh", "--classes", "read,danger"}, 2, "read and write only"},
		{"too long", nil, []string{"gh", "--expires", "9000h"}, 2, "longer than trust.max_expiry"},
		{"bad duration", nil, []string{"gh", "--expires", "soon"}, 2, "not a duration"},
		{"server and --configured", nil, []string{"gh", "--configured"}, 2, ""},
		{"nothing named", nil, nil, 2, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, st := trustHarness(t)
			if tc.setup != nil {
				tc.setup(h)
			}
			if code := h.run(append([]string{"mcp", "trust"}, tc.args...)...); code != tc.code {
				t.Fatalf("exit %d, want %d: %s", code, tc.code, h.errb)
			}
			h.mustContain("stderr", h.errb.String(), tc.err)
			if f, _ := st.Load(); len(f.Records) != 0 {
				t.Errorf("a refused command wrote a record: %+v", f.Records)
			}
		})
	}
}

func TestMCPTrustDaysAndProjectRecords(t *testing.T) {
	t.Parallel()
	h, st := trustHarness(t)
	proj := filepath.Join(h.env.Platform.Cwd, app.ProjectConfigName)
	h.fs.files[proj] = []byte(`{"mcpServers":{"db":{"command":"db-mcp"}}}`)
	if code := h.run("mcp", "trust", "db", "--expires", "10d", "--classes", "read"); code != 0 {
		t.Fatalf("%d %s", code, h.errb)
	}
	f, _ := st.Load()
	if len(f.Records) != 1 || f.Records[0].Project != h.env.Platform.Cwd || f.Records[0].Identity.Scope != "project" || f.Records[0].Expires != "2026-12-11T12:00:00Z" {
		t.Errorf("%+v", f.Records)
	}
	// Trusting again with the same definition extends instead of adding.
	if code := h.run("mcp", "trust", "db", "--expires", "20d"); code != 0 {
		t.Fatal(h.errb.String())
	}
	h.mustContain("stdout", h.out.String(), "extended the trust in db")
	if f, _ = st.Load(); len(f.Records) != 1 {
		t.Errorf("an extension must replace: %+v", f.Records)
	}
}

func TestMCPTrustConfiguredOffersEachUntrustedServer(t *testing.T) {
	t.Parallel()
	h, st := trustHarness(t)
	if code := h.run("mcp", "trust", "--configured"); code != 0 {
		t.Fatalf("%d %s", code, h.errb)
	}
	if f, _ := st.Load(); len(f.Records) != 2 {
		t.Fatalf("both servers: %+v", f.Records)
	}
	if code := h.run("mcp", "trust", "--configured"); code != 0 {
		t.Fatal(h.errb.String())
	}
	h.mustContain("stdout", h.out.String(), "trusted already")
}

func TestMCPUntrustAndPrune(t *testing.T) {
	t.Parallel()
	h, st := trustHarness(t)
	if code := h.run("mcp", "trust", "--configured"); code != 0 {
		t.Fatal(h.errb.String())
	}
	f, _ := st.Load()
	id := f.Records[0].ID
	h.vars["CLAUDECODE"] = "1" // revoking only takes trust away, an agent may do it
	if code := h.run("mcp", "untrust", id); code != 0 {
		t.Fatalf("%d %s", code, h.errb)
	}
	delete(h.vars, "CLAUDECODE")
	h.mustContain("stdout", h.out.String(), "ended 1 record(s)")
	f, _ = st.Load()
	live := 0
	for _, r := range f.Records {
		if r.State == mcp.StateActive {
			live++
		}
	}
	if live != 1 {
		t.Fatalf("%+v", f.Records)
	}
	if code := h.run("mcp", "untrust", "nobody"); code != 0 {
		t.Fatal(h.errb.String())
	}
	h.mustContain("stdout", h.out.String(), "nothing to change for nobody")
	if code := h.run("mcp", "trust", "--prune"); code != 0 {
		t.Fatal(h.errb.String())
	}
	h.mustContain("stdout", h.out.String(), "removed 1 record(s)")
	if f, _ = st.Load(); len(f.Records) != 1 {
		t.Errorf("%+v", f.Records)
	}
}

func TestMCPListAndStatusShowTrust(t *testing.T) {
	t.Parallel()
	h, _ := trustHarness(t)
	if code := h.run("mcp", "trust", "gh", "--expires", "5d"); code != 0 {
		t.Fatal(h.errb.String())
	}
	if code := h.run("mcp", "list"); code != 0 {
		t.Fatal(h.errb.String())
	}
	h.mustContain("stdout", h.out.String(), "gh: 0 pinned, 0 waiting, trust: active until 2026-12-06", "docs: 0 pinned, 0 waiting, trust: none")
	if code := h.run("mcp", "status", "gh"); code != 0 {
		t.Fatal(h.errb.String())
	}
	h.mustContain("stdout", h.out.String(), "trust gh t-", "active until 2026-12-06", "host config gh: user config", "npx gh-mcp")
	h.mustNotContain("stdout", h.out.String(), "literal-secret-value")
	// The launch line changes: the record stays, the digests differ.
	h.fs.files[filepath.Join(h.env.Platform.Home, hostUserConfigName)] = []byte(strings.Replace(hostFileTwo, "gh-mcp", "other-mcp", 1))
	h.run("mcp", "status", "gh")
	lines := strings.Split(h.out.String(), "\n")
	var digests []string
	for _, l := range lines {
		if i := strings.Index(l, "digest "); i >= 0 && strings.Contains(l, "gh") {
			digests = append(digests, strings.Fields(l[i:])[1])
		}
	}
	if len(digests) != 2 || digests[0] == digests[1] {
		t.Errorf("record and host digests must differ: %v\n%s", digests, h.out.String())
	}
}

func TestDoctorChecksTrust(t *testing.T) {
	t.Parallel()
	h, st := trustHarness(t)
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "MCP trust records")
	h.mustNotContain("stdout", h.out.String(), "trust file does not load")
	// A record for a server that is no longer defined.
	if code := h.run("mcp", "trust", "gh", "--expires", "3d"); code != 0 {
		t.Fatal(h.errb.String())
	}
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "The trust in gh", "ends 2026-12-04")
	h.fs.files[filepath.Join(h.env.Platform.Home, hostUserConfigName)] = []byte(`{"mcpServers":{}}`)
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "no host config file defines any more")
	// A trust file that does not load fails the check.
	h.fs.files[st.Path()] = []byte("{")
	if code := h.run("doctor"); code == ExitOK {
		t.Error("a damaged trust file must not pass doctor")
	}
	h.mustContain("stdout", h.out.String(), "trust file does not load")
}

func TestTrustEventsAreAuditedAndNeverCountAsAsks(t *testing.T) {
	t.Parallel()
	h, _ := trustHarness(t)
	if code := h.run("mcp", "trust", "gh"); code != 0 {
		t.Fatal(h.errb.String())
	}
	if code := h.run("mcp", "untrust", "gh"); code != 0 {
		t.Fatal(h.errb.String())
	}
	path := filepath.Join(h.vars["ZASLON_STATE_DIR"], auditFileName)
	if code := h.run("audit", "show", "--file", path); code != 0 {
		t.Fatalf("show: %d %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "mcp.trust.grant", "mcp.trust.revoke")
	h.mustNotContain("stdout", h.out.String(), "literal-secret-value", "npx")
	if code := h.run("audit", "stats", "--file", path); code != 0 {
		t.Fatalf("stats: %d %s", code, h.errb)
	}
	h.mustNotContain("stdout", h.out.String(), "verdict ask", "ask rate")
	if code := h.run("audit", "verify", "--file", path); code != 0 {
		t.Errorf("verify: %d %s %s", code, h.out, h.errb)
	}
}

func TestMCPTrustHonoursClaudeConfigDir(t *testing.T) {
	t.Parallel()
	h, st := trustHarness(t)
	dir := filepath.Join(h.root, "work-account")
	h.fs.files[filepath.Join(dir, hostUserConfigName)] = []byte(`{"mcpServers":{"gh":{"command":"account-mcp"}}}`)
	h.vars[envClaudeConfigDir] = dir
	if code := h.run("mcp", "trust", "gh"); code != 0 {
		t.Fatalf("%d %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "account-mcp", filepath.Join(dir, hostUserConfigName))
	h.mustNotContain("stdout", h.out.String(), "npx gh-mcp")
	// The other server of the home file is not defined where the host reads now.
	if code := h.run("mcp", "trust", "docs"); code != 1 {
		t.Errorf("docs is only in the home file: %d", code)
	}
	if f, _ := st.Load(); len(f.Records) != 1 || f.Records[0].Identity.Source != filepath.Join(dir, hostUserConfigName) {
		t.Errorf("%+v", f.Records)
	}
	// Doctor reads the same file: gh is configured and trusted, nothing is orphaned.
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "MCP trust records: the trust file loads. 1 record(s), 0 server(s)")
}

func TestMCPTrustRefusesARelativeClaudeConfigDir(t *testing.T) {
	t.Parallel()
	h, st := trustHarness(t)
	h.vars[envClaudeConfigDir] = ".claude-work"
	if code := h.run("mcp", "trust", "gh"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "CLAUDE_CONFIG_DIR is not an absolute path")
	if f, _ := st.Load(); len(f.Records) != 0 {
		t.Errorf("%+v", f.Records)
	}
}
