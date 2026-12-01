// Package candidates owns candidates and UU PDP anonymization.
package candidates

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Candidate struct {
	ID           uuid.UUID
	FullName     string
	Email        string
	Phone        *string
	Notes        *string
	Status       string
	Version      int
	AnonymizedAt *time.Time
	CreatedBy    uuid.UUID
	UpdatedBy    uuid.UUID
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// DTO is the masked-or-full API representation.
type DTO struct {
	ID           uuid.UUID  `json:"id"`
	FullName     string     `json:"full_name"`
	Email        string     `json:"email"`
	Phone        *string    `json:"phone"`
	Notes        *string    `json:"notes"`
	Status       string     `json:"status"`
	Version      int        `json:"version"`
	AnonymizedAt *time.Time `json:"anonymized_at"`
	PIIMasked    bool       `json:"pii_masked"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// Detail adds assessment-group memberships.
type Detail struct {
	DTO
	Groups []GroupSummary `json:"groups"`
}

// GroupSummary is a candidate's group membership row.
type GroupSummary struct {
	GroupID      uuid.UUID  `json:"group_id"`
	GroupName    string     `json:"group_name"`
	DivisionCode string     `json:"division_code"`
	DivisionName string     `json:"division_name"`
	Status       string     `json:"status"`
	Phase        *string    `json:"phase"`
	StartAt      *time.Time `json:"start_at"`
	EndAt        *time.Time `json:"end_at"`
	AddedAt      time.Time  `json:"added_at"`
}

// GroupHistoryPort is implemented by the groups module.
type GroupHistoryPort interface {
	CandidateGroups(ctx context.Context, candidateID uuid.UUID) ([]GroupSummary, error)
}

// ListFilter narrows GET /candidates.
type ListFilter struct {
	Q            string
	Status       string
	Page         int
	PageSize     int
	CanPIISearch bool
}
