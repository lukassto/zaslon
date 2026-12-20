package update

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
)

// exitError is what a process that ended with a non-zero code looks like.
type exitError int

func (e exitError) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
func (e exitError) ExitCode() int { return int(e) }

func report(entries ...string) []byte {
	var b strings.Builder
	b.WriteString(`{"results":[`)
	for i, e := range entries {
		id, status, _ := strings.Cut(e, "=")
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id":%q,"title":"t","status":%q,"detail":"d"}`, id, status)
	}
	b.WriteString(`],"summary":{},"exit_code":0}`)
	return []byte(b.String())
}

type doctorReply struct {
	out  []byte
	code int
	err  error
}

// withDoctor answers `doctor --json` by which binary runs: the old one has the
// content oldBinary, the new one newBinary. Everything else behaves as usual.
func withDoctor(f *fixture, oldReply, newReply doctorReply) {
	normal := f.runner.fn
	f.runner.fn = func(path string, args []string) ([]byte, error) {
		if len(args) == 0 || args[0] != "doctor" {
			return normal(path, args)
		}
		data, _ := os.ReadFile(path)
		r := oldReply
		if string(data) == newBinary {
			r = newReply
		}
		if r.err != nil {
			return r.out, r.err
		}
		if r.code != 0 {
			return r.out, exitError(r.code)
		}
		return r.out, nil
	}
}

func TestPostCheckPassesWhenDoctorIsClean(t *testing.T) {
	f := newFixture(t, linux)
	clean := doctorReply{out: report("a=ok", "b=ok")}
	withDoctor(f, clean, clean)
	out, err := f.run("--yes")
	if err != nil || f.targetContent() != newBinary || strings.Contains(out, "doctor:") {
		t.Fatalf("err=%v target=%q\n%s", err, f.targetContent(), out)
	}
}

func TestPostCheckRollsBackOnANewFailure(t *testing.T) {
	f := newFixture(t, linux)
	withDoctor(f,
		doctorReply{out: report("hook=ok", "audit=ok")},
		doctorReply{out: report("hook=ok", "audit=fail"), code: 2})
	out, err := f.run("--yes")
	if !errors.Is(err, ErrPostCheck) {
		t.Fatalf("err = %v", err)
	}
	if f.targetContent() != oldBinary {
		t.Fatalf("not rolled back: %q", f.targetContent())
	}
	if left := f.leftovers(); len(left) != 0 {
		t.Fatalf("leftovers: %v", left)
	}
	var re *RenderedError
	if !errors.As(err, &re) || !strings.Contains(re.Text, "audit") || !strings.Contains(re.Text, "rolled back") {
		t.Errorf("the reason is not printed: %v\n%s", err, out)
	}
}

func TestPostCheckRollsBackWhenDoctorBreaks(t *testing.T) {
	cases := map[string]doctorReply{
		"does not start": {err: errors.New("exec format error")},
		"crash code":     {code: 139},
		"usage code":     {code: 3, out: []byte("usage")},
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, linux)
			withDoctor(f, doctorReply{out: report("a=ok")}, reply)
			if _, err := f.run("--yes"); !errors.Is(err, ErrPostCheck) {
				t.Fatalf("err = %v", err)
			}
			if f.targetContent() != oldBinary {
				t.Fatal("not rolled back")
			}
		})
	}
}

func TestPostCheckWarningOnlyPrints(t *testing.T) {
	f := newFixture(t, linux)
	withDoctor(f, doctorReply{out: report("a=ok")}, doctorReply{out: report("a=ok", "update=warn"), code: 1})
	out, err := f.run("--yes")
	if err != nil || f.targetContent() != newBinary {
		t.Fatalf("err=%v target=%q", err, f.targetContent())
	}
	if !strings.Contains(out, "doctor: 1 warning (update), run zaslon doctor") {
		t.Errorf("no warning printed:\n%s", out)
	}
}

func TestPostCheckKeepsAnInheritedFailure(t *testing.T) {
	f := newFixture(t, linux)
	same := doctorReply{out: report("claude=fail", "a=ok"), code: 2}
	withDoctor(f, same, same)
	out, err := f.run("--yes")
	if err != nil || f.targetContent() != newBinary {
		t.Fatalf("err=%v target=%q", err, f.targetContent())
	}
	if !strings.Contains(out, "doctor: 1 failure as before (claude)") {
		t.Errorf("inherited failure not reported:\n%s", out)
	}
}

func TestPostCheckRollsBackOnlyTheNewOfSeveralFailures(t *testing.T) {
	f := newFixture(t, linux)
	withDoctor(f,
		doctorReply{out: report("claude=fail"), code: 2},
		doctorReply{out: report("claude=fail", "hook=fail"), code: 2})
	_, err := f.run("--yes")
	var re *RenderedError
	if !errors.As(err, &re) || !strings.Contains(re.Text, "hook") || strings.Contains(re.Text, "claude") {
		t.Fatalf("err = %v", err)
	}
}

func TestPostCheckWithoutABaselineOnlyReports(t *testing.T) {
	// The previous binary has no doctor, so nothing proves the failure is new.
	f := newFixture(t, linux)
	withDoctor(f, doctorReply{out: []byte("unknown command"), code: 2},
		doctorReply{out: report("hook=fail"), code: 2})
	out, err := f.run("--yes")
	if err != nil || f.targetContent() != newBinary || !strings.Contains(out, "doctor: 1 failure as before (hook)") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestPostCheckDisabled(t *testing.T) {
	f := newFixture(t, linux)
	f.cfg.PostInstall.Enabled = false
	withDoctor(f, doctorReply{out: report("a=ok")}, doctorReply{out: report("a=fail"), code: 2})
	out, err := f.run("--yes")
	if err != nil || f.targetContent() != newBinary || strings.Contains(out, "doctor:") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	for _, c := range f.runner.calls {
		if strings.Contains(c, "doctor") {
			t.Errorf("doctor ran although disabled: %s", c)
		}
	}
}

func TestPostCheckRollbackFailureIsReported(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX permission bits")
	}
	f := newFixture(t, linux)
	withDoctor(f, doctorReply{out: report("a=ok")}, doctorReply{out: report("a=fail"), code: 2})
	normal := f.runner.fn
	f.runner.fn = func(path string, args []string) ([]byte, error) {
		if len(args) > 0 && args[0] == "doctor" && strings.HasSuffix(path, "zaslon") {
			if data, _ := os.ReadFile(path); string(data) == newBinary {
				_ = os.Remove(path + f.cfg.Install.BackupSuffix) // the backup vanishes
			}
		}
		return normal(path, args)
	}
	_, err := f.run("--yes")
	if !errors.Is(err, ErrPostCheck) || !strings.Contains(err.Error(), "by hand") || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("err = %v", err)
	}
}

func TestProbeUnits(t *testing.T) {
	p := PostChecker{Cfg: PostInstall{FailureExit: 2, WarningExit: 1}}
	ok := DoctorRun{Ran: true, Parsed: true}
	for name, tc := range map[string]struct {
		before, after DoctorRun
		want          bool
	}{
		"clean":                    {ok, ok, false},
		"warning":                  {ok, DoctorRun{Ran: true, Exit: 1, Parsed: true, Warned: []string{"w"}}, false},
		"new failure":              {ok, DoctorRun{Ran: true, Exit: 2, Parsed: true, Failed: []string{"x"}}, true},
		"failure without report":   {ok, DoctorRun{Ran: true, Exit: 2}, true},
		"did not run":              {ok, DoctorRun{Detail: "boom"}, true},
		"same failure":             {DoctorRun{Ran: true, Exit: 2, Parsed: true, Failed: []string{"x"}}, DoctorRun{Ran: true, Exit: 2, Parsed: true, Failed: []string{"x"}}, false},
		"unparsed baseline":        {DoctorRun{Ran: true, Exit: 2}, DoctorRun{Ran: true, Exit: 2, Parsed: true, Failed: []string{"x"}}, false},
		"both broke, no ids":       {DoctorRun{Ran: true, Exit: 2, Parsed: true}, DoctorRun{Ran: true, Exit: 2, Parsed: true}, false},
		"baseline did not run too": {DoctorRun{Detail: "x"}, DoctorRun{Detail: "x"}, false},
	} {
		if got := len(p.Regression(tc.before, tc.after)) > 0; got != tc.want {
			t.Errorf("%s: regression = %v, want %v", name, got, tc.want)
		}
	}
}

func TestReadReport(t *testing.T) {
	failed, warned, ok := readReport([]byte("note: starting\n" + string(report("a=fail", "b=WARN", "c=ok"))))
	if !ok || len(failed) != 1 || failed[0] != "a" || len(warned) != 1 || warned[0] != "b" {
		t.Errorf("got %v %v %v", failed, warned, ok)
	}
	for _, bad := range []string{"", "no json", "{", `{"results": 3}`} {
		if _, _, ok := readReport([]byte(bad)); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestPostInstallValidation(t *testing.T) {
	good := string(defaultsYAML)
	for name, doc := range map[string]string{
		"no args":      strings.Replace(good, "args: [doctor, --json]", "args: []", 1),
		"zero timeout": strings.Replace(good, "timeout: 30s", "timeout: 0s", 1),
		"same codes":   strings.Replace(good, "warning_exit_code: 1", "warning_exit_code: 2", 1),
		"no fail code": strings.Replace(good, "failure_exit_code: 2", "failure_exit_code: 0", 1),
	} {
		if _, err := ParseConfig([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	off := strings.Replace(strings.Replace(good, "enabled: true", "enabled: false", 1), "args: [doctor, --json]", "args: []", 1)
	if _, err := ParseConfig([]byte(off)); err != nil {
		t.Errorf("a disabled check needs no data: %v", err)
	}
}
