package writeauthority

import "time"

// Clock abstracts time for deterministic tests.
type Clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

// SystemClock returns UTC wall clock.
func SystemClock() Clock { return systemClock{} }

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t.UTC() }

// FixedClock returns a clock fixed at t (UTC).
func FixedClock(t time.Time) Clock { return fixedClock{t: t.UTC()} }
