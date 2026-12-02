package policy

import (
	"context"
	"strconv"
	"sync/atomic"

	"github.com/lukassto/zaslon/internal/ctxfacts"
)

// fakeContext answers probes from a map: "true", "false", a count, or
// "unknown". A fact the map does not name is known and false.
type fakeContext struct {
	vals  map[string]string
	calls atomic.Int32
	reqs  []ctxfacts.Request
}

func (f *fakeContext) Probe(_ context.Context, fact string, req ctxfacts.Request, _ ctxfacts.Settings) ctxfacts.Value {
	f.calls.Add(1)
	f.reqs = append(f.reqs, req)
	raw, ok := f.vals[fact]
	switch {
	case raw == "unknown":
		return ctxfacts.Value{}
	case !ok:
		return ctxfacts.Value{Known: true}
	}
	if n, err := strconv.Atoi(raw); err == nil {
		return ctxfacts.Value{Known: true, Num: n, Text: raw}
	}
	return ctxfacts.Value{Known: true, Bool: raw == "true", Text: "name-of-" + fact}
}
