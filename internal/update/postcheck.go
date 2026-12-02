package update

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// exitCoder is what an exec error offers. Declaring it here keeps the check
// testable with plain fakes and independent of os/exec.
type exitCoder interface{ ExitCode() int }

// statusFail and statusWarn are the status words of `zaslon doctor --json`.
const (
	statusFail = "fail"
	statusWarn = "warn"
)

// PostInstall configures the check that runs the new binary's doctor after the
// binary was replaced. The doctor of the previous binary runs once before, so
// only a failure that the previous version did not have counts.
type PostInstall struct {
	Enabled bool `yaml:"enabled"`
	// Args make the binary print its doctor report as JSON.
	Args    []string      `yaml:"args"`
	Timeout time.Duration `yaml:"timeout"`
	// FailureExit and WarningExit are the exit codes of doctor for failures and
	// warnings. Any other non-zero code means doctor itself broke.
	FailureExit int `yaml:"failure_exit_code"`
	WarningExit int `yaml:"warning_exit_code"`
}

// DoctorRun is the outcome of one doctor run.
type DoctorRun struct {
	// Ran is false when the process could not be started or did not finish.
	Ran  bool
	Exit int
	// Parsed is true when the JSON report could be read.
	Parsed bool
	Failed []string
	Warned []string
	// Detail says why a run that did not finish did not finish.
	Detail string
}

// PostChecker runs doctor of a binary through the injected Runner.
type PostChecker struct {
	Runner Runner
	Cfg    PostInstall
}

// Probe runs the doctor of the binary at path. It never fails: a run that
// cannot finish is described in the result.
func (p PostChecker) Probe(ctx context.Context, path string) DoctorRun {
	ctx, cancel := context.WithTimeout(ctx, p.Cfg.Timeout)
	defer cancel()
	out, err := p.Runner.Run(ctx, path, p.Cfg.Args)
	run := DoctorRun{Ran: true}
	if err != nil {
		var ec exitCoder
		if errors.As(err, &ec) {
			run.Exit = ec.ExitCode()
		} else {
			run.Ran, run.Exit, run.Detail = false, -1, err.Error()
		}
	}
	run.Failed, run.Warned, run.Parsed = readReport(out)
	return run
}

// failing reports whether the run found a problem that blocks use of the binary.
func (p PostChecker) failing(r DoctorRun) bool {
	return !r.Ran || (r.Exit != 0 && r.Exit != p.Cfg.WarningExit)
}

// Regression returns the reasons why after is worse than before, empty when it
// is not. A failure counts only when it is proven new: the previous binary ran
// and had no such failure. When the previous doctor could not be read, nothing
// is provable and the caller only reports.
func (p PostChecker) Regression(before, after DoctorRun) []string {
	if !p.failing(after) {
		return nil
	}
	if p.failing(before) && !before.Parsed {
		return nil
	}
	added := slices.DeleteFunc(slices.Clone(after.Failed), func(id string) bool { return slices.Contains(before.Failed, id) })
	switch {
	case len(added) > 0:
		return added
	case p.failing(before):
		return nil
	case !after.Ran:
		return []string{"doctor did not run: " + after.Detail}
	}
	return []string{"doctor exit code " + strconv.Itoa(after.Exit)}
}

// readReport extracts the failing and warning check ids from the JSON report.
// The output may carry text before the JSON, so the first brace starts it.
func readReport(out []byte) (failed, warned []string, ok bool) {
	start := bytes.IndexByte(out, '{')
	if start < 0 {
		return nil, nil, false
	}
	var rep struct {
		Results []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"results"`
	}
	if err := json.NewDecoder(bytes.NewReader(out[start:])).Decode(&rep); err != nil {
		return nil, nil, false
	}
	for _, r := range rep.Results {
		switch strings.ToLower(r.Status) {
		case statusFail:
			failed = append(failed, r.ID)
		case statusWarn:
			warned = append(warned, r.ID)
		}
	}
	return failed, warned, true
}

// PostResult tells the command what the check found after a successful update.
type PostResult struct {
	// Ran is true when the check ran at all.
	Ran bool
	// Warned are checks that warn in the new version.
	Warned []string
	// Inherited are failures that the previous version had as well.
	Inherited []string
}
