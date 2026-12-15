package shell

// kind says what the analysis knows about a variable.
type kind uint8

const (
	// kindUnknown means the value depends on something we cannot see: the
	// environment, a conditional assignment, input read at run time.
	kindUnknown kind = iota
	// kindKnown means the variable holds a literal value on every path.
	kindKnown
	// kindUnset means the line unset the variable explicitly.
	kindUnset
	// kindGlob means the variable holds one of the files a glob pattern
	// matches, as the variable of a for loop over a glob does. The value is the
	// pattern: an operand built from it is judged like the glob itself, and a
	// command word built from it stays unknown.
	kindGlob
)

// value is what a scope remembers about one variable.
type value struct {
	s    string
	kind kind
}

// scope tracks variable assignments within the command line. Subshells,
// pipeline elements and command substitutions get a child scope, because
// their assignments do not reach the parent. A scope that is opaque answers
// "unknown" for every variable it did not set itself: function bodies run
// later, with whatever the variables hold by then, and child processes
// (bash -c) only see the exported environment.
type scope struct {
	parent *scope
	vars   map[string]value
	opaque bool
	// log is shared by a scope and its children and is nil in a scope of
	// another process, whose writes never reach this one.
	log *writeLog
}

func newScope(parent *scope, opaque bool) *scope {
	sc := &scope{parent: parent, vars: map[string]value{}, opaque: opaque}
	if parent != nil {
		sc.log = parent.log
	}
	return sc
}

// lookup returns what is known about name. A variable that no scope on the
// way up has seen is unknown, not unset: the environment may define it.
func (s *scope) lookup(name string) value {
	for sc := s; sc != nil; sc = sc.parent {
		if v, ok := sc.vars[name]; ok {
			return v
		}
		if sc.opaque {
			return value{}
		}
	}
	return value{}
}

// set records an assignment. A conditional assignment (inside if, loops,
// after && or ||, in a function) only makes the value unknown, because on
// other paths the old value stays.
func (s *scope) set(name string, v value, conditional bool) {
	if conditional {
		v = value{}
	}
	if s.log != nil {
		s.log.writes[name]++
	}
	s.vars[name] = v
}

// forget makes every variable unknown. eval and source can assign anything.
func (s *scope) forget() {
	if s.log != nil {
		s.log.forgot = true
	}
	clear(s.vars)
	s.opaque = true
}
