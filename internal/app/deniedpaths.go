package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/policy"
)

// Names and limits of the denied path record. A denial of one tool must not be
// a silent way to the same change through another tool: the paths a denied call
// touched are remembered for a while, and a file tool that wants one of them
// asks.
const (
	// ruleDeniedPathFollowup is the rule id of the ask for a file tool call on
	// a path that a denied call touched.
	ruleDeniedPathFollowup = "zaslon.denied-path-followup"
	// ruleDeniedPathUnavailable is the rule id of the ask for a file tool call
	// when the record exists but cannot be read.
	ruleDeniedPathUnavailable = "zaslon.denied-path-record-unavailable"
	// deniedPathsSuffix is the per-session file of the record. The taint store
	// must list it as a sidecar suffix, which is how a session cleanup removes
	// it, and selfprotect lists it as guard state.
	deniedPathsSuffix = ".denied.json"
	// deniedPathsVersion is the format version of the record.
	deniedPathsVersion = 1
	// maxDeniedPaths bounds the paths kept per session. The oldest go first.
	maxDeniedPaths = 200
	// maxDeniedPathBytes bounds one remembered path. A longer one cannot name a
	// real file, and a file tool call with such a path is judged by the rules.
	maxDeniedPathBytes = 4096
)

// DeniedPaths switches the denied path record on. Nil in [Deps] means off.
type DeniedPaths struct {
	// Window is how long a path stays in the record, taint.denied_path_window.
	Window time.Duration
	// Now is the clock. Tests pass a fake.
	Now func() time.Time
}

// deniedRecord is the content of the per-session file.
type deniedRecord struct {
	Version int           `json:"version"`
	Entries []deniedEntry `json:"entries"`
}

// deniedEntry is one remembered path and the Unix second of the denial.
type deniedEntry struct {
	Path string `json:"path"`
	At   int64  `json:"at"`
}

var errDeniedRecord = errors.New("app: the denied path record is damaged")

// parseDeniedRecord reads the file. Anything that this build did not write is
// an error, because a record that cannot be trusted must not read as "nothing
// was denied".
func parseDeniedRecord(data []byte) (deniedRecord, error) {
	var rec deniedRecord
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil || dec.More() {
		return deniedRecord{}, errDeniedRecord
	}
	if rec.Version != deniedPathsVersion || len(rec.Entries) > maxDeniedPaths {
		return deniedRecord{}, errDeniedRecord
	}
	for _, e := range rec.Entries {
		if e.Path == "" || len(e.Path) > maxDeniedPathBytes || e.At <= 0 {
			return deniedRecord{}, errDeniedRecord
		}
	}
	return rec, nil
}

// live says whether an entry still counts. A time in the future (a clock that
// went back) counts, which is the stricter side.
func (d *DeniedPaths) live(e deniedEntry, now time.Time) bool {
	return now.Sub(time.Unix(e.At, 0)) < d.Window
}

// deniedPathFiles returns the session file store when the record is on and
// the store can hold it.
func (e *Evaluator) deniedPathFiles() (SessionFiles, bool) {
	if e.d.DeniedPaths == nil || e.d.DeniedPaths.Window <= 0 || e.d.DeniedPaths.Now == nil {
		return nil, false
	}
	files, ok := e.d.Taint.(SessionFiles)
	return files, ok
}

// deniedPathGuard raises an allow of a file tool to an ask when the path was
// touched by a call that was denied in this session during the window. It runs
// after approvals and releases, so neither lowers it: the person who decided
// about one command did not decide about the same change through an editor.
// A record that cannot be read asks too, and a missing one means nothing was
// denied. A call that is already an ask or a deny keeps its answer.
func (e *Evaluator) deniedPathGuard(tool, session string, call policy.Call, d policy.Decision) policy.Decision {
	if d.Verdict != policy.Allow || session == "" {
		return d
	}
	if _, _, ok := fileTool(tool); !ok || len(call.Paths) == 0 {
		return d
	}
	files, ok := e.deniedPathFiles()
	if !ok {
		return d
	}
	data, err := files.ReadSidecar(session, deniedPathsSuffix)
	if err == nil && data == nil {
		return d
	}
	if err == nil {
		var rec deniedRecord
		if rec, err = parseDeniedRecord(data); err == nil {
			return e.matchDenied(rec, tool, call, d)
		}
	}
	e.report(err)
	return policy.Decision{
		Verdict: policy.Ask, RuleID: ruleDeniedPathUnavailable,
		Reason:        e.d.Msg.Text("app.denied_path.unavailable", "tool", tool),
		FixSuggestion: e.d.Msg.Text("app.denied_path.unavailable_fix"),
	}
}

// matchDenied compares the paths of the call with the live entries. The
// comparison ignores case, because the common file systems of a laptop do, and
// an extra ask is the safe error.
func (e *Evaluator) matchDenied(rec deniedRecord, tool string, call policy.Call, d policy.Decision) policy.Decision {
	dp := e.d.DeniedPaths
	now := dp.Now()
	for _, ent := range rec.Entries {
		if !dp.live(ent, now) {
			continue
		}
		for _, p := range call.Paths {
			if strings.EqualFold(p, ent.Path) {
				return policy.Decision{
					Verdict: policy.Ask, RuleID: ruleDeniedPathFollowup,
					Reason:        e.d.Msg.Text("app.denied_path.followup", "tool", tool),
					Message:       e.d.Msg.Text("app.denied_path.followup_message", "tool", tool),
					FixSuggestion: e.d.Msg.Text("app.denied_path.followup_fix", "window", dp.Window.String()),
				}
			}
		}
	}
	return d
}

// recordDenied remembers the paths of a call that was denied. A command line
// gives the literal paths its footprint names, a file tool gives its own path.
// A path that only resolves at run time cannot be remembered, which the
// footprint reports as unknown and the docs list as a limit. A failure is
// reported and changes nothing: the call is denied either way.
func (e *Evaluator) recordDenied(session string, call policy.Call, d policy.Decision) {
	if d.Verdict != policy.Deny || session == "" {
		return
	}
	files, ok := e.deniedPathFiles()
	if !ok {
		return
	}
	paths := e.touchedPaths(call)
	if len(paths) == 0 {
		return
	}
	now := e.d.DeniedPaths.Now()
	e.report(files.UpdateSidecar(session, deniedPathsSuffix, func(old []byte) ([]byte, error) {
		var rec deniedRecord
		if old != nil {
			var err error
			// A damaged record stays as it is: file tools keep asking, which is
			// the stricter side, and the person can clear the session.
			if rec, err = parseDeniedRecord(old); err != nil {
				return nil, err
			}
		}
		rec.Version = deniedPathsVersion
		rec.Entries = mergeDenied(rec.Entries, paths, now, e.d.DeniedPaths)
		return json.Marshal(rec)
	}))
}

// touchedPaths lists the paths a denied call touches, each in every form the
// guard checks.
func (e *Evaluator) touchedPaths(call policy.Call) []string {
	var out []string
	if call.Command != "" {
		fp, ok := e.d.Judge.(Footprinter)
		if !ok {
			return nil
		}
		for _, forms := range fp.Footprint(call).Touched {
			out = append(out, forms...)
		}
	} else {
		out = append(out, call.Paths...)
	}
	return slices.DeleteFunc(out, func(p string) bool { return p == "" || len(p) > maxDeniedPathBytes })
}

// mergeDenied adds the paths with the time of the denial, drops entries that
// left the window and keeps the newest maxDeniedPaths. A path that is already
// there only gets a new time.
func mergeDenied(old []deniedEntry, paths []string, now time.Time, dp *DeniedPaths) []deniedEntry {
	at := now.Unix()
	out := make([]deniedEntry, 0, len(old)+len(paths))
	for _, e := range old {
		if dp.live(e, now) && !slices.Contains(paths, e.Path) {
			out = append(out, e)
		}
	}
	seen := map[string]bool{}
	for _, p := range paths {
		if !seen[p] {
			seen[p] = true
			out = append(out, deniedEntry{Path: p, At: at})
		}
	}
	if len(out) > maxDeniedPaths {
		out = out[len(out)-maxDeniedPaths:]
	}
	return out
}
