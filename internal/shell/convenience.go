package shell

// Analyze is the one-call form of [Analyzer.Analyze]. It builds a default
// Analyzer for every call, because the package keeps no global state, and that
// costs far more than the analysis itself. A process that analyses more than
// one command line should build an Analyzer with [New] once and keep it.
//
// When the embedded data cannot be loaded, which a test rules out for the
// shipped files, the result is Unparseable and Dynamic, so a caller asks.
func Analyze(src string) Analysis {
	a, err := New(Options{})
	if err != nil {
		return failClosed(err)
	}
	return a.Analyze(src)
}
