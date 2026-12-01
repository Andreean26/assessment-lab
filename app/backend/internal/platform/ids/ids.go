// Package ids generates application-side UUIDv7 identifiers (RFC 9562).
package ids

import "github.com/google/uuid"

// New returns a time-ordered UUIDv7. It panics only if the system entropy
// source fails, which is unrecoverable for request processing.
func New() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		panic("ids: generate uuidv7: " + err.Error())
	}
	return id
}

// NewString is a convenience wrapper for JSON and SQL text parameters.
func NewString() string { return New().String() }

// Parse accepts a canonical UUID; the bool avoids leaking parse errors.
func Parse(s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}
