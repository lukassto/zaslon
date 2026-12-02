package secrets

import "sync"

// lazy holds a value that is built on first use, exactly once, together with
// the error of building it. It is a field of the Redactor, never a global, so
// every Redactor pays only for the parts it uses.
type lazy[T any] struct {
	once sync.Once
	val  T
	err  error
}

func (l *lazy[T]) get(build func() (T, error)) (T, error) {
	l.once.Do(func() { l.val, l.err = build() })
	return l.val, l.err
}
