// Package sandbox builds and executes docker CLI commands for untrusted code.
package sandbox

import (
	"bytes"
	"unicode/utf8"
)

// CappedBuffer keeps at most limit bytes and records whether more arrived.
// Write always reports success for the bytes it could not keep so a chatty
// child process is never blocked on a full pipe.
type CappedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

// NewCappedBuffer returns a buffer that keeps at most limit bytes.
func NewCappedBuffer(limit int) *CappedBuffer {
	if limit < 0 {
		limit = 0
	}
	return &CappedBuffer{limit: limit}
}

func (b *CappedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len() >= b.limit {
		if len(p) > 0 {
			b.truncated = true
		}
		return len(p), nil
	}
	remaining := b.limit - b.buf.Len()
	if len(p) <= remaining {
		b.buf.Write(p)
		return len(p), nil
	}
	b.buf.Write(p[:remaining])
	b.truncated = true
	return len(p), nil
}

// Bytes returns the retained bytes.
func (b *CappedBuffer) Bytes() []byte { return b.buf.Bytes() }

// Len returns the retained byte count.
func (b *CappedBuffer) Len() int { return b.buf.Len() }

// Truncated reports whether the producer wrote more than the limit.
func (b *CappedBuffer) Truncated() bool { return b.truncated }

// Preview returns at most limit bytes of b, cut on a UTF-8 boundary so the
// value stored in JSON is always valid text.
func Preview(b []byte, limit int) string {
	if limit < 0 {
		limit = 0
	}
	if len(b) <= limit {
		return string(b)
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(b[cut]) {
		cut--
	}
	return string(b[:cut])
}
