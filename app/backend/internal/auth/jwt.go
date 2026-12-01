package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"assessmentlab/internal/platform/problem"
)

const (
	// Audience is the Back Office access-token audience.
	Audience = "assessmentlab"
	// AccessTTL is the documented 15-minute access token lifetime.
	AccessTTL = 15 * time.Minute
	// ClockSkew is the documented 30-second tolerance.
	ClockSkew = 30 * time.Second
)

// Claims is the access token payload.
type Claims struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	Role      string
	ExpiresAt time.Time
}

type jwtClaims struct {
	Role string `json:"role"`
	SID  string `json:"sid"`
	jwt.RegisteredClaims
}

// TokenManager signs and verifies HS256 access tokens.
type TokenManager struct {
	secret []byte
	issuer string
	now    func() time.Time
}

func NewTokenManager(secret string, issuer string) *TokenManager {
	return &TokenManager{secret: []byte(secret), issuer: issuer, now: func() time.Time { return time.Now().UTC() }}
}

// Sign issues a token for one user/session.
func (m *TokenManager) Sign(userID, sessionID uuid.UUID, role string) (string, time.Time, error) {
	now := m.now()
	exp := now.Add(AccessTTL)
	claims := jwtClaims{
		Role: role,
		SID:  sessionID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			Issuer:    m.issuer,
			Audience:  jwt.ClaimStrings{Audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			NotBefore: jwt.NewNumericDate(now.Add(-ClockSkew)),
			ID:        uuid.Must(uuid.NewV7()).String(),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	return signed, exp, err
}

// Parse verifies signature, issuer, audience, and expiry with 30s leeway.
func (m *TokenManager) Parse(raw string) (Claims, *problem.Error) {
	parsed := &jwtClaims{}
	_, err := jwt.ParseWithClaims(raw, parsed, func(t *jwt.Token) (any, error) {
		return m.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithAudience(Audience),
		jwt.WithIssuer(m.issuer),
		jwt.WithLeeway(ClockSkew),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return Claims{}, problem.New(problem.CodeTokenExpired, "access token expired")
		}
		return Claims{}, problem.New(problem.CodeUnauthenticated, "access token is invalid")
	}
	userID, err := uuid.Parse(parsed.Subject)
	if err != nil {
		return Claims{}, problem.New(problem.CodeUnauthenticated, "access token subject is invalid")
	}
	sessionID, err := uuid.Parse(parsed.SID)
	if err != nil {
		return Claims{}, problem.New(problem.CodeUnauthenticated, "access token session is invalid")
	}
	return Claims{
		UserID: userID, SessionID: sessionID, Role: parsed.Role, ExpiresAt: parsed.ExpiresAt.Time,
	}, nil
}
