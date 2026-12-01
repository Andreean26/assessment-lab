package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"assessmentlab/internal/platform/ids"
)

// StateCookie is the encrypted OAuth transaction stored in cap_oauth.
type StateCookie struct {
	State        string `json:"state"`
	Nonce        string `json:"nonce"`
	CodeVerifier string `json:"code_verifier"`
	ReturnTo     string `json:"return_to"`
	IssuedAt     int64  `json:"issued_at"`
}

const stateTTL = 10 * time.Minute

// StateKey derives the AES-256-GCM key from CAP_JWT_SECRET.
func StateKey(jwtSecret string) []byte {
	sum := sha256.Sum256([]byte(jwtSecret))
	return sum[:]
}

// EncryptState serialises and encrypts the OAuth transaction.
func EncryptState(key []byte, v StateCookie) (string, error) {
	plain, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, plain, nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// DecryptState authenticates and decodes the cookie, rejecting stale values.
func DecryptState(key []byte, raw string, now time.Time) (StateCookie, error) {
	var out StateCookie
	sealed, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return out, errors.New("state cookie is not valid base64")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return out, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return out, err
	}
	if len(sealed) < gcm.NonceSize() {
		return out, errors.New("state cookie is truncated")
	}
	nonce, ciphertext := sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return out, errors.New("state cookie authentication failed")
	}
	if err := json.Unmarshal(plain, &out); err != nil {
		return out, err
	}
	if out.IssuedAt == 0 || now.Sub(time.Unix(out.IssuedAt, 0)) > stateTTL {
		return out, errors.New("state cookie expired")
	}
	return out, nil
}

// NewStateCookie builds a transaction with fresh state, nonce, and PKCE verifier.
func NewStateCookie(returnTo string, now time.Time) (StateCookie, error) {
	state, err := randomToken(32)
	if err != nil {
		return StateCookie{}, err
	}
	nonce, err := randomToken(32)
	if err != nil {
		return StateCookie{}, err
	}
	verifier, err := randomToken(32)
	if err != nil {
		return StateCookie{}, err
	}
	return StateCookie{State: state, Nonce: nonce, CodeVerifier: verifier, ReturnTo: returnTo, IssuedAt: now.Unix()}, nil
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CookieNames returns env-appropriate cookie names and security flags.
func CookieNames(secure bool) (oauthCookie, refreshCookie string) {
	if secure {
		return "__Secure-cap_oauth", "__Secure-cap_rt"
	}
	return "cap_oauth", "cap_rt"
}

// OAuthCookie builds the 10-minute Lax login transaction cookie.
func OAuthCookie(secure bool, value string) *http.Cookie {
	name, _ := CookieNames(secure)
	return &http.Cookie{
		Name: name, Value: value, Path: "/api/v1/auth/google/callback",
		MaxAge: 600, HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
	}
}

// ClearOAuthCookie expires the login transaction cookie.
func ClearOAuthCookie(secure bool) *http.Cookie {
	c := OAuthCookie(secure, "")
	c.MaxAge = -1
	return c
}

// RefreshCookie builds the HttpOnly Strict refresh cookie on the auth path.
func RefreshCookie(secure bool, value string, maxAge int) *http.Cookie {
	_, name := CookieNames(secure)
	return &http.Cookie{
		Name: name, Value: value, Path: "/api/v1/auth",
		MaxAge: maxAge, HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
	}
}

// ClearRefreshCookie expires the refresh cookie.
func ClearRefreshCookie(secure bool) *http.Cookie {
	return RefreshCookie(secure, "", -1)
}

// Identity is the verified Google account.
type Identity struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	Picture       string
	Nonce         string
}

// Provider abstracts Google OIDC so tests do not need the network.
type Provider interface {
	AuthCodeURL(state, nonce, verifier string) string
	Exchange(ctx context.Context, code, verifier string) (Identity, error)
}

type idTokenClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
	Nonce         string `json:"nonce"`
}

type googleProvider struct {
	issuer   string
	config   *oauth2.Config
	mu       sync.Mutex
	verifier *oidc.IDTokenVerifier
}

// NewGoogleProvider lazily discovers the OIDC verifier on first exchange so
// startup stays independent of Google availability.
func NewGoogleProvider(issuer, clientID, clientSecret, redirectURL string) Provider {
	issuer = strings.TrimRight(issuer, "/")
	authURL := "https://accounts.google.com/o/oauth2/v2/auth"
	tokenURL := "https://oauth2.googleapis.com/token"
	if issuer != "https://accounts.google.com" {
		// Mock/alternative OIDC providers use the standard endpoints.
		authURL = issuer + "/authorize"
		tokenURL = issuer + "/token"
	}
	return &googleProvider{
		issuer: issuer,
		config: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
			Endpoint: oauth2.Endpoint{
				AuthURL:  authURL,
				TokenURL: tokenURL,
			},
		},
	}
}

func (g *googleProvider) AuthCodeURL(state, nonce, verifier string) string {
	return g.config.AuthCodeURL(state,
		oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("nonce", nonce),
		oauth2.SetAuthURLParam("prompt", "select_account"),
	)
}

func (g *googleProvider) verifierFor(ctx context.Context) (*oidc.IDTokenVerifier, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.verifier != nil {
		return g.verifier, nil
	}
	provider, err := oidc.NewProvider(ctx, g.issuer)
	if err != nil {
		return nil, fmt.Errorf("discover oidc provider: %w", err)
	}
	g.verifier = provider.Verifier(&oidc.Config{ClientID: g.config.ClientID})
	return g.verifier, nil
}

func (g *googleProvider) Exchange(ctx context.Context, code, verifier string) (Identity, error) {
	tok, err := g.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("exchange authorization code: %w", err)
	}
	rawID, ok := tok.Extra("id_token").(string)
	if !ok || rawID == "" {
		return Identity{}, errors.New("google response did not include an id_token")
	}
	verifierOIDC, err := g.verifierFor(ctx)
	if err != nil {
		return Identity{}, err
	}
	idToken, err := verifierOIDC.Verify(ctx, rawID)
	if err != nil {
		return Identity{}, fmt.Errorf("verify id_token: %w", err)
	}
	var claims idTokenClaims
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("decode id_token claims: %w", err)
	}
	return Identity{
		Subject: idToken.Subject, Email: claims.Email, EmailVerified: claims.EmailVerified,
		Name: claims.Name, Picture: claims.Picture, Nonce: claims.Nonce,
	}, nil
}

// SafeReturnTo accepts only internal SPA paths.
func SafeReturnTo(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return "/"
	}
	if strings.Contains(raw, `\`) || strings.ContainsAny(raw, "\r\n\x00") {
		return "/"
	}
	if strings.Contains(raw, "://") {
		return "/"
	}
	allowed := []string{"/", "/candidates", "/questions", "/groups", "/users", "/divisions", "/audit-logs", "/auth/callback"}
	for _, prefix := range allowed {
		if raw == prefix || strings.HasPrefix(raw, prefix+"/") || strings.HasPrefix(raw, prefix+"?") {
			return raw
		}
	}
	return "/"
}

// newFamilyID is a convenience for tests and login.
func newFamilyID() string { return ids.NewString() }
