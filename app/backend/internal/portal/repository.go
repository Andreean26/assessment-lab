package portal

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/platform/ids"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

type groupRow struct {
	ID                 uuid.UUID
	Name               string
	DivisionCode       string
	DivisionName       string
	StartAt            *time.Time
	EndAt              *time.Time
	DurationMinutes    *int
	LatestStartAt      *time.Time
	ProctoringLevel    string
	ViolationThreshold *int16
	ViolationAction    string
	PassThreshold      *int16
	ScoreVisibility    string
}

type sectionRow struct {
	ID              uuid.UUID
	GroupID         uuid.UUID
	Position        int
	Title           string
	CategoryID      *uuid.UUID
	CategoryCode    *string
	CategoryName    *string
	DurationMinutes *int
	IsShuffled      bool
	QuestionsCount  int
}

type attemptRow struct {
	ID               uuid.UUID
	GroupID          uuid.UUID
	SectionID        uuid.UUID
	Status           string
	StartedAt        time.Time
	DeadlineAt       time.Time
	ExtensionMinutes int
	SubmittedAt      *time.Time
	ScorePoints      *int
	MaxPoints        int
	LastClientSeq    int64
}

// FindForLogin locks the candidate row by normalized email.
func (r *Repository) FindForLogin(ctx context.Context, tx pgx.Tx, email string) (Candidate, error) {
	var c Candidate
	err := tx.QueryRow(ctx, `
SELECT id, full_name, email, status, anonymized_at, google_sub
FROM candidates WHERE email = $1 FOR UPDATE`, email).
		Scan(&c.ID, &c.FullName, &c.Email, &c.Status, &c.AnonymizedAt, &c.GoogleSub)
	return c, err
}

// HasPublishedMembership reports whether the candidate is in a PUBLISHED group.
func (r *Repository) HasPublishedMembership(ctx context.Context, tx pgx.Tx, candidateID uuid.UUID) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `
SELECT EXISTS(
  SELECT 1 FROM group_candidates gc
  JOIN assessment_groups g ON g.id = gc.group_id
  WHERE gc.candidate_id = $1 AND g.status = 'PUBLISHED' AND g.deleted_at IS NULL
)`, candidateID).Scan(&ok)
	return ok, err
}

// Eligible re-reads the candidate on every portal request.
func (r *Repository) Eligible(ctx context.Context, candidateID uuid.UUID) (Candidate, bool, error) {
	var c Candidate
	var member bool
	err := r.pool.QueryRow(ctx, `
SELECT c.id, c.full_name, c.email, c.status, c.anonymized_at, c.google_sub,
  EXISTS(
    SELECT 1 FROM group_candidates gc
    JOIN assessment_groups g ON g.id = gc.group_id
    WHERE gc.candidate_id = c.id AND g.status = 'PUBLISHED' AND g.deleted_at IS NULL
  )
FROM candidates c WHERE c.id = $1`, candidateID).
		Scan(&c.ID, &c.FullName, &c.Email, &c.Status, &c.AnonymizedAt, &c.GoogleSub, &member)
	return c, member, err
}

// BindLogin binds google_sub on first login and stamps last_login_at.
func (r *Repository) BindLogin(ctx context.Context, tx pgx.Tx, candidateID uuid.UUID, googleSub string) error {
	_, err := tx.Exec(ctx, `
UPDATE candidates
SET google_sub = COALESCE(google_sub, $2), last_login_at = NOW(), updated_at = NOW()
WHERE id = $1 AND (google_sub IS NULL OR google_sub = $2)`, candidateID, googleSub)
	return err
}

func (r *Repository) PublishedGroups(ctx context.Context, candidateID uuid.UUID) ([]groupRow, error) {
	rows, err := r.pool.Query(ctx, `
SELECT g.id, g.name, d.code, d.name, g.start_at, g.end_at, g.duration_minutes, g.latest_start_at,
       g.proctoring_level, g.violation_threshold, g.violation_action, g.pass_threshold_percent, g.score_visibility
FROM group_candidates gc
JOIN assessment_groups g ON g.id = gc.group_id
JOIN divisions d ON d.id = g.division_id
WHERE gc.candidate_id = $1 AND g.status = 'PUBLISHED' AND g.deleted_at IS NULL
ORDER BY g.start_at NULLS LAST, g.id`, candidateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]groupRow, 0, 8)
	for rows.Next() {
		var g groupRow
		if err := rows.Scan(&g.ID, &g.Name, &g.DivisionCode, &g.DivisionName, &g.StartAt, &g.EndAt,
			&g.DurationMinutes, &g.LatestStartAt, &g.ProctoringLevel, &g.ViolationThreshold,
			&g.ViolationAction, &g.PassThreshold, &g.ScoreVisibility); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (r *Repository) Sections(ctx context.Context, groupIDs []uuid.UUID) ([]sectionRow, error) {
	rows, err := r.pool.Query(ctx, `
SELECT s.id, s.group_id, s.position, s.title, s.category_id, c.code, c.name,
       s.duration_minutes, s.is_shuffled,
       (SELECT count(*) FROM group_questions gq WHERE gq.section_id = s.id)
FROM group_sections s
LEFT JOIN categories c ON c.id = s.category_id
WHERE s.group_id = ANY($1::uuid[])
ORDER BY s.group_id, s.position`, groupIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]sectionRow, 0, 16)
	for rows.Next() {
		var s sectionRow
		if err := rows.Scan(&s.ID, &s.GroupID, &s.Position, &s.Title, &s.CategoryID, &s.CategoryCode,
			&s.CategoryName, &s.DurationMinutes, &s.IsShuffled, &s.QuestionsCount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) Attempts(ctx context.Context, candidateID uuid.UUID, groupIDs []uuid.UUID) ([]attemptRow, error) {
	rows, err := r.pool.Query(ctx, `
SELECT a.id, a.group_id, a.section_id, a.status, a.started_at, a.deadline_at, a.extension_minutes,
       a.submitted_at, a.score_points, a.max_points,
       (SELECT COALESCE(MAX(ca.client_seq),0) FROM candidate_answers ca WHERE ca.attempt_id = a.id)
FROM candidate_attempts a
WHERE a.candidate_id = $1 AND a.group_id = ANY($2::uuid[])`, candidateID, groupIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]attemptRow, 0, 16)
	for rows.Next() {
		var a attemptRow
		if err := rows.Scan(&a.ID, &a.GroupID, &a.SectionID, &a.Status, &a.StartedAt, &a.DeadlineAt,
			&a.ExtensionMinutes, &a.SubmittedAt, &a.ScorePoints, &a.MaxPoints, &a.LastClientSeq); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type agreementRow struct {
	GroupID uuid.UUID
	Hash    string
	At      time.Time
}

func (r *Repository) Agreements(ctx context.Context, candidateID uuid.UUID, groupIDs []uuid.UUID) ([]agreementRow, error) {
	rows, err := r.pool.Query(ctx, `
SELECT group_id, rules_version_hash, accepted_at FROM exam_agreements
WHERE candidate_id = $1 AND group_id = ANY($2::uuid[])`, candidateID, groupIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]agreementRow, 0, 8)
	for rows.Next() {
		var a agreementRow
		if err := rows.Scan(&a.GroupID, &a.Hash, &a.At); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GroupForCandidate returns a PUBLISHED group only when the candidate is a member.
func (r *Repository) GroupForCandidate(ctx context.Context, candidateID, groupID uuid.UUID) (groupRow, error) {
	var g groupRow
	err := r.pool.QueryRow(ctx, `
SELECT g.id, g.name, d.code, d.name, g.start_at, g.end_at, g.duration_minutes, g.latest_start_at,
       g.proctoring_level, g.violation_threshold, g.violation_action, g.pass_threshold_percent, g.score_visibility
FROM assessment_groups g
JOIN group_candidates gc ON gc.group_id = g.id AND gc.candidate_id = $1
JOIN divisions d ON d.id = g.division_id
WHERE g.id = $2 AND g.status = 'PUBLISHED' AND g.deleted_at IS NULL`, candidateID, groupID).
		Scan(&g.ID, &g.Name, &g.DivisionCode, &g.DivisionName, &g.StartAt, &g.EndAt,
			&g.DurationMinutes, &g.LatestStartAt, &g.ProctoringLevel, &g.ViolationThreshold,
			&g.ViolationAction, &g.PassThreshold, &g.ScoreVisibility)
	return g, err
}

func (r *Repository) AcceptedAt(ctx context.Context, candidateID, groupID uuid.UUID, hash string) (*time.Time, error) {
	var at time.Time
	err := r.pool.QueryRow(ctx, `
SELECT accepted_at FROM exam_agreements
WHERE candidate_id = $1 AND group_id = $2 AND rules_version_hash = $3`, candidateID, groupID, hash).Scan(&at)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &at, nil
}

// InsertAgreement stores one acceptance. created is false when it already existed.
func (r *Repository) InsertAgreement(ctx context.Context, tx pgx.Tx, groupID, candidateID uuid.UUID, hash, ip, ua string) (*time.Time, bool, error) {
	var at time.Time
	err := tx.QueryRow(ctx, `
INSERT INTO exam_agreements (id, group_id, candidate_id, rules_version_hash, ip_address, user_agent)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (group_id, candidate_id, rules_version_hash) DO NOTHING
RETURNING accepted_at`, ids.New(), groupID, candidateID, hash, nullString(ip), nullString(ua)).Scan(&at)
	if err == nil {
		return &at, true, nil
	}
	if err != pgx.ErrNoRows {
		return nil, false, err
	}
	ptr, err := r.AcceptedAt(ctx, candidateID, groupID, hash)
	if err != nil || ptr == nil {
		return nil, false, err
	}
	return ptr, false, nil
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
