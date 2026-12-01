// Package audit owns the append-only audit_logs table.
package audit

import (
	"time"

	"github.com/google/uuid"
)

// Entry is one audit row. Changes must already be masked.
type Entry struct {
	ActorUserID *uuid.UUID
	Action      string
	EntityType  string
	EntityID    string
	Changes     map[string]any
	RequestID   string
	IPAddress   string
	UserAgent   string
}

// Item is the API representation.
type Item struct {
	ID          uuid.UUID      `json:"id"`
	ActorUserID *uuid.UUID     `json:"actor_user_id"`
	ActorEmail  *string        `json:"actor_email"`
	Action      string         `json:"action"`
	EntityType  string         `json:"entity_type"`
	EntityID    string         `json:"entity_id"`
	Changes     map[string]any `json:"changes"`
	RequestID   string         `json:"request_id"`
	IPAddress   *string        `json:"ip_address"`
	UserAgent   *string        `json:"user_agent"`
	CreatedAt   time.Time      `json:"created_at"`
}

// Filter narrows the audit log list.
type Filter struct {
	Action      string
	EntityType  string
	EntityID    string
	ActorUserID *uuid.UUID
	Actor       string
	From        *time.Time
	To          *time.Time
	Page        int
	PageSize    int
}
