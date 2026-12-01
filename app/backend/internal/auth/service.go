package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/platform/clock"
	"assessmentlab/internal/platform/ids"
	"assessmentlab/internal/platform/pii"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/reqctx"
	"assessmentlab/internal/users"
)

const (
	RefreshIdleTTL     = 24 * time.Hour
	RefreshAbsoluteTTL = 7 * 24 * time.Hour
	StatusCacheTTL     = 30 * time.Second
)

// UserPort is implemented by users.Service. It keeps the module dependency
// direction auth -> users explicit.
type UserPort interface {
	LoginUser(ctx context.Context, tx pgx.Tx, googleSub, email string, avatar *string) (users.LoginUser, *problem.Error)
	GetByID(ctx context.Context, id uuid.UUID) (users.User, *problem.Error)
	Status(ctx context.Context, id uuid.UUID) (role, status string, err error)
	StatusTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (role, status string, err error)
}

// Options configures the auth service.
type Options struct {
	JWTSecret      string
	Issuer         string
	AppOrigin      string
	SecureCookies  bool
	ReuseGrace     time.Duration
	GoogleClientID string
}

// Service implements login, rotation, logout, and token verification.
type Service struct {
	opts     Options
	repo     *RefreshRepository
	pool     *pgxpool.Pool
	users    UserPort
	audit    *audit.Service
	tokens   *TokenManager
	provider Provider
	clock    clock.Clock
	cache    *StatusCache
}

func NewService(opts Options, repo *RefreshRepository, pool *pgxpool.Pool, userPort UserPort, auditSvc *audit.Service, provider Provider, clk clock.Clock) *Service {
	if clk == nil {
		clk = clock.System{}
	}
	if opts.ReuseGrace <= 0 {
		opts.ReuseGrace = 10 * time.Second
	}
	return &Service{
		opts: opts, repo: repo, pool: pool, users: userPort, audit: auditSvc,
		tokens: NewTokenManager(opts.JWTSecret, opts.Issuer), provider: provider, clock: clk,
		cache: NewStatusCache(StatusCacheTTL),
	}
}

// CallbackResult is the browser redirect plus cookies to set.
type CallbackResult struct {
	Redirect string
	Cookies  []*http.Cookie
}

// RefreshResult is the response for POST /auth/refresh.
type RefreshResult struct {
	AccessToken string
	ExpiresIn   int
	RefreshRaw  string
	MaxAge      int
	User        users.User
}

// LoginURL starts the PKCE flow and returns Google's authorization URL.
func (s *Service) LoginURL(returnTo string) (string, *http.Cookie, *problem.Error) {
	if s.provider == nil || s.opts.GoogleClientID == "" {
		return "", nil, problem.New(problem.CodeInternal, "Google OIDC is not configured")
	}
	state, err := NewStateCookie(SafeReturnTo(returnTo), s.clock.Now())
	if err != nil {
		return "", nil, problem.AsError(err)
	}
	raw, err := EncryptState(StateKey(s.opts.JWTSecret), state)
	if err != nil {
		return "", nil, problem.AsError(err)
	}
	return s.provider.AuthCodeURL(state.State, state.Nonce, state.CodeVerifier), OAuthCookie(s.opts.SecureCookies, raw), nil
}

// Callback verifies the OIDC response, applies the whitelist, and issues a
// refresh token family.
func (s *Service) Callback(ctx context.Context, code, state, cookieRaw string, meta Meta) (*CallbackResult, *problem.Error) {
	clearOAuth := ClearOAuthCookie(s.opts.SecureCookies)
	if code == "" || state == "" || cookieRaw == "" {
		return nil, problem.New(problem.CodeOAuthStateInvalid, "OAuth state cookie is missing or expired")
	}
	cookie, err := DecryptState(StateKey(s.opts.JWTSecret), cookieRaw, s.clock.Now())
	if err != nil || cookie.State != state {
		return nil, problem.New(problem.CodeOAuthStateInvalid, "OAuth state does not match")
	}
	if s.provider == nil {
		return nil, problem.New(problem.CodeInternal, "Google OIDC is not configured")
	}
	identity, err := s.provider.Exchange(ctx, code, cookie.CodeVerifier)
	if err != nil {
		return nil, problem.New(problem.CodeMalformedRequest, "authorization code could not be exchanged")
	}
	if identity.Nonce != "" && identity.Nonce != cookie.Nonce {
		return nil, problem.New(problem.CodeOAuthStateInvalid, "OIDC nonce does not match")
	}
	email := normalizeEmail(identity.Email)
	if !identity.EmailVerified {
		s.recordDenied(ctx, meta, email, "email_not_verified")
		return deniedResult(s.opts.AppOrigin, problem.CodeEmailNotVerified, clearOAuth), nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var avatar *string
	if identity.Picture != "" {
		p := identity.Picture
		if len(p) > 2048 {
			p = p[:2048]
		}
		avatar = &p
	}
	loginUser, perr := s.users.LoginUser(ctx, tx, identity.Subject, email, avatar)
	if perr != nil {
		_ = tx.Rollback(ctx)
		s.recordDenied(ctx, meta, email, denialReason(perr.Code))
		return deniedResult(s.opts.AppOrigin, perr.Code, clearOAuth), nil
	}

	now := s.clock.Now()
	family := ids.New()
	raw, hash, err := newRefreshValue()
	if err != nil {
		return nil, problem.AsError(err)
	}
	expires := now.Add(RefreshIdleTTL)
	absolute := now.Add(RefreshAbsoluteTTL)
	if _, err := s.repo.Insert(ctx, tx, RefreshToken{
		FamilyID: family, UserID: loginUser.ID, TokenHash: hash, UserAgent: optString(meta.UserAgent), IPAddress: optString(meta.IP),
		ExpiresAt: expires, AbsoluteExpiry: absolute,
	}); err != nil {
		return nil, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &loginUser.ID, Action: "AUTH_LOGIN_SUCCEEDED", EntityType: "users", EntityID: loginUser.ID.String(),
		Changes:   map[string]any{"first_login": loginUser.FirstLogin},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return nil, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, problem.AsError(err)
	}

	returnTo := SafeReturnTo(cookie.ReturnTo)
	redirect := s.opts.AppOrigin + "/auth/callback"
	if returnTo != "/" {
		redirect += "?return_to=" + url.QueryEscape(returnTo)
	}
	maxAge := int(absolute.Sub(now).Seconds())
	if maxAge > int(RefreshAbsoluteTTL.Seconds()) {
		maxAge = int(RefreshAbsoluteTTL.Seconds())
	}
	return &CallbackResult{
		Redirect: redirect,
		Cookies:  []*http.Cookie{RefreshCookie(s.opts.SecureCookies, raw, maxAge), clearOAuth},
	}, nil
}

// Refresh rotates the cookie token and returns a fresh access token.
func (s *Service) Refresh(ctx context.Context, raw string, meta Meta) (*RefreshResult, *problem.Error) {
	if raw == "" {
		return nil, problem.New(problem.CodeRefreshInvalid, "refresh cookie is missing")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row, err := s.repo.GetByHashForUpdate(ctx, tx, hashToken(raw))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, problem.New(problem.CodeRefreshInvalid, "refresh token is invalid")
	}
	if err != nil {
		return nil, problem.AsError(err)
	}
	now := s.clock.Now()
	switch DecideRotation(row, now, s.opts.ReuseGrace) {
	case RotationRejectGrace:
		return nil, problem.New(problem.CodeRefreshInvalid, "refresh token was just rotated in another tab")
	case RotationReuseDetected:
		if err := s.repo.RevokeFamily(ctx, tx, row.FamilyID, "REUSE_DETECTED"); err != nil {
			return nil, problem.AsError(err)
		}
		if err := s.audit.Record(ctx, tx, audit.Entry{
			ActorUserID: &row.UserID, Action: "AUTH_REFRESH_REUSE_DETECTED", EntityType: "refresh_tokens",
			EntityID: row.FamilyID.String(), Changes: map[string]any{"reason": "reuse_detected"},
			RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
		}); err != nil {
			return nil, problem.AsError(err)
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, problem.AsError(err)
		}
		return nil, problem.New(problem.CodeRefreshReuseDetected, "refresh token reuse detected; session revoked")
	case RotationExpired:
		return nil, problem.New(problem.CodeRefreshInvalid, "refresh token is expired or revoked")
	}

	_, status, err := s.users.StatusTx(ctx, tx, row.UserID)
	if err != nil {
		return nil, problem.AsError(err)
	}
	if status != "ACTIVE" {
		if err := s.repo.RevokeFamily(ctx, tx, row.FamilyID, "USER_DISABLED"); err != nil {
			return nil, problem.AsError(err)
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, problem.AsError(err)
		}
		return nil, problem.New(problem.CodeUserDisabled, "user is disabled")
	}

	newRaw, newHash, err := newRefreshValue()
	if err != nil {
		return nil, problem.AsError(err)
	}
	next := RefreshToken{
		FamilyID: row.FamilyID, UserID: row.UserID, TokenHash: newHash,
		UserAgent: optString(meta.UserAgent), IPAddress: optString(meta.IP),
		ExpiresAt:      minTime(now.Add(RefreshIdleTTL), row.AbsoluteExpiry),
		AbsoluteExpiry: row.AbsoluteExpiry,
	}
	created, err := s.repo.Insert(ctx, tx, next)
	if err != nil {
		return nil, problem.AsError(err)
	}
	if err := s.repo.MarkRotated(ctx, tx, row.ID, created.ID); err != nil {
		return nil, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, problem.AsError(err)
	}

	u, perr := s.users.GetByID(ctx, row.UserID)
	if perr != nil {
		return nil, perr
	}
	access, _, err := s.tokens.Sign(u.ID, row.FamilyID, u.Role)
	if err != nil {
		return nil, problem.AsError(err)
	}
	maxAge := int(created.AbsoluteExpiry.Sub(s.clock.Now()).Seconds())
	if maxAge > int(RefreshAbsoluteTTL.Seconds()) {
		maxAge = int(RefreshAbsoluteTTL.Seconds())
	}
	return &RefreshResult{AccessToken: access, ExpiresIn: int(AccessTTL.Seconds()), RefreshRaw: newRaw, MaxAge: maxAge, User: u}, nil
}

// Logout revokes the presented token family. It is idempotent.
func (s *Service) Logout(ctx context.Context, raw string, meta Meta) *problem.Error {
	if raw == "" {
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := s.repo.GetByHashForUpdate(ctx, tx, hashToken(raw))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return problem.AsError(err)
	}
	if err := s.repo.RevokeFamily(ctx, tx, row.FamilyID, "LOGOUT"); err != nil {
		return problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &row.UserID, Action: "AUTH_LOGOUT", EntityType: "refresh_tokens", EntityID: row.FamilyID.String(),
		Changes: map[string]any{"reason": "LOGOUT"}, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return problem.AsError(err)
	}
	s.cache.Invalidate(row.UserID.String())
	return nil
}

// VerifyAccess is the Authenticator.AuthFunc: JWT plus 30s status cache.
func (s *Service) VerifyAccess(ctx context.Context, raw string) (reqctx.Principal, *problem.Error) {
	claims, perr := s.tokens.Parse(raw)
	if perr != nil {
		return reqctx.Principal{}, perr
	}
	status, ok := s.cache.Get(claims.UserID.String())
	if !ok {
		_, dbStatus, err := s.users.Status(ctx, claims.UserID)
		if err != nil {
			return reqctx.Principal{}, problem.New(problem.CodeUnauthenticated, "user no longer exists")
		}
		status = dbStatus
		s.cache.Set(claims.UserID.String(), dbStatus)
	}
	switch status {
	case "ACTIVE":
	case "DISABLED":
		return reqctx.Principal{}, problem.New(problem.CodeUserDisabled, "user is disabled")
	case "INVITED":
		return reqctx.Principal{}, problem.New(problem.CodeUnauthenticated, "user has not completed first login")
	default:
		return reqctx.Principal{}, problem.New(problem.CodeUnauthenticated, "user is not active")
	}
	return reqctx.Principal{UserID: claims.UserID.String(), SessionID: claims.SessionID.String(), Role: claims.Role}, nil
}

// Profile is GET /api/v1/me.
func (s *Service) Profile(ctx context.Context, actorID uuid.UUID) (users.User, *problem.Error) {
	return s.users.GetByID(ctx, actorID)
}

// RevokeAllForUser implements users.SessionRevoker.
func (s *Service) RevokeAllForUser(ctx context.Context, tx pgx.Tx, userID uuid.UUID, reason string) error {
	return s.repo.RevokeAllForUser(ctx, tx, userID, reason)
}

// Invalidate implements users.CacheInvalidator.
func (s *Service) Invalidate(userID string) { s.cache.Invalidate(userID) }

func (s *Service) recordDenied(ctx context.Context, meta Meta, email, reason string) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	masked := pii.MaskEmail(email)
	if len(masked) > 128 {
		masked = masked[:128]
	}
	_ = s.audit.Record(ctx, tx, audit.Entry{
		Action: "AUTH_LOGIN_DENIED", EntityType: "users", EntityID: masked,
		Changes:   map[string]any{"email": pii.MaskEmail(email), "reason": reason},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	})
	_ = tx.Commit(ctx)
}

func deniedResult(origin string, code problem.Code, clearOAuth *http.Cookie) *CallbackResult {
	return &CallbackResult{
		Redirect: origin + "/access-denied?code=" + url.QueryEscape(string(code)),
		Cookies:  []*http.Cookie{clearOAuth},
	}
}

func denialReason(code problem.Code) string {
	switch code {
	case problem.CodeNotWhitelisted:
		return "not_whitelisted"
	case problem.CodeUserDisabled:
		return "user_disabled"
	case problem.CodeEmailNotVerified:
		return "email_not_verified"
	default:
		return "unknown"
	}
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newRefreshValue() (raw, hash string, err error) {
	raw, err = randomToken(32)
	if err != nil {
		return "", "", fmt.Errorf("generate refresh token: %w", err)
	}
	return raw, hashToken(raw), nil
}

func optString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// StatusCache is the documented 30-second in-process status cache.
type StatusCache struct {
	ttl time.Duration
	mu  sync.Mutex
	m   map[string]statusEntry
	now func() time.Time
}

type statusEntry struct {
	status  string
	expires time.Time
}

func NewStatusCache(ttl time.Duration) *StatusCache {
	return &StatusCache{ttl: ttl, m: make(map[string]statusEntry), now: time.Now}
}

func (c *StatusCache) Get(userID string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[userID]
	if !ok || c.now().After(e.expires) {
		return "", false
	}
	return e.status, true
}

func (c *StatusCache) Set(userID, status string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) > 10000 {
		c.m = make(map[string]statusEntry)
	}
	c.m[userID] = statusEntry{status: status, expires: c.now().Add(c.ttl)}
}

func (c *StatusCache) Invalidate(userID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, userID)
}
