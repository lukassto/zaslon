package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/mcp"
)

// mcpHarness has a pin file with one pinned and one waiting tool.
func mcpHarness(t *testing.T) (*harness, *mcp.PinStore) {
	t.Helper()
	h := newHarness(t)
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		t.Fatal(err)
	}
	st := mcp.OpenPins(h.fs, filepath.Join(h.vars["ZASLON_STATE_DIR"], mcpPinsFileName), cat.Limits)
	if err := os.MkdirAll(h.vars["ZASLON_STATE_DIR"], 0o700); err != nil {
		t.Fatal(err)
	}
	if err := st.Learn("github", "get_issue", []string{"number"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPending("github", "list_issues", []string{"q"}); err != nil {
		t.Fatal(err)
	}
	return h, st
}

func TestMCPListAndStatus(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h, _ := mcpHarness(t)
	if code := h.run("mcp", "list"); code != 0 {
		t.Fatalf("list: %d %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "github: 1 pinned, 1 waiting")
	h.out.Reset()
	if code := h.run("mcp", "status"); code != 0 {
		t.Fatalf("status: %d %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "MCP policy:", "pinned github get_issue", "waiting github list_issues")
}

func TestMCPPinAndUnpinNeedAPersonOnTheTerminal(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h, st := mcpHarness(t)
	h.env.Tty = nil
	if code := h.run("mcp", "pin", "github"); code != 1 {
		t.Fatalf("no terminal: %d", code)
	}
	h.vars["CLAUDECODE"] = "1"
	h.env.Tty = ttyWith("y\n")
	if code := h.run("mcp", "pin", "github"); code != 1 || !strings.Contains(h.errb.String(), "refuses to run in an agent session") {
		t.Fatalf("agent session: %d %s", code, h.errb)
	}
	if f, _ := st.Load(); len(f.Servers["github"].Pending) != 1 {
		t.Fatal("the agent changed the pins")
	}
	delete(h.vars, "CLAUDECODE")
	h.errb.Reset()
	if code := h.run("mcp", "pin", "github"); code != 0 {
		t.Fatalf("pin: %d %s", code, h.errb)
	}
	if f, _ := st.Load(); len(f.Servers["github"].Tools) != 2 {
		t.Errorf("pin did not accept the waiting tool: %+v", f.Servers["github"])
	}
	h.env.Tty = ttyWith("y\n")
	if code := h.run("mcp", "unpin", "github", "list_issues"); code != 0 {
		t.Fatalf("unpin: %d %s", code, h.errb)
	}
	if f, _ := st.Load(); len(f.Servers["github"].Tools) != 1 {
		t.Errorf("unpin: %+v", f.Servers["github"])
	}
}

func TestDoctorReportsBrokenMCPFile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.run("doctor")
	h.mustContain("stdout", h.out.String(), "MCP policy files load")
	h.mustNotContain("stdout", h.out.String(), "an MCP policy file is broken")
	h.out.Reset()
	h.fs.files[filepath.Join(h.env.Platform.ConfigDir, configFolder, mcpFileName)] = []byte("servers: [unclosed\n")
	if code := h.run("doctor"); code == ExitOK {
		t.Errorf("a broken mcp.yml must not pass doctor, stdout %q", h.out.String())
	}
	h.mustContain("stdout", h.out.String(), "an MCP policy file is broken")
}
