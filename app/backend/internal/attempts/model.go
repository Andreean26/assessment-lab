// Package attempts owns the Phase 2/3 exam engine, supervision, grading, and
// code-run queue.
package attempts

import (
	"time"

	"github.com/google/uuid"

	"assessmentlab/internal/groups"
	"assessmentlab/internal/questions"
)

type Attempt struct {
	ID               uuid.UUID
	GroupID          uuid.UUID
	SectionID        uuid.UUID
	CandidateID      uuid.UUID
	Status           string
	IsAutoSubmitted  bool
	StartedAt        time.Time
	DeadlineAt       time.Time
	ExtensionMinutes int
	SubmittedAt      *time.Time
	GradedAt         *time.Time
	ScorePoints      *int
	MaxPoints        int
	ShuffleSeed      *int64
	ActiveSessionID  *uuid.UUID
	LastHeartbeatAt  *time.Time
	Version          int
	IPAddress        *string
	UserAgent        *string
	ResultNotifiedAt *time.Time
}

// AttemptContext adds group/section fields used by the engine.
type AttemptContext struct {
	Attempt
	GroupName          string
	GroupStatus        string
	SectionTitle       string
	SectionPosition    int
	SectionDuration    *int
	IsShuffled         bool
	GroupDuration      *int
	StartAt            *time.Time
	EndAt              *time.Time
	LatestStartAt      *time.Time
	ProctoringLevel    string
	ViolationThreshold *int16
	ViolationAction    string
	PassThreshold      *int16
	ScoreVisibility    string
}

// ExamAttempt is the candidate-facing attempt envelope.
type ExamAttempt struct {
	ID               uuid.UUID  `json:"id"`
	SectionID        uuid.UUID  `json:"section_id"`
	Status           string     `json:"status"`
	StartedAt        time.Time  `json:"started_at"`
	DeadlineAt       time.Time  `json:"deadline_at"`
	ExtensionMinutes int        `json:"extension_minutes"`
	SubmittedAt      *time.Time `json:"submitted_at"`
	LastClientSeq    int64      `json:"last_client_seq"`
	ServerNow        time.Time  `json:"server_now"`
}

type OptionView struct {
	ID       uuid.UUID `json:"id"`
	Position int       `json:"position"`
	Body     string    `json:"body"`
}

type VisibleTestCase struct {
	Position       int    `json:"position"`
	Input          string `json:"input"`
	ExpectedOutput string `json:"expected_output"`
}

type AnswerView struct {
	SelectedOptionID  *uuid.UUID `json:"selected_option_id"`
	AnswerText        *string    `json:"answer_text"`
	SourceCode        *string    `json:"source_code"`
	ClientSeq         int64      `json:"client_seq"`
	IsMarkedForReview bool       `json:"is_marked_for_review"`
}

// ExamQuestion is the candidate serializer from the snapshot.
type ExamQuestion struct {
	QuestionID       uuid.UUID         `json:"question_id"`
	Position         int               `json:"position"`
	Type             string            `json:"type"`
	Body             string            `json:"body"`
	Points           int               `json:"points"`
	Options          []OptionView      `json:"options"`
	CodeLanguage     *string           `json:"code_language"`
	StarterCode      *string           `json:"starter_code"`
	VisibleTestCases []VisibleTestCase `json:"visible_test_cases"`
	Answer           *AnswerView       `json:"answer"`
}

// QuestionsResponse is GET /portal/attempts/{id}/questions.
type QuestionsResponse struct {
	Attempt   ExamAttempt    `json:"attempt"`
	Questions []ExamQuestion `json:"questions"`
}

// HeartbeatResponse is PUT /portal/attempts/{id}/heartbeat.
type HeartbeatResponse struct {
	AttemptID        uuid.UUID `json:"attempt_id"`
	Status           string    `json:"status"`
	DeadlineAt       time.Time `json:"deadline_at"`
	ExtensionMinutes int       `json:"extension_minutes"`
	ServerNow        time.Time `json:"server_now"`
}

// SaveAnswerResponse is PUT /portal/attempts/{id}/answers/{qid}.
type SaveAnswerResponse struct {
	QuestionID uuid.UUID `json:"question_id"`
	ClientSeq  int64     `json:"client_seq"`
	Applied    bool      `json:"applied"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// CodeRunResult is one visible test result.
type CodeRunResult struct {
	Position      int    `json:"position"`
	Verdict       string `json:"verdict"`
	StdoutPreview string `json:"stdout_preview"`
	StderrPreview string `json:"stderr_preview"`
	DurationMS    int64  `json:"duration_ms"`
}

// CodeRun is the documented CodeRun object.
type CodeRun struct {
	ID          uuid.UUID       `json:"id"`
	Status      string          `json:"status"`
	PassedCount int             `json:"passed_count"`
	TotalCount  int             `json:"total_count"`
	Results     []CodeRunResult `json:"results"`
	CreatedAt   time.Time       `json:"created_at"`
	FinishedAt  *time.Time      `json:"finished_at"`
}

// CandidateAttemptSummary is the Back Office attempt row.
type CandidateAttemptSummary struct {
	ID                   uuid.UUID  `json:"id"`
	GroupID              uuid.UUID  `json:"group_id"`
	CandidateID          uuid.UUID  `json:"candidate_id"`
	CandidateFullName    string     `json:"candidate_full_name"`
	CandidateEmail       string     `json:"candidate_email"`
	PIIMasked            bool       `json:"pii_masked"`
	Status               string     `json:"status"`
	IsAutoSubmitted      bool       `json:"is_auto_submitted"`
	StartedAt            time.Time  `json:"started_at"`
	DeadlineAt           time.Time  `json:"deadline_at"`
	SubmittedAt          *time.Time `json:"submitted_at"`
	GradedAt             *time.Time `json:"graded_at"`
	ScorePoints          *int       `json:"score_points"`
	MaxPoints            int        `json:"max_points"`
	Version              int        `json:"version"`
	ProctoringEventCount int        `json:"proctoring_event_count"`
	SectionID            uuid.UUID  `json:"section_id"`
	SectionTitle         string     `json:"section_title"`
	ExtensionMinutes     int        `json:"extension_minutes"`
	FlagsCount           int        `json:"flags_count"`
	LastHeartbeatAt      *time.Time `json:"last_heartbeat_at"`
}

// AttemptFlag is one flag row.
type AttemptFlag struct {
	ID        uuid.UUID  `json:"id"`
	AttemptID uuid.UUID  `json:"attempt_id"`
	Source    string     `json:"source"`
	Reason    string     `json:"reason"`
	CreatedBy *uuid.UUID `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
}

// TimeExtension is one extension row.
type TimeExtension struct {
	ID        uuid.UUID `json:"id"`
	AttemptID uuid.UUID `json:"attempt_id"`
	Minutes   int       `json:"minutes"`
	Reason    string    `json:"reason"`
	CreatedBy uuid.UUID `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// GroupQuestionOptionItem is the admin answer option.
type GroupQuestionOptionItem struct {
	ID        uuid.UUID `json:"id"`
	Position  int       `json:"position"`
	Body      string    `json:"body"`
	IsCorrect *bool     `json:"is_correct"`
	Weight    *int16    `json:"weight"`
}

// CodeScore is the latest SCORE run for a CODING answer.
type CodeScore struct {
	Status      string `json:"status"`
	PassedCount int    `json:"passed_count"`
	TotalCount  int    `json:"total_count"`
}

// AttemptAnswerItem is one answer in CandidateAttemptDetail.
type AttemptAnswerItem struct {
	QuestionID       uuid.UUID                 `json:"question_id"`
	Position         int                       `json:"position"`
	Type             string                    `json:"type"`
	Body             string                    `json:"body"`
	Points           int                       `json:"points"`
	AnswerGuideline  *string                   `json:"answer_guideline"`
	Options          []GroupQuestionOptionItem `json:"options"`
	Attachments      []questions.AttachmentDTO `json:"attachments"`
	SelectedOptionID *uuid.UUID                `json:"selected_option_id"`
	AnswerText       *string                   `json:"answer_text"`
	SourceCode       *string                   `json:"source_code"`
	PointsAwarded    *int                      `json:"points_awarded"`
	Feedback         *string                   `json:"feedback"`
	ScoredBy         *uuid.UUID                `json:"scored_by"`
	ScoredAt         *time.Time                `json:"scored_at"`
	CodeScore        *CodeScore                `json:"code_score"`
}

// CandidateAttemptDetail is GET /attempts/{id}.
type CandidateAttemptDetail struct {
	Attempt          CandidateAttemptSummary `json:"attempt"`
	Answers          []AttemptAnswerItem     `json:"answers"`
	ProctoringCounts map[string]int          `json:"proctoring_counts"`
	ShuffleSeed      *int64                  `json:"shuffle_seed"`
	TimeExtensions   []TimeExtension         `json:"time_extensions"`
	Flags            []AttemptFlag           `json:"flags"`
}

// ProctoringEvent is one deduplicated signal.
type ProctoringEvent struct {
	ID         uuid.UUID      `json:"id"`
	EventType  string         `json:"event_type"`
	OccurredAt time.Time      `json:"occurred_at"`
	CreatedAt  time.Time      `json:"created_at"`
	Details    map[string]any `json:"details"`
}

// MonitorRow is one live supervision row.
type MonitorRow struct {
	CandidateID       uuid.UUID  `json:"candidate_id"`
	CandidateFullName string     `json:"candidate_full_name"`
	CandidateEmail    string     `json:"candidate_email"`
	PIIMasked         bool       `json:"pii_masked"`
	SectionID         *uuid.UUID `json:"section_id"`
	SectionTitle      *string    `json:"section_title"`
	AttemptID         *uuid.UUID `json:"attempt_id"`
	Status            string     `json:"status"`
	DeadlineAt        *time.Time `json:"deadline_at"`
	RemainingSeconds  *int64     `json:"remaining_seconds"`
	ExtensionMinutes  int        `json:"extension_minutes"`
	LastHeartbeatAt   *time.Time `json:"last_heartbeat_at"`
	IsOnline          bool       `json:"is_online"`
	ViolationCount    int        `json:"violation_count"`
	FlagsCount        int        `json:"flags_count"`
}

// MonitorResponse is GET /groups/{id}/monitor.
type MonitorResponse struct {
	Data      []MonitorRow `json:"data"`
	Meta      PageMeta     `json:"meta"`
	ServerNow time.Time    `json:"server_now"`
}

// PageMeta is the documented pagination envelope member.
type PageMeta struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	TotalItems int64 `json:"total_items"`
	TotalPages int   `json:"total_pages"`
}

// ExtensionResponse is POST /attempts/{id}/time-extensions.
type ExtensionResponse struct {
	Extension        TimeExtension `json:"extension"`
	DeadlineAt       time.Time     `json:"deadline_at"`
	ExtensionMinutes int           `json:"extension_minutes"`
}

// GroupExtensionResponse is POST /groups/{id}/time-extensions.
type GroupExtensionResponse struct {
	Minutes     int         `json:"minutes"`
	ExtendedIDs []uuid.UUID `json:"extended_ids"`
	SkippedIDs  []uuid.UUID `json:"skipped_ids"`
}

// ProctoringResponse is POST proctoring-events.
type ProctoringResponse struct {
	Accepted      int    `json:"accepted"`
	AttemptStatus string `json:"attempt_status,omitempty"`
}

// ScoreResponse is PUT /attempts/{id}/answers/{qid}/score.
type ScoreResponse struct {
	Answer  AttemptAnswerItem       `json:"answer"`
	Attempt CandidateAttemptSummary `json:"attempt"`
}

// SnapshotQuestion is one frozen group question used by the engine.
type SnapshotQuestion struct {
	groups.Snapshot
	SectionID uuid.UUID
}
