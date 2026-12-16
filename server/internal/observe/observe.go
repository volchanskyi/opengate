// Package observe times a repository call and reports it to an observer.
package observe

import "time"

// Observer records the duration and success of a single repository call.
type Observer interface {
	Observe(operation string, duration time.Duration, ok bool)
}

// Call0 times fn, a call with no result, and reports it to o under op.
func Call0(o Observer, op string, fn func() error) error {
	start := time.Now()
	err := fn()
	o.Observe(op, time.Since(start), err == nil)
	return err
}

// Call times fn, a call with one result, and reports it to o under op.
func Call[T any](o Observer, op string, fn func() (T, error)) (T, error) {
	start := time.Now()
	v, err := fn()
	o.Observe(op, time.Since(start), err == nil)
	return v, err
}
