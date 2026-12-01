// Package users owns the internal whitelist (users table).
package users

import (
	"time"

	"github.com/google/uuid"

	"assessmentlab/internal/platform/rbac"
)

type User struct {
	ID          uuid.UUID
	Email       string
	FullName    string
	AvatarURL   *string
	GoogleSub   *string
	Role        string
	Status      string
	InvitedBy   *uuid.UUID
	LastLoginAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// LoginUser is the result of the whitelist lookup during Google callback.
type LoginUser struct {
	User
	FirstLogin bool
}

// DTO is the API representation, including the role's permissions.
type DTO struct {
	ID          uuid.UUID  `json:"id"`
	Email       string     `json:"email"`
	FullName    string     `json:"full_name"`
	AvatarURL   *string    `json:"avatar_url"`
	Role        string     `json:"role"`
	Status      string     `json:"status"`
	Permissions []string   `json:"permissions"`
	InvitedBy   *uuid.UUID `json:"invited_by"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (u User) DTO() DTO {
	return DTO{
		ID: u.ID, Email: u.Email, FullName: u.FullName, AvatarURL: u.AvatarURL,
		Role: u.Role, Status: u.Status, Permissions: rbac.PermissionsFor(u.Role),
		InvitedBy: u.InvitedBy, LastLoginAt: u.LastLoginAt, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}

// ListFilter narrows GET /users.
type ListFilter struct {
	Q        string
	Role     string
	Status   string
	Page     int
	PageSize int
}
