package config

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/migrate"
)

func TestFormatChainIsComplete(t *testing.T) {
	if err := Format().Validate(); err != nil {
		t.Fatal(err)
	}
	d, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	if d.Version != FormatVersion {
		t.Errorf("defaults.yml has version %d, FormatVersion is %d", d.Version, FormatVersion)
	}
}

func TestVersionIsNotASetting(t *testing.T) {
	if _, ok := Lookup("version"); ok {
		t.Error("version is a settable key")
	}
	for _, k := range Keys() {
		if k.Name == "version" {
			t.Error("version is in the key registry")
		}
	}
	res, err := Resolve(Sources{Getenv: env(map[string]string{"ZASLON_VERSION": "9"})})
	if err != nil || res.Config.Version != FormatVersion {
		t.Errorf("env changed the version: %+v %v", res.Config.Version, err)
	}
	if _, err := Resolve(Sources{Flags: map[string]string{"version": "2"}}); err == nil {
		t.Error("a version flag was accepted")
	}
}

// A file without the field is version 0 and must mean exactly what the same
// file with `version: 1` means.
func TestUnversionedFileEqualsVersionedFile(t *testing.T) {
	body := "# mine\npreset: strict\nhook:\n  timeout: 3s\nnotify:\n  bell: true\n"
	old, err := Resolve(Sources{FS: newMem(map[string]string{cfgPath: body}), Path: cfgPath})
	if err != nil {
		t.Fatal(err)
	}
	cur, err := Resolve(Sources{FS: newMem(map[string]string{cfgPath: "version: 1\n" + body}), Path: cfgPath})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(old.Config, cur.Config) || !reflect.DeepEqual(old.Origins, cur.Origins) {
		t.Errorf("v0 and v1 differ:\n%+v\n%+v", old, cur)
	}
	if old.Config.Preset != "strict" || old.Origins["preset"] != OriginFile {
		t.Errorf("file values lost: %+v", old.Config)
	}
}

func TestResolveDoesNotWrite(t *testing.T) {
	m := newMem(map[string]string{cfgPath: "preset: strict\n"})
	if _, err := Resolve(Sources{FS: m, Path: cfgPath}); err != nil {
		t.Fatal(err)
	}
	if string(m.files[cfgPath]) != "preset: strict\n" {
		t.Errorf("Resolve rewrote the file: %q", m.files[cfgPath])
	}
}

func TestNewerFileIsRefusedWithItsName(t *testing.T) {
	m := newMem(map[string]string{cfgPath: "version: 2\npreset: strict\n"})
	_, err := Resolve(Sources{FS: m, Path: cfgPath})
	var ne *migrate.NewerError
	if !errors.As(err, &ne) || ne.File != cfgPath || ne.Found != 2 || ne.Known != FormatVersion {
		t.Fatalf("err = %v", err)
	}
	if _, err := SetInFile([]byte("version: 2\n"), mustKey(t, "preset"), "strict"); !errors.As(err, &ne) {
		t.Errorf("SetInFile edited a newer file: %v", err)
	}
}

func TestBadVersionFieldIsRefused(t *testing.T) {
	for _, in := range []string{"version: one\n", "version: -1\n", "version: [1]\n"} {
		m := newMem(map[string]string{cfgPath: in})
		if _, err := Resolve(Sources{FS: m, Path: cfgPath}); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestSetInFileStampsTheVersion(t *testing.T) {
	out, err := SetInFile([]byte("# mine\npreset: strict\n"), mustKey(t, "hook.timeout"), "3s")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "version: 1") || !strings.Contains(string(out), "# mine") {
		t.Errorf("out:\n%s", out)
	}
	fresh, err := SetInFile(nil, mustKey(t, "preset"), "strict")
	if err != nil || !strings.HasPrefix(string(fresh), "version: 1\n") {
		t.Errorf("new file: %q %v", fresh, err)
	}
	again, err := SetInFile(out, mustKey(t, "hook.timeout"), "4s")
	if err != nil || strings.Count(string(again), "version:") != 1 {
		t.Errorf("second edit: %q %v", again, err)
	}
}

func mustKey(t *testing.T, name string) Key {
	t.Helper()
	k, ok := Lookup(name)
	if !ok {
		t.Fatalf("no key %s", name)
	}
	return k
}

// FuzzParseFile: any file either loads into a valid config or fails, and a
// loaded file loads again after it was upgraded and written back.
func FuzzParseFile(f *testing.F) {
	f.Add([]byte("preset: strict\n"))
	f.Add([]byte("version: 1\nhook:\n  timeout: 3s\n"))
	f.Add([]byte("version: 9\n"))
	f.Add([]byte("- a\n"))
	f.Add([]byte(""))
	base, err := Defaults()
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		_, cfg, err := parseFile(data, base, cfgPath, false)
		if err != nil {
			return
		}
		if err := Validate(cfg); err != nil {
			t.Fatalf("loaded an invalid config: %v", err)
		}
		out, _, err := Format().UpgradeBytes(cfgPath, data)
		if err != nil {
			t.Fatalf("loads but does not upgrade: %v", err)
		}
		_, again, err := parseFile(out, base, cfgPath, false)
		if err != nil || !reflect.DeepEqual(cfg, again) {
			t.Fatalf("upgraded file differs: %v", err)
		}
	})
}

func TestCheckFile(t *testing.T) {
	if err := CheckFile(cfgPath, []byte("preset: strict\n")); err != nil {
		t.Errorf("valid file: %v", err)
	}
	if err := CheckFile(cfgPath, []byte("preset: nope\n")); err == nil {
		t.Error("invalid value accepted")
	}
	if err := CheckFile(cfgPath, []byte("version: 3\n")); err == nil {
		t.Error("newer file accepted")
	}
}
