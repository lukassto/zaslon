package secrets

import (
	"fmt"
	"regexp"
	"sync"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// rule is the runtime form of a data rule: compiled lazily and exactly once.
// Compiling all rules costs tens of milliseconds, while a typical tool output
// passes the keyword prefilter for only a handful of them, so paying per rule
// on demand keeps the common case cheap.
type rule struct {
	def  *spec.Rule
	prio int
	post postFunc

	once  sync.Once
	re    *regexp.Regexp
	allow []compiledAllow
	err   error
}

// compile prepares the regex and the allowlists on first use. An error is
// remembered and makes every scan of the rule fail closed, see scanRule.
func (r *rule) compile() (*regexp.Regexp, error) {
	r.once.Do(func() {
		re, err := regexp.Compile(r.def.Pattern)
		if err != nil {
			r.err = fmt.Errorf("rule %q: %w", r.def.ID, err)
			return
		}
		allow, err := compileAllows(r.def.Allow)
		if err != nil {
			r.err = fmt.Errorf("rule %q: %w", r.def.ID, err)
			return
		}
		r.re, r.allow = re, allow
	})
	return r.re, r.err
}
