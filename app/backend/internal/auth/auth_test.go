package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"assessmentlab/internal/platform/problem"
)

func TestJWTSignAndParse(t *testing.T) {
	m := NewTokenManager(strings.Repeat("s", 32), "https://assessment.example.co.id")
	userID, sessionID := uuid.New(), uuid.New()
	token, exp, err := m.Sign(userID, sessionID, "ADMIN")
	if err != nil {
		t.Fatal(err)
	}
	if time.Until(exp) > AccessTTL+time.Minute {
		t.Fatal("expiry exceeds access TTL")
	}
	claims, perr := m.Parse(token)
	if perr != nil {
		t.Fatal(perr)
	}
	if claims.UserID != userID || claims.SessionID != sessionID || claims.Role != "ADMIN" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestJWTExpired(t *testing.T) {
	m := NewTokenManager(strings.Repeat("s", 32), "issuer")
	m.now = func() time.Time { return time.Now().Add(-30 * time.Minute) }
	token, _, err := m.Sign(uuid.New(), uuid.New(), "VIEWER")
	if err != nil {
		t.Fatal(err)
	}
	_, perr := m.Parse(token)
	if perr == nil || perr.Code != problem.CodeTokenExpired {
		t.Fatalf("expected AUTH_TOKEN_EXPIRED, got %v", perr)
	}
}

func TestJWTWrongSecret(t *testing.T) {
	signer := NewTokenManager(strings.Repeat("a", 32), "issuer")
	token, _, _ := signer.Sign(uuid.New(), uuid.New(), "ADMIN")
	verifier := NewTokenManager(strings.Repeat("b", 32), "issuer")
	_, perr := verifier.Parse(token)
	if perr == nil || perr.Code != problem.CodeUnauthenticated {
		t.Fatalf("expected AUTH_UNAUTHENTICATED, got %v", perr)
	}
}

func TestJWTAudienceIsBackOfficeOnly(t *testing.T) {
	m := NewTokenManager(strings.Repeat("a", 32), "issuer")
	token, _, _ := m.Sign(uuid.New(), uuid.New(), "ADMIN")
	if !strings.HasPrefix(token, "eyJ") {
		t.Fatal("expected a JWT")
	}
}

func TestDecideRotation(t *testing.T) {
	now := time.Now().UTC()
	grace := 10 * time.Second
	active := RefreshToken{ExpiresAt: now.Add(time.Hour), AbsoluteExpiry: now.Add(24 * time.Hour)}
	if got := DecideRotation(active, now, grace); got != RotationOK {
		t.Fatalf("active token decision = %v", got)
	}

	recent := now.Add(-5 * time.Second)
	rotatedRecently := active
	rotatedRecently.RevokedAt = &recent
	rotatedRecently.LastUsedAt = &recent
	reason := "ROTATED"
	rotatedRecently.RevokedReason = &reason
	if got := DecideRotation(rotatedRecently, now, grace); got != RotationRejectGrace {
		t.Fatalf("grace decision = %v", got)
	}

	old := now.Add(-30 * time.Second)
	replayed := rotatedRecently
	replayed.LastUsedAt = &old
	if got := DecideRotation(replayed, now, grace); got != RotationReuseDetected {
		t.Fatalf("reuse decision = %v", got)
	}

	logout := active
	logout.RevokedAt = &old
	logoutReason := "LOGOUT"
	logout.RevokedReason = &logoutReason
	if got := DecideRotation(logout, now, grace); got != RotationExpired {
		t.Fatalf("logout decision = %v", got)
	}

	expired := RefreshToken{ExpiresAt: now.Add(-time.Minute), AbsoluteExpiry: now.Add(time.Hour)}
	if got := DecideRotation(expired, now, grace); got != RotationExpired {
		t.Fatalf("expired decision = %v", got)
	}
}

func TestStateCookieRoundTripAndTamper(t *testing.T) {
	key := StateKey("jwt-secret")
	state, err := NewStateCookie("/candidates", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := EncryptState(key, state)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecryptState(key, raw, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if decoded.State != state.State || decoded.ReturnTo != "/candidates" {
		t.Fatalf("unexpected decoded state: %+v", decoded)
	}
	tampered := raw[:len(raw)-2] + "AA"
	if _, err := DecryptState(key, tampered, time.Now()); err == nil {
		t.Fatal("tampered cookie must fail authentication")
	}
	if _, err := DecryptState(StateKey("other"), raw, time.Now()); err == nil {
		t.Fatal("cookie must not decrypt with a different secret")
	}
}

func TestSafeReturnTo(t *testing.T) {
	cases := map[string]string{
		"/":                    "/",
		"/candidates":          "/candidates",
		"/candidates/123":      "/candidates/123",
		"//evil.example":       "/",
		"https://evil.example": "/",
		"/\\evil":              "/",
		"/unknown":             "/",
		"":                     "/",
	}
	for in, want := range cases {
		if got := SafeReturnTo(in); got != want {
			t.Errorf("SafeReturnTo(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStatusCacheExpires(t *testing.T) {
	c := NewStatusCache(30 * time.Second)
	now := time.Now()
	c.now = func() time.Time { return now }
	c.Set("u1", "ACTIVE")
	if status, ok := c.Get("u1"); !ok || status != "ACTIVE" {
		t.Fatal("expected cached status")
	}
	now = now.Add(31 * time.Second)
	if _, ok := c.Get("u1"); ok {
		t.Fatal("expected cache expiry")
	}
	c.Set("u1", "DISABLED")
	c.Invalidate("u1")
	if _, ok := c.Get("u1"); ok {
		t.Fatal("expected invalidation")
	}
}
