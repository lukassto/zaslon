package replay

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ErrNoFiles is returned when no transcript file was found.
var ErrNoFiles = errors.New("no transcript files found")

// Run replays every transcript and returns the report. It reads files one
// line at a time, so memory use depends on the limits, not on the history.
func Run(ctx context.Context, o Options) (Report, error) {
	if o.Primary == nil || o.FS == nil || o.Redact == nil || len(o.Formats) == 0 {
		return Report{}, errors.New("replay: Primary, FS, Redact and Formats are required")
	}
	if o.Top <= 0 {
		o.Top = o.Config.Limits.DefaultTop
	}
	if o.Agent == "" {
		o.Agent = "auto"
	}
	srcs, err := discover(o)
	if err != nil {
		return Report{}, fmt.Errorf("replay: %w", err)
	}
	if len(srcs) == 0 {
		return Report{}, ErrNoFiles
	}
	agg := newAggregator(o.Config, o.Redact, o.Compare != nil)
	sessions, skipped, err := replayAll(ctx, o, agg, srcs)
	if err != nil {
		return Report{}, err
	}
	return agg.report(o.Agent, len(srcs), sessions, skipped, o.Top), nil
}

// replayAll replays the files in order. An unreadable file counts as one
// skipped line and the rest still counts.
func replayAll(ctx context.Context, o Options, agg *aggregator, srcs []source) (sessions, skipped int, err error) {
	for _, s := range srcs {
		if err := ctx.Err(); err != nil {
			return 0, 0, fmt.Errorf("replay: %w", err)
		}
		f := fileRun{o: o, agg: agg, src: s}
		n, sk, ferr := f.run(ctx)
		if ferr != nil {
			skipped++
			continue
		}
		skipped += sk
		if n > 0 {
			sessions++
		}
	}
	return sessions, skipped, nil
}

// fileRun replays one file as one session.
type fileRun struct {
	o       Options
	agg     *aggregator
	src     source
	primary Session
	second  Session
	project string
	pending map[string]Call
	calls   int
}

// run returns the number of calls counted and the number of skipped lines.
func (f *fileRun) run(ctx context.Context) (int, int, error) {
	r, err := f.o.FS.Open(f.src.path)
	if err != nil {
		return 0, 0, fmt.Errorf("open: %w", err)
	}
	defer func() { _ = r.Close() }()
	f.primary = f.o.Primary.Begin()
	if f.o.Compare != nil {
		f.second = f.o.Compare.Begin()
	}
	f.pending = map[string]Call{}
	parser := f.src.format.New()
	skipped, err := scanLines(r, f.o.Config.Limits.MaxLineBytes, func(line []byte) bool {
		for _, ev := range parser.Decode(line) {
			f.handle(ctx, ev)
		}
		return ctx.Err() == nil
	})
	return f.calls, skipped, err
}

func (f *fileRun) handle(ctx context.Context, ev Event) {
	if ev.Kind == EventResult {
		f.result(ctx, ev)
		return
	}
	if f.project == "" {
		f.project = ev.Cwd
	}
	c := Call{Tool: ev.Tool, Cwd: ev.Cwd, Project: f.project, Input: ev.Input}
	d := f.primary.Pre(ctx, c)
	var second *Decision
	if f.second != nil {
		x := f.second.Pre(ctx, c)
		second = &x
	}
	// Every call is judged, even one outside the filters, because an earlier
	// call can taint the session for the later ones. Only counting is filtered.
	if f.wanted(ev) {
		f.agg.add(c, d, second)
		f.calls++
	}
	if ev.ID != "" && len(f.pending) < f.o.Config.Limits.MaxPending {
		f.pending[ev.ID] = c
	}
}

func (f *fileRun) result(ctx context.Context, ev Event) {
	c, ok := f.pending[ev.ID]
	if !ok {
		return
	}
	delete(f.pending, ev.ID)
	out := ev.Output
	if limit := f.o.Config.Limits.MaxOutputBytes; len(out) > limit {
		out = out[:limit]
	}
	f.primary.Post(ctx, c, out)
	if f.second != nil {
		f.second.Post(ctx, c, out)
	}
}

func (f *fileRun) wanted(ev Event) bool {
	if !f.o.Since.IsZero() && !ev.At.IsZero() && ev.At.Before(f.o.Since) {
		return false
	}
	return f.o.Project == "" || within(ev.Cwd, f.o.Project)
}

// within reports whether dir is root or lies below it.
func within(dir, root string) bool {
	dir, root = filepath.Clean(dir), filepath.Clean(root)
	return dir == root || strings.HasPrefix(dir, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator))
}
