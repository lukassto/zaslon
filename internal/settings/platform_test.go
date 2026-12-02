package settings

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"
)

func TestGroupUsesExecFormOnWindows(t *testing.T) {
	c := MustDefaults()
	const bin = `C:\Program Files\Zaslon\zaslon.exe`
	raw, err := json.Marshal(c.Group(Options{Binary: bin, GOOS: "windows"}, "pre"))
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Hooks []struct {
			Command string
			Args    []string
		}
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	h := g.Hooks[0]
	if h.Command != bin || strings.Join(h.Args, " ") != "hook pre" {
		t.Errorf("hook = %+v", h)
	}
	// The registered entry is recognised as Zaslon's own, with no shell parsing.
	if b, arg, ok := c.ParseOwn(h.Command, h.Args); !ok || b != bin || arg != "pre" {
		t.Errorf("ParseOwn = %q %q %v", b, arg, ok)
	}
}

func TestGroupKeepsShellFormElsewhere(t *testing.T) {
	c := MustDefaults()
	for _, goos := range []string{"", "linux", "darwin"} {
		raw, _ := json.Marshal(c.Group(Options{Binary: "/opt/z/zaslon", GOOS: goos}, "pre"))
		if strings.Contains(string(raw), `"args"`) || !strings.Contains(string(raw), "/opt/z/zaslon hook pre") {
			t.Errorf("%q: %s", goos, raw)
		}
	}
}

func TestValidateBinaryWithoutModeBits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	const bin = `/c/opt/zaslon.exe`
	f := newFakeFS().put(bin, "x", 0o666) // Windows reports 0666 for a writable file
	f.dirs["/c/opt"] = 0o777
	m := fakeMgr(t, f)
	m.GOOS = "windows"
	if err := m.ValidateBinary(bin, ""); err != nil {
		t.Errorf("a .exe on a modeless platform was rejected: %v", err)
	}
	f.put("/c/opt/tool.dat", "x", 0o666)
	if err := m.ValidateBinary("/c/opt/tool.dat", ""); err == nil || !strings.Contains(err.Error(), "not an executable") {
		t.Errorf("err = %v", err)
	}
	m.GOOS = "linux"
	if err := m.ValidateBinary(bin, ""); err == nil {
		t.Error("the same file passed with mode bits")
	}
}
