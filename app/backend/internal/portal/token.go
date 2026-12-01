package portal

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"assessmentlab/internal/platform/problem"
)

type portalClaims struct {
	SID string `json:"sid"`
	jwt.RegisteredClaims
}

// TokenManager signs and verifies 12-hour portal session JWTs. The audience
// is distinct from the Back Office token so a token from one realm is never
// accepted by the other.
type TokenManager struct {
	secret []byte
	issuer string
	now    func() time.Time
}

func NewTokenManager(secret, issuer string) *TokenManager {
	return &TokenManager{secret: []byte(secret), issuer: issuer, now: func() time.Time { return time.Now().UTC() }}
}

// Sign issues a token for one candidate/session.
func (m *TokenManager) Sign(candidateID, sessionID uuid.UUID) (string, time.Time, error) {
	now := m.now()
	exp := now.Add(SessionTTL)
	claims := portalClaims{
		SID: sessionID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   candidateID.String(),
			Issuer:    m.issuer,
			Audience:  jwt.ClaimStrings{Audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			NotBefore: jwt.NewNumericDate(now.Add(-30 * time.Second)),
			ID:        uuid.Must(uuid.NewV7()).String(),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	return signed, exp, err
}

type Session struct {
	CandidateID uuid.UUID
	SessionID   uuid.UUID
	ExpiresAt   time.Time
}

// Parse verifies signature, issuer, audience, and expiry.
func (m *TokenManager) Parse(raw string) (Session, *problem.Error) {
	parsed := &portalClaims{}
	_, err := jwt.ParseWithClaims(raw, parsed, func(t *jwt.Token) (any, error) {
		return m.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithAudience(Audience),
		jwt.WithIssuer(m.issuer),
		jwt.WithLeeway(30*time.Second),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return Session{}, problem.New(problem.CodeExamSessionInvalid, "exam session expired")
		}
		return Session{}, problem.New(problem.CodeExamSessionInvalid, "exam session is invalid")
	}
	candidateID, err := uuid.Parse(parsed.Subject)
	if err != nil {
		return Session{}, problem.New(problem.CodeExamSessionInvalid, "exam session subject is invalid")
	}
	sessionID, err := uuid.Parse(parsed.SID)
	if err != nil {
		return Session{}, problem.New(problem.CodeExamSessionInvalid, "exam session sid is invalid")
	}
	return Session{CandidateID: candidateID, SessionID: sessionID, ExpiresAt: parsed.ExpiresAt.Time}, nil
}
