package cli

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/doctor"
)

func TestDoctorOwnWrittenNotice(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	res, err := shared{Env: h.env}.resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	d := doctorCmd{shared: shared{Env: h.env}}
	if got := d.ownWrittenChecks(res.Config); len(got) != 0 {
		t.Fatalf("default config, yet %d checks", len(got))
	}
	cfg := res.Config
	cfg.Taint.OwnWrittenFiles = true
	checks := d.ownWrittenChecks(cfg)
	if len(checks) != 1 || checks[0].ID != idOwnWritten {
		t.Fatalf("checks = %+v", checks)
	}
	r := checks[0].Run(t.Context())
	if r.Status != doctor.Warn || r.Fix == "" || !strings.Contains(r.Detail, "taint.own_written_files") {
		t.Errorf("result = %+v", r)
	}
}

type fakeWrittenFS struct{ app.WrittenFS }

func TestOwnWrittenSettingIsOffWithoutFileSystem(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	res, err := shared{Env: h.env}.resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := res.Config
	s := shared{Env: h.env}
	if s.ownWritten(cfg) != nil {
		t.Error("off by default")
	}
	cfg.Taint.OwnWrittenFiles = true
	if s.ownWritten(cfg) != nil {
		t.Error("no file system, no setting")
	}
	s.WrittenFS = fakeWrittenFS{}
	if s.ownWritten(cfg) == nil {
		t.Error("on with a file system")
	}
	cfg.Taint.OwnWrittenFiles = false
	if s.ownWritten(cfg) != nil {
		t.Error("off when the config says off")
	}
}
