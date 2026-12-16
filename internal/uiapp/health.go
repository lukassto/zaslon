package uiapp

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uilog"
)

// doctorArgs runs the doctor for the dashboard. The texts come as message ids
// with their parameters, so that rewordChecks can word them in the language of
// the request without the doctor knowing any language.
func doctorArgs() []string { return []string{"doctor", "--json", "--message-ids"} }

// parseDoctor reads `zaslon doctor --json`. A document that does not parse is no checks.
func parseDoctor(raw []byte) []uiapi.Check {
	var doc struct {
		Results []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Detail string `json:"detail"`
			Fix    string `json:"fix"`
		} `json:"results"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return []uiapi.Check{}
	}
	out := make([]uiapi.Check, 0, len(doc.Results))
	for _, r := range doc.Results {
		out = append(out, uiapi.Check{ID: r.ID, Status: strings.ToLower(r.Status), Message: r.Detail, Fix: r.Fix})
	}
	return out
}

// checks runs the doctor and reads its results.
func (b *Backend) checks(ctx context.Context) ([]uiapi.Check, error) {
	res, err := b.run(ctx, Cmd{Args: doctorArgs()})
	if err != nil {
		return nil, err
	}
	return b.rewordChecks(b.msgFor(ctx), parseDoctor(res.Stdout)), nil
}

// rewordChecks words the details and fixes of the doctor in the language of
// the request. The ids and statuses are codes and stay as they are. Every
// text arrives as message ids with parameters and is worded from the language
// table, in English where the table lacks the id. The fix is then split into
// the command and its sentence, see [splitFix].
func (b *Backend) rewordChecks(msg messages.Messages, checks []uiapi.Check) []uiapi.Check {
	lookup := b.checkTemplates(msg)
	for i := range checks {
		checks[i].Message = doctor.Decode(checks[i].Message, lookup)
		checks[i].Fix, checks[i].FixNote = splitFix(doctor.Decode(checks[i].Fix, lookup))
	}
	return checks
}

// checkTemplates finds the template of a message id of the doctor. The host
// checks keep theirs in the doctor and the language files under health.<id>.
// The checks of Zaslon itself (and the error frames they use) are keys of the
// message catalogue: their English comes from the configured catalogue and a
// language answers under the key itself. A text a language lacks is English.
func (b *Backend) checkTemplates(msg messages.Messages) func(string) (string, bool) {
	tr, _ := msg.(messages.Translator)
	english, _ := b.deps.Msg.(interface{ Template(string) (string, bool) })
	return func(id string) (string, bool) {
		if !strings.HasPrefix(id, "doctor.") && !strings.HasPrefix(id, "cli.") {
			if tr == nil {
				return "", false
			}
			return tr.Translation(messages.HealthKey(id))
		}
		if tr != nil {
			if s, ok := tr.Translation(id); ok {
				return s, true
			}
		}
		if english == nil {
			return "", false
		}
		return english.Template(id)
	}
}

// Health runs the doctor and adds the index, the chain and the hook latency.
func (b *Backend) Health(ctx context.Context) (uiapi.Health, error) {
	checks, err := b.checks(ctx)
	if err != nil {
		return uiapi.Health{}, err
	}
	out := uiapi.Health{Checks: checks, Version: b.deps.Version, ZaslonVersion: b.deps.Version, Index: b.indexStatus(), Latency: b.latency(ctx)}
	for _, c := range out.Checks {
		switch c.Status {
		case "ok":
			out.Summary.OK++
		case "warn":
			out.Summary.Warn++
		default:
			out.Summary.Fail++
		}
	}
	out.Chain = uiapi.ChainReport{OK: out.Index.ChainOK, Entries: out.Index.Entries}
	if out.Index.ChainOK != nil && !*out.Index.ChainOK {
		out.Chain.Problem = out.Index.Message
	}
	return out, nil
}

// latency reads hook_ms values from the diagnostic log, in hourly buckets. The
// hook does not log its time, so without samples the figure comes from the
// probe of hookprobe.go.
func (b *Backend) latency(ctx context.Context) uiapi.Latency {
	out := uiapi.Latency{Series: []uiapi.LatencyPoint{}}
	// A log that cannot be read holds no samples; the probe still gives a figure.
	lines, _ := uilog.Tail(b.deps.LogCfg, b.deps.Paths.LogFile, b.deps.LogCfg.TailMaxLines, "debug")
	byHour := map[string][]float64{}
	var all []float64
	for _, l := range lines {
		v, ok := l.Fields["hook_ms"].(float64)
		if !ok || len(l.Time) < 13 {
			continue
		}
		all = append(all, v)
		byHour[l.Time[:13]] = append(byHour[l.Time[:13]], v)
	}
	if len(all) == 0 {
		all = b.probeHook(ctx)
	}
	out.Samples = len(all)
	out.P50Ms, out.P95Ms = pct(all, 0.5), pct(all, 0.95)
	keys := make([]string, 0, len(byHour))
	for k := range byHour {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out.Series = append(out.Series, uiapi.LatencyPoint{Time: k + ":00:00Z", P50Ms: pct(byHour[k], 0.5), P95Ms: pct(byHour[k], 0.95), Samples: len(byHour[k])})
	}
	return out
}

func pct(v []float64, p float64) *float64 {
	if len(v) == 0 {
		return nil
	}
	s := slices.Clone(v)
	sort.Float64s(s)
	x := s[int(float64(len(s)-1)*p)]
	return &x
}

// LogTail shows the tail of the diagnostic log.
func (b *Backend) LogTail(_ context.Context, q uiapi.Query) (uiapi.LogTail, error) {
	n, _ := strconv.Atoi(q["lines"])
	lines, err := uilog.Tail(b.deps.LogCfg, b.deps.Paths.LogFile, n, q["level"])
	if err != nil {
		return uiapi.LogTail{}, uiapi.Fail(uiapi.CodeBadRequest, "unknown level")
	}
	out := uiapi.LogTail{Lines: make([]uiapi.LogLine, 0, len(lines)), Path: b.deps.Paths.LogFile}
	for _, l := range lines {
		out.Lines = append(out.Lines, uiapi.LogLine{Time: l.Time, Level: l.Level, Component: l.Component, Event: l.Event, Fields: l.Fields})
	}
	return out, nil
}
