package presence

import "context"

// Fake is a provider for tests. It answers from a script and records the
// actions it was asked about, so no test ever shows a real prompt.
type Fake struct {
	Result Result
	Why    string
	Asked  *[]Action
	// NotInstalled makes the fake report through Prober that it cannot be used
	// on this machine.
	NotInstalled bool
}

// Available reports whether the fake counts as installed.
func (f Fake) Available(context.Context) bool { return !f.NotInstalled }

// Check records the action and returns the scripted answer.
func (f Fake) Check(_ context.Context, a Action) (Result, string) {
	if f.Asked != nil {
		*f.Asked = append(*f.Asked, a)
	}
	why := f.Why
	if why == "" {
		why = "fake"
	}
	return f.Result, why
}
