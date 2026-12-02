package policy

import (
	"path"
	"strings"
)

// CanaryHit says that a decoy value appeared in a text. It names the decoy by
// its short hash reference and never carries the value.
type CanaryHit struct {
	// Ref is the short reference such as canary:ab12cd34.
	Ref string
	// Kind is the decoy kind, for example aws-credentials.
	Kind string
	// Form is the encoding the value was found in: plain, base64, base64url or hex.
	Form string
}

// CanaryChecker is the canary registry as the engine needs it. It is defined
// here, where it is consumed, so that policy does not depend on the canary
// package: the app layer adapts one snapshot of the registry to it. An
// implementation is loaded once per hook call.
type CanaryChecker interface {
	// Check reports whether an absolute path is a registered decoy file and
	// returns the reference of that decoy.
	Check(absPath string) (ref string, ok bool)
	// Match finds decoy values in a text, in plain form and in the encodings
	// the registry knows.
	Match(text string) []CanaryHit
	// Unreadable is true when the registry exists but could not be read in
	// full. Check and Match still work on the part that was readable.
	Unreadable() bool
}

// callAwareHealth lets the stand-in used for rule examples decide the
// registry health per example, because the examples cannot change the
// engine's checker.
type callAwareHealth interface {
	unreadableFor(c *Call) bool
}

// registryUnreadable reports the health of the registry for one call.
func registryUnreadable(u *unit) bool {
	if u.canary == nil {
		return false
	}
	if h, ok := u.canary.(callAwareHealth); ok {
		return h.unreadableFor(u.call)
	}
	return u.canary.Unreadable()
}

// callText joins everything in a call that can carry a decoy value: the
// command, the URL, the paths and every string of the raw tool input. The
// fields are joined with newlines, which the split view of the matcher
// removes, so a value cut over two fields is still found.
func callText(c *Call, maxBytes int) string {
	var b strings.Builder
	add := func(s string) {
		if s == "" || b.Len() >= maxBytes {
			return
		}
		b.WriteString(s)
		b.WriteByte('\n')
	}
	add(c.Command)
	add(c.URL)
	for _, p := range c.Paths {
		add(p)
	}
	walkStrings(c.Input, 0, add)
	return b.String()
}

// maxInputDepth bounds the nesting of a tool input that is walked.
const maxInputDepth = 8

// walkStrings calls fn for every string in v, keys in no particular order
// being harmless because the text is only searched.
func walkStrings(v any, depth int, fn func(string)) {
	if depth > maxInputDepth {
		return
	}
	switch t := v.(type) {
	case string:
		fn(t)
	case []any:
		for _, item := range t {
			walkStrings(item, depth+1, fn)
		}
	case map[string]any:
		for k, item := range t {
			fn(k)
			walkStrings(item, depth+1, fn)
		}
	}
}

// exampleCanary is the registry the inline examples of the canary rules run
// against. Its decoy paths and markers come from the example environment of
// the defaults, so no value that looks like a secret lives in the code.
type exampleCanary struct {
	paths   []string
	markers []string
	probe   string
}

func newExampleCanary(env ExampleEnv) exampleCanary {
	return exampleCanary{paths: env.CanaryPaths, markers: env.CanaryMarkers, probe: env.CanaryUnreadableWord}
}

// Check implements [CanaryChecker].
func (x exampleCanary) Check(p string) (string, bool) {
	p = path.Clean(p)
	for _, d := range x.paths {
		if p == d {
			return exampleRef, true
		}
	}
	return "", false
}

// Match implements [CanaryChecker]. It finds a marker as written or after
// whitespace and quotes were removed, which is enough for the examples.
func (x exampleCanary) Match(text string) []CanaryHit {
	flat := strings.NewReplacer(" ", "", "\t", "", "\n", "", `"`, "", "'", "").Replace(text)
	for _, m := range x.markers {
		if strings.Contains(flat, m) {
			return []CanaryHit{{Ref: exampleRef, Kind: "example", Form: "plain"}}
		}
	}
	return nil
}

// Unreadable implements [CanaryChecker]. The examples ask per call instead.
func (exampleCanary) Unreadable() bool { return false }

func (x exampleCanary) unreadableFor(c *Call) bool {
	return x.probe != "" && strings.Contains(c.Command, x.probe)
}

// exampleRef is the reference the example registry reports.
const exampleRef = "canary:example"
