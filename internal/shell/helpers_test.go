package shell

import "sync"

var (
	testOnce     sync.Once
	testInstance *Analyzer
	errTestLoad  error
)

// sharedAnalyzer returns one default Analyzer for all tests, so they do not
// reload the data for every command line.
func sharedAnalyzer() *Analyzer {
	testOnce.Do(func() { testInstance, errTestLoad = New(Options{}) })
	if errTestLoad != nil {
		panic(errTestLoad)
	}
	return testInstance
}

// analyze runs the shared default Analyzer.
func analyze(src string) Analysis { return sharedAnalyzer().Analyze(src) }

// testLimits returns the default limits.
func testLimits() Limits { return sharedAnalyzer().Limits() }
