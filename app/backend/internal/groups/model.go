// Package groups owns assessment_groups, group_candidates, and group_questions.
package groups

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/questions"
)

type Group struct {
	ID                   uuid.UUID
	DivisionID           uuid.UUID
	DivisionCode         string
	DivisionName         string
	Name                 string
	Description          *string
	Status               string
	StartAt              *time.Time
	EndAt                *time.Time
	PublishedAt          *time.Time
	PublishedBy          *uuid.UUID
	ClosedReason         *string
	ArchivedAt           *time.Time
	Version              int
	DurationMinutes      *int
	PassThresholdPercent *int16
	ScoreVisibility      string
	LatestStartAt        *time.Time
	ProctoringLevel      string
	ViolationThreshold   *int16
	ViolationAction      string
	CreatedBy            uuid.UUID
	UpdatedBy            uuid.UUID
	CreatedAt            time.Time
	UpdatedAt            time.Time
	DeletedAt            *time.Time

	CandidatesCount int
	QuestionsCount  int
	TotalPoints     int
}

// DTO is the API representation of an assessment group.
type DTO struct {
	ID                   uuid.UUID  `json:"id"`
	DivisionID           uuid.UUID  `json:"division_id"`
	DivisionCode         string     `json:"division_code"`
	DivisionName         string     `json:"division_name"`
	Name                 string     `json:"name"`
	Description          *string    `json:"description"`
	Status               string     `json:"status"`
	Phase                *string    `json:"phase"`
	StartAt              *time.Time `json:"start_at"`
	EndAt                *time.Time `json:"end_at"`
	PublishedAt          *time.Time `json:"published_at"`
	PublishedBy          *uuid.UUID `json:"published_by"`
	ClosedReason         *string    `json:"closed_reason"`
	ArchivedAt           *time.Time `json:"archived_at"`
	Version              int        `json:"version"`
	DurationMinutes      *int       `json:"duration_minutes"`
	PassThresholdPercent *int16     `json:"pass_threshold_percent"`
	ScoreVisibility      string     `json:"score_visibility"`
	LatestStartAt        *time.Time `json:"latest_start_at"`
	ProctoringLevel      string     `json:"proctoring_level"`
	ViolationThreshold   *int16     `json:"violation_threshold"`
	ViolationAction      string     `json:"violation_action"`
	CandidatesCount      int        `json:"candidates_count"`
	QuestionsCount       int        `json:"questions_count"`
	TotalPoints          int        `json:"total_points"`
	CreatedBy            uuid.UUID  `json:"created_by"`
	UpdatedBy            uuid.UUID  `json:"updated_by"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// CandidateItem is one group membership row.
type CandidateItem struct {
	CandidateID uuid.UUID `json:"candidate_id"`
	FullName    string    `json:"full_name"`
	Email       string    `json:"email"`
	Phone       *string   `json:"phone"`
	Status      string    `json:"status"`
	AddedAt     time.Time `json:"added_at"`
	PIIMasked   bool      `json:"pii_masked"`
}

// QuestionItem is a live (DRAFT) or frozen (PUBLISHED/ARCHIVED) group question.
type QuestionItem struct {
	QuestionID      uuid.UUID                 `json:"question_id"`
	Position        int                       `json:"position"`
	Points          int                       `json:"points"`
	Type            string                    `json:"type"`
	Body            string                    `json:"body"`
	Difficulty      string                    `json:"difficulty"`
	Tags            []string                  `json:"tags"`
	AnswerGuideline *string                   `json:"answer_guideline"`
	Options         []questions.OptionDTO     `json:"options"`
	Attachments     []questions.AttachmentDTO `json:"attachments"`
	IsSnapshot      bool                      `json:"is_snapshot"`
	QuestionVersion *int                      `json:"question_version"`
	CapturedAt      *time.Time                `json:"captured_at"`
}

// ListFilter narrows GET /groups.
type ListFilter struct {
	Q          string
	DivisionID *uuid.UUID
	Status     string
	Phase      string
	Page       int
	PageSize   int
}

// Operation enumerates the lifecycle matrix rows.
type Operation int

const (
	OpEditName Operation = iota
	OpEditDescription
	OpChangeDivision
	OpAddCandidate
	OpRemoveCandidate
	OpAddQuestion
	OpRemoveQuestion
	OpReorderQuestions
	OpPublish
	OpUnpublish
	OpClose
	OpArchive
	OpSoftDelete
)

// PhaseFor derives UPCOMING/ONGOING/ENDED from the database clock. Phase is
// never stored.
func PhaseFor(status string, start, end *time.Time, now time.Time) *string {
	if status != "PUBLISHED" || start == nil || end == nil {
		return nil
	}
	var phase string
	switch {
	case now.Before(*start):
		phase = "UPCOMING"
	case now.Before(*end):
		phase = "ONGOING"
	default:
		phase = "ENDED"
	}
	return &phase
}

// CheckOperation applies the BR-06 matrix. Illegal lifecycle transitions use
// GROUP_INVALID_STATE_TRANSITION; every other denied operation uses
// GROUP_OPERATION_NOT_ALLOWED.
func CheckOperation(op Operation, status string, phase *string) *problem.Error {
	inPhase := func(p string) bool { return phase != nil && *phase == p }
	switch op {
	case OpPublish:
		if status == "DRAFT" {
			return nil
		}
		return problem.New(problem.CodeGroupInvalidTransition, "only a DRAFT group can be published")
	case OpUnpublish:
		if status == "PUBLISHED" && inPhase("UPCOMING") {
			return nil
		}
		return problem.New(problem.CodeGroupInvalidTransition, "only PUBLISHED UPCOMING groups can be unpublished")
	case OpClose:
		if status == "PUBLISHED" && inPhase("ONGOING") {
			return nil
		}
		return problem.New(problem.CodeGroupInvalidTransition, "only ONGOING groups can be closed early")
	case OpArchive:
		if status == "PUBLISHED" && (inPhase("UPCOMING") || inPhase("ENDED")) {
			return nil
		}
		return problem.New(problem.CodeGroupInvalidTransition, "only UPCOMING or ENDED groups can be archived")
	}

	allowed := false
	switch op {
	case OpEditName:
		allowed = status == "DRAFT" || (status == "PUBLISHED" && inPhase("UPCOMING"))
	case OpEditDescription:
		allowed = status == "DRAFT" || (status == "PUBLISHED" && (inPhase("UPCOMING") || inPhase("ONGOING")))
	case OpChangeDivision:
		allowed = status == "DRAFT"
	case OpAddCandidate:
		allowed = status == "DRAFT" || (status == "PUBLISHED" && (inPhase("UPCOMING") || inPhase("ONGOING")))
	case OpRemoveCandidate:
		allowed = status == "DRAFT" || (status == "PUBLISHED" && inPhase("UPCOMING"))
	case OpAddQuestion, OpRemoveQuestion, OpReorderQuestions, OpSoftDelete:
		allowed = status == "DRAFT"
	}
	if !allowed {
		return problem.New(problem.CodeGroupOperationNotAllowed, "operation is not allowed for this group status and phase")
	}
	return nil
}

// Snapshot is the frozen JSONB document stored per group question at publish.
type Snapshot struct {
	ID                     uuid.UUID          `json:"id"`
	Position               int                `json:"position"`
	Version                int                `json:"version"`
	Type                   string             `json:"type"`
	Body                   string             `json:"body"`
	Difficulty             string             `json:"difficulty"`
	Tags                   []string           `json:"tags"`
	AnswerGuideline        *string            `json:"answer_guideline"`
	Options                []SnapshotOption   `json:"options"`
	Attachments            []SnapshotAttach   `json:"attachments"`
	Points                 int                `json:"points"`
	CapturedAt             time.Time          `json:"captured_at"`
	SectionID              uuid.UUID          `json:"section_id"`
	SectionPosition        int                `json:"section_position"`
	SectionTitle           string             `json:"section_title"`
	SectionCategoryID      *uuid.UUID         `json:"section_category_id"`
	SectionDurationMinutes *int               `json:"section_duration_minutes"`
	SectionIsShuffled      bool               `json:"section_is_shuffled"`
	CodeLanguage           *string            `json:"code_language,omitempty"`
	StarterCode            *string            `json:"starter_code,omitempty"`
	TestCases              []SnapshotTestCase `json:"test_cases,omitempty"`
}

type SnapshotOption struct {
	ID        uuid.UUID `json:"id"`
	Position  int       `json:"position"`
	Body      string    `json:"body"`
	IsCorrect bool      `json:"is_correct"`
	Weight    *int16    `json:"weight,omitempty"`
}

type SnapshotTestCase struct {
	Position       int    `json:"position"`
	Input          string `json:"input"`
	ExpectedOutput string `json:"expected_output"`
	IsHidden       bool   `json:"is_hidden"`
}

type SnapshotAttach struct {
	MediaID          uuid.UUID `json:"media_id"`
	Position         int       `json:"position"`
	ContentType      string    `json:"content_type"`
	SizeBytes        int64     `json:"size_bytes"`
	OriginalFilename string    `json:"original_filename"`
}

// Section is one ordered part of a group.
type Section struct {
	ID              uuid.UUID
	GroupID         uuid.UUID
	Position        int
	Title           string
	CategoryID      *uuid.UUID
	CategoryCode    *string
	DurationMinutes *int
	IsShuffled      bool
	QuestionIDs     []uuid.UUID
}

// SectionInput replaces one section; ID is nil for a new section.
type SectionInput struct {
	ID              *uuid.UUID
	Title           string
	CategoryID      *uuid.UUID
	DurationMinutes *int
	IsShuffled      bool
	QuestionIDs     []uuid.UUID
}

// SectionDTO is the API representation of a group section.
type SectionDTO struct {
	ID              uuid.UUID   `json:"id"`
	Position        int         `json:"position"`
	Title           string      `json:"title"`
	CategoryID      *uuid.UUID  `json:"category_id"`
	CategoryCode    *string     `json:"category_code"`
	DurationMinutes *int        `json:"duration_minutes"`
	IsShuffled      bool        `json:"is_shuffled"`
	QuestionIDs     []uuid.UUID `json:"question_ids"`
}

// Optional distinguishes an omitted PATCH field from an explicit null.
type Optional[T any] struct {
	Set   bool
	Value *T
}

func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}
