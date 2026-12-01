// Package auth implements Google OIDC PKCE login, JWT access tokens, and
// rotating refresh tokens.
package auth

import (
	"time"

	"github.com/google/uuid"

	"assessmentlab/internal/users"
)

// RefreshToken is one generation of a refresh token family.
type RefreshToken struct {
	ID             uuid.UUID
	FamilyID       uuid.UUID
	UserID         uuid.UUID
	TokenHash      string
	ReplacedByID   *uuid.UUID
	UserAgent      *string
	IPAddress      *string
	ExpiresAt      time.Time
	AbsoluteExpiry time.Time
	LastUsedAt     *time.Time
	RevokedAt      *time.Time
	RevokedReason  *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// RotationDecision is the outcome of evaluating a presented refresh token.
type RotationDecision int

const (
	RotationOK RotationDecision = iota
	RotationRejectGrace
	RotationReuseDetected
	RotationExpired
)

// DecideRotation applies the documented 10s grace and reuse rules. Status
// checks (revoked, expired) happen before reuse detection so a deliberately
// delayed replay is still caught.
func DecideRotation(t RefreshToken, now time.Time, grace time.Duration) RotationDecision {
	// Reuse inspection happens before expiry so a deliberately delayed replay
	// of a rotated token is still treated as theft.
	if t.RevokedAt != nil {
		if t.RevokedReason != nil && *t.RevokedReason == "ROTATED" {
			if t.LastUsedAt != nil && now.Sub(*t.LastUsedAt) <= grace {
				return RotationRejectGrace
			}
			return RotationReuseDetected
		}
		return RotationExpired
	}
	if now.After(t.AbsoluteExpiry) || now.After(t.ExpiresAt) {
		return RotationExpired
	}
	return RotationOK
}

// TokenPair is issued after login or rotation.
type TokenPair struct {
	AccessToken string
	ExpiresIn   int
	RefreshRaw  string
	RefreshTTL  time.Duration
	User        users.User
}

// Meta carries audit correlation for auth events.
type Meta struct {
	RequestID string
	IP        string
	UserAgent string
}
