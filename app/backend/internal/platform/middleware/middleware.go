// Package middleware implements the documented global and route middleware
// chain. Order is fixed by the composition root in internal/app.
package middleware

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/rbac"
	"assessmentlab/internal/platform/reqctx"
)

// Chain applies middleware so that the first argument runs first.
func Chain(h http.Handler, mws ...func(http.Handler) http.Handler) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// RequestID honours a valid X-Request-ID or generates a UUIDv7.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if _, err := uuid.Parse(id); err != nil {
			id = newUUIDv7()
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(reqctx.WithRequestID(r.Context(), id)))
	})
}

// RealIP resolves the client IP from X-Forwarded-For only when the direct peer
// is a trusted proxy; spoofed headers from untrusted peers are ignored.
func RealIP(trusted []*net.IPNet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			peer := reqctx.SplitHostPort(r.RemoteAddr)
			clientIP := peer
			if isTrusted(peer, trusted) {
				if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
					clientIP = resolveForwarded(xff, trusted, peer)
				}
			}
			ctx := reqctx.WithClientIP(r.Context(), clientIP)
			ctx = reqctx.WithUserAgent(ctx, truncate(r.UserAgent(), 512))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func resolveForwarded(header string, trusted []*net.IPNet, peer string) string {
	parts := strings.Split(header, ",")
	// Walk right to left, skipping trusted proxies; the first untrusted hop is
	// the client.
	for i := len(parts) - 1; i >= 0; i-- {
		ip := strings.TrimSpace(parts[i])
		if net.ParseIP(ip) == nil {
			continue
		}
		if isTrusted(ip, trusted) {
			continue
		}
		return ip
	}
	return peer
}

func isTrusted(ip string, networks []*net.IPNet) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	for _, n := range networks {
		if n.Contains(parsed) {
			return true
		}
	}
	return false
}

// AccessLog writes one JSON line per request. Query strings and bodies are
// never logged.
func AccessLog(log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			fields := []zap.Field{
				zap.String("request_id", reqctx.RequestID(r.Context())),
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
				zap.Int("status", rec.status),
				zap.Int("bytes", rec.bytes),
				zap.Int64("duration_ms", time.Since(start).Milliseconds()),
				zap.String("client_ip", reqctx.ClientIP(r.Context())),
				zap.String("protocol", r.Proto),
			}
			if p, ok := reqctx.PrincipalFrom(r.Context()); ok {
				fields = append(fields, zap.String("user_id", p.UserID), zap.String("role", p.Role))
			}
			log.Info("http_request", fields...)
		})
	}
}

// Recover converts panics into INTERNAL_ERROR without leaking stack traces.
func Recover(log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if p := recover(); p != nil {
					log.Error("panic_recovered",
						zap.String("request_id", reqctx.RequestID(r.Context())),
						zap.Any("panic", p),
						zap.Stack("stack"),
					)
					problem.Write(w, r, problem.New(problem.CodeInternal, "an unexpected error occurred"))
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders applies the API-layer hardening headers.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// BodyLimit caps request bodies. Media routes get the larger documented limit.
func BodyLimit(jsonLimit, mediaLimit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limit := jsonLimit
			if strings.HasPrefix(r.URL.Path, "/api/v1/media") {
				limit = mediaLimit
			}
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// SameOrigin implements layers 2 and 3 of CSRF defence for refresh/logout.
func SameOrigin(appOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			default:
				problem.Write(w, r, problem.New(problem.CodeForbidden, "request method not allowed for cookie endpoint"))
				return
			}
			if !strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Requested-With")), "XMLHttpRequest") {
				problem.Write(w, r, problem.New(problem.CodeForbidden, "missing X-Requested-With header"))
				return
			}
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin == "" {
				if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" {
					if u, err := url.Parse(ref); err == nil {
						origin = u.Scheme + "://" + u.Host
					}
				}
			}
			if !sameOrigin(origin, appOrigin) {
				problem.Write(w, r, problem.New(problem.CodeForbidden, "origin is not allowed"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func sameOrigin(origin, allowed string) bool {
	if origin == "" {
		return false
	}
	return strings.EqualFold(strings.TrimRight(origin, "/"), strings.TrimRight(allowed, "/"))
}

// AuthFunc verifies a bearer token and returns the principal.
type AuthFunc func(ctx context.Context, token string) (reqctx.Principal, *problem.Error)

// Authenticator supplies the bearer-auth and permission middleware.
type Authenticator struct{ Verify AuthFunc }

// Authenticate rejects missing or invalid access tokens with 401.
func (a *Authenticator) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get("Authorization")
		const prefix = "bearer "
		if len(raw) < len(prefix) || !strings.EqualFold(raw[:len(prefix)], prefix) {
			problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "missing or invalid Authorization header"))
			return
		}
		token := strings.TrimSpace(raw[len(prefix):])
		if token == "" {
			problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "missing access token"))
			return
		}
		principal, perr := a.Verify(r.Context(), token)
		if perr != nil {
			problem.Write(w, r, perr)
			return
		}
		next.ServeHTTP(w, r.WithContext(reqctx.WithPrincipal(r.Context(), principal)))
	})
}

// Require enforces one permission from the static matrix.
func (a *Authenticator) Require(perm rbac.Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := reqctx.PrincipalFrom(r.Context())
			if !ok {
				problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
				return
			}
			if !rbac.Has(p.Role, perm) {
				problem.Write(w, r, problem.New(problem.CodeForbidden, "role does not hold "+string(perm)))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(p []byte) (int, error) {
	n, err := r.ResponseWriter.Write(p)
	r.bytes += n
	return n, err
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func newUUIDv7() string {
	id, err := uuid.NewV7()
	if err != nil {
		// UUIDv7 requires the system RNG; fall back to v4 rather than panic in
		// middleware.
		return uuid.NewString()
	}
	return id.String()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// RateLimiter is a fixed-window per-key limiter, intentionally per pod.
type RateLimiter struct {
	mu      sync.Mutex
	entries map[string]*window
	limit   int
	window  time.Duration
	now     func() time.Time
}

type window struct {
	start time.Time
	count int
}

func NewRateLimiter(limit int, win time.Duration) *RateLimiter {
	return &RateLimiter{entries: make(map[string]*window), limit: limit, window: win, now: time.Now}
}

// Middleware keys the limiter by resolved client IP.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := reqctx.ClientIP(r.Context())
		if key == "" {
			key = "unknown"
		}
		if !rl.allow(key) {
			w.Header().Set("Retry-After", fmt.Sprintf("%d", int(rl.window.Seconds())))
			problem.Write(w, r, problem.New(problem.CodeRateLimited, "too many requests"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (rl *RateLimiter) allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := rl.now()
	entry, ok := rl.entries[key]
	if !ok || now.Sub(entry.start) >= rl.window {
		rl.entries[key] = &window{start: now, count: 1}
		if len(rl.entries) > 4096 {
			rl.sweepLocked(now)
		}
		return true
	}
	entry.count++
	return entry.count <= rl.limit
}

func (rl *RateLimiter) sweepLocked(now time.Time) {
	for k, e := range rl.entries {
		if now.Sub(e.start) >= rl.window {
			delete(rl.entries, k)
		}
	}
}
