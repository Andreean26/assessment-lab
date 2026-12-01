// Package questions owns the question bank, options, test cases, and attachments.
package questions

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	TypeMultipleChoice = "MULTIPLE_CHOICE"
	TypeEssay          = "ESSAY"
	TypeWeightedChoice = "WEIGHTED_CHOICE"
	TypeCoding         = "CODING"
)

var (
	CodeLanguages = []string{"PYTHON", "JAVASCRIPT", "GO", "JAVA"}
)

type Question struct {
	ID              uuid.UUID
	Type            string
	Body            string
	Difficulty      string
	Tags            []string
	AnswerGuideline *string
	CodeLanguage    *string
	StarterCode     *string
	Status          string
	Version         int
	CreatedBy       uuid.UUID
	UpdatedBy       uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
	DeletedAt       *time.Time
}

type Option struct {
	ID         uuid.UUID
	QuestionID uuid.UUID
	Position   int
	Body       string
	IsCorrect  bool
	Weight     *int16
}

type Attachment struct {
	QuestionID uuid.UUID
	MediaID    uuid.UUID
	Position   int
}

// TestCase is one stdin/stdout case for a CODING question.
type TestCase struct {
	ID             uuid.UUID
	QuestionID     uuid.UUID
	Position       int
	Input          string
	ExpectedOutput string
	IsHidden       bool
}

// OptionDTO omits is_correct and weight for callers without
// questions.read_answer_key.
type OptionDTO struct {
	ID        uuid.UUID `json:"id"`
	Position  int       `json:"position"`
	Body      string    `json:"body"`
	IsCorrect *bool     `json:"is_correct"`
	Weight    *int16    `json:"weight,omitempty"`
}

// AttachmentDTO includes a fresh 10-minute presigned GET URL.
type AttachmentDTO struct {
	MediaID          uuid.UUID `json:"media_id"`
	Position         int       `json:"position"`
	ContentType      string    `json:"content_type"`
	SizeBytes        int64     `json:"size_bytes"`
	OriginalFilename string    `json:"original_filename"`
	URL              string    `json:"url"`
	ExpiresAt        time.Time `json:"expires_at"`
}

// TestCaseDTO is returned by the test-case endpoints.
type TestCaseDTO struct {
	Position       int    `json:"position"`
	Input          string `json:"input"`
	ExpectedOutput string `json:"expected_output"`
	IsHidden       bool   `json:"is_hidden"`
}

// QuestionTestCases is the response for the test-case endpoints.
type QuestionTestCases struct {
	Version   int           `json:"version"`
	TestCases []TestCaseDTO `json:"test_cases"`
}

// DTO is the API representation.
type DTO struct {
	ID                uuid.UUID       `json:"id"`
	Type              string          `json:"type"`
	Body              string          `json:"body"`
	Difficulty        string          `json:"difficulty"`
	Tags              []string        `json:"tags"`
	AnswerGuideline   *string         `json:"answer_guideline"`
	CodeLanguage      *string         `json:"code_language"`
	StarterCode       *string         `json:"starter_code"`
	Status            string          `json:"status"`
	Version           int             `json:"version"`
	Options           []OptionDTO     `json:"options"`
	Attachments       []AttachmentDTO `json:"attachments"`
	TestCases         []TestCaseDTO   `json:"test_cases,omitempty"`
	UsedInGroupsCount int             `json:"used_in_groups_count"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	DeletedAt         *time.Time      `json:"deleted_at"`
}

// ListFilter narrows GET /questions.
type ListFilter struct {
	Q          string
	Type       string
	Difficulty string
	Status     string
	Tag        string
	Page       int
	PageSize   int
}

// OptionInput is one option in a create/update request.
type OptionInput struct {
	Position  int
	Body      string
	IsCorrect bool
	Weight    *int16
}

// TestCaseInput is one test case in a replace request.
type TestCaseInput struct {
	Position       int
	Input          string
	ExpectedOutput string
	IsHidden       bool
}

type CreateInput struct {
	Type               string
	Body               string
	Difficulty         string
	Tags               []string
	AnswerGuideline    *string
	CodeLanguage       *string
	StarterCode        *string
	Options            []OptionInput
	AttachmentMediaIDs []uuid.UUID
}

type UpdateInput struct {
	Version            int
	Type               string
	Body               string
	Difficulty         string
	Tags               []string
	AnswerGuideline    *string
	CodeLanguage       *string
	StarterCode        *string
	Options            []OptionInput
	AttachmentMediaIDs []uuid.UUID
}

// MediaPort is implemented by the media service.
type MediaPort interface {
	// Get returns content_type, size_bytes, original_filename, and status.
	Get(ctx context.Context, id uuid.UUID) (contentType string, sizeBytes int64, originalFilename, status string, err error)
	Presign(ctx context.Context, id uuid.UUID) (url string, expiresAt time.Time, err error)
	MarkAttached(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) error
}
