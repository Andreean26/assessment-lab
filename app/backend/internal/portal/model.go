// Package portal implements the Phase 2 candidate realm: Google OIDC login,
// the cap_portal session cookie, the exam dashboard, and the proctoring rules
// agreement.
package portal

import (
	"time"

	"github.com/google/uuid"

	"assessmentlab/internal/examrules"
)

const (
	Audience             = "cap-portal"
	SessionTTL           = 12 * time.Hour
	CookiePath           = "/api/v1/portal"
	OAuthCallbackPath    = "/api/v1/portal/auth/google/callback"
	RulesTemplateVersion = "2026-11-01"
)

// Candidate is the portal-facing candidate row.
type Candidate struct {
	ID           uuid.UUID
	FullName     string
	Email        string
	Status       string
	AnonymizedAt *time.Time
	GoogleSub    *string
}

// Me is GET /portal/me.
type Me struct {
	CandidateID      uuid.UUID `json:"candidate_id"`
	FullName         string    `json:"full_name"`
	Email            string    `json:"email"`
	SessionExpiresAt time.Time `json:"session_expires_at"`
}

// AgreementState is the candidate's acceptance of the current rules.
type AgreementState struct {
	RulesVersionHash string     `json:"rules_version_hash"`
	AcceptedAt       *time.Time `json:"accepted_at"`
}

// Rules is GET /portal/groups/{id}/agreement.
type Rules struct {
	GroupID            uuid.UUID  `json:"group_id"`
	TemplateVersion    string     `json:"rules_template_version"`
	VersionHash        string     `json:"rules_version_hash"`
	Text               string     `json:"rules_text"`
	ProctoringLevel    string     `json:"proctoring_level"`
	ViolationThreshold *int16     `json:"violation_threshold"`
	ViolationAction    string     `json:"violation_action"`
	AcceptedAt         *time.Time `json:"accepted_at"`
}

// AgreementAcceptance is the POST agreement response.
type AgreementAcceptance struct {
	GroupID          uuid.UUID  `json:"group_id"`
	RulesVersionHash string     `json:"rules_version_hash"`
	AcceptedAt       *time.Time `json:"accepted_at"`
}

// ExamAttempt is the candidate's section attempt view.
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

// PortalSection is one ordered section of a published group.
type PortalSection struct {
	SectionID                uuid.UUID    `json:"section_id"`
	Position                 int          `json:"position"`
	Title                    string       `json:"title"`
	CategoryCode             *string      `json:"category_code"`
	CategoryName             *string      `json:"category_name"`
	QuestionsCount           int          `json:"questions_count"`
	DurationMinutes          *int         `json:"duration_minutes"`
	EffectiveDurationSeconds *int         `json:"effective_duration_seconds"`
	CanStart                 bool         `json:"can_start"`
	BlockedReason            *string      `json:"blocked_reason"`
	Attempt                  *ExamAttempt `json:"attempt"`
}

// ExamResult is the group total, only when visibility allows it.
type ExamResult struct {
	ScorePoints          int   `json:"score_points"`
	MaxPoints            int   `json:"max_points"`
	PassThresholdPercent *int  `json:"pass_threshold_percent"`
	IsPassed             *bool `json:"is_passed"`
	IsFinal              bool  `json:"is_final"`
}

// PortalExam is one PUBLISHED group of the signed-in candidate.
type PortalExam struct {
	GroupID         uuid.UUID       `json:"group_id"`
	Name            string          `json:"name"`
	DivisionName    string          `json:"division_name"`
	StartAt         *time.Time      `json:"start_at"`
	EndAt           *time.Time      `json:"end_at"`
	LatestStartAt   *time.Time      `json:"latest_start_at"`
	Phase           string          `json:"phase"`
	ProctoringLevel string          `json:"proctoring_level"`
	Agreement       AgreementState  `json:"agreement"`
	Sections        []PortalSection `json:"sections"`
	Result          *ExamResult     `json:"result"`
}

// ExamsResponse is GET /portal/exams.
type ExamsResponse struct {
	Data      []PortalExam `json:"data"`
	ServerNow time.Time    `json:"server_now"`
}

type rulesSection = examrules.Section

func RulesVersionHash(level string, threshold *int16, action string, sections []rulesSection) string {
	return examrules.VersionHash(level, threshold, action, sections)
}

func RulesText(level string, threshold *int16, action string) string {
	return examrules.Text(level, threshold, action)
}
