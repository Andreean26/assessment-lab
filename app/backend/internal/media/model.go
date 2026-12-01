// Package media owns media_objects and S3-compatible storage access.
package media

import (
	"time"

	"github.com/google/uuid"
)

type Media struct {
	ID               uuid.UUID
	Bucket           string
	ObjectKey        string
	ContentType      string
	SizeBytes        int64
	ChecksumSHA256   string
	OriginalFilename string
	Status           string
	UploadedBy       uuid.UUID
	CreatedAt        time.Time
	UpdatedAt        time.Time
	DeletedAt        *time.Time
}

// DTO includes a fresh presigned GET URL.
type DTO struct {
	ID               uuid.UUID `json:"id"`
	ContentType      string    `json:"content_type"`
	SizeBytes        int64     `json:"size_bytes"`
	ChecksumSHA256   string    `json:"checksum_sha256"`
	OriginalFilename string    `json:"original_filename"`
	Status           string    `json:"status"`
	URL              string    `json:"url"`
	ExpiresAt        time.Time `json:"expires_at"`
	CreatedAt        time.Time `json:"created_at"`
}

// Upload is a validated in-memory image.
type Upload struct {
	Data             []byte
	ContentType      string
	OriginalFilename string
}

// PresignTTL is the documented 10-minute presigned GET lifetime.
const PresignTTL = 10 * time.Minute

// MaxFileBytes is the documented 2 MiB image limit.
const MaxFileBytes int64 = 2097152
