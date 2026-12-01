// Package clock centralises time access so business rules are testable.
package clock

import "time"

// Clock supplies the current time. Storage is always UTC.
type Clock interface {
	Now() time.Time
}

// System is the production clock.
type System struct{}

func (System) Now() time.Time { return time.Now().UTC() }

// Fixed is a deterministic clock for unit tests.
type Fixed struct{ T time.Time }

func (f Fixed) Now() time.Time { return f.T.UTC() }

// Advance returns a new fixed clock moved by d.
func (f Fixed) Advance(d time.Duration) Fixed { return Fixed{T: f.T.Add(d)} }
