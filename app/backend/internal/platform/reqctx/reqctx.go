// Package reqctx carries per-request correlation and identity values without
// introducing dependencies on the HTTP middleware packages.
package reqctx

import (
	"context"
	"net"
	"time"
)

type ctxKey int

const (
	requestIDKey ctxKey = iota
	clientIPKey
	userAgentKey
	principalKey
	candidateKey
)

// Principal is the authenticated internal user carried by the request context.
type Principal struct {
	UserID    string
	SessionID string
	Role      string
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func RequestID(ctx context.Context) string {
	v, _ := ctx.Value(requestIDKey).(string)
	return v
}

func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey, ip)
}

func ClientIP(ctx context.Context) string {
	v, _ := ctx.Value(clientIPKey).(string)
	return v
}

// WithRemoteIP stores the direct peer address separately from the resolved
// client IP so middleware can distinguish trusted proxy hops.
func WithUserAgent(ctx context.Context, ua string) context.Context {
	return context.WithValue(ctx, userAgentKey, ua)
}

func UserAgent(ctx context.Context) string {
	v, _ := ctx.Value(userAgentKey).(string)
	return v
}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey).(Principal)
	return p, ok
}

// Candidate is the authenticated portal candidate carried by the request
// context. Candidate sessions never carry a Back Office principal.
type Candidate struct {
	CandidateID string
	SessionID   string
	Email       string
	ExpiresAt   time.Time
}

func WithCandidate(ctx context.Context, c Candidate) context.Context {
	return context.WithValue(ctx, candidateKey, c)
}

func CandidateFrom(ctx context.Context) (Candidate, bool) {
	c, ok := ctx.Value(candidateKey).(Candidate)
	return c, ok
}

// SplitHostPort is a small helper shared by middleware and tests.
func SplitHostPort(remote string) string {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return remote
	}
	return host
}
