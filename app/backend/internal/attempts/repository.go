package attempts

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/examrules"
	"assessmentlab/internal/groups"
	"assessmentlab/internal/platform/ids"
)

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const attemptCols = `a.id, a.group_id, a.section_id, a.candidate_id, a.status, a.is_auto_submitted,
a.started_at, a.deadline_at, a.extension_minutes, a.submitted_at, a.graded_at, a.score_points,
a.max_points, a.shuffle_seed, a.active_session_id, a.last_heartbeat_at, a.version,
a.ip_address, a.user_agent, a.result_notified_at`

func scanAttempt(row pgx.Row) (Attempt, error) {
	var a Attempt
	err := row.Scan(&a.ID, &a.GroupID, &a.SectionID, &a.CandidateID, &a.Status, &a.IsAutoSubmitted,
		&a.StartedAt, &a.DeadlineAt, &a.ExtensionMinutes, &a.SubmittedAt, &a.GradedAt, &a.ScorePoints,
		&a.MaxPoints, &a.ShuffleSeed, &a.ActiveSessionID, &a.LastHeartbeatAt, &a.Version,
		&a.IPAddress, &a.UserAgent, &a.ResultNotifiedAt)
	return a, err
}

const contextSelect = `
SELECT a.id, a.group_id, a.section_id, a.candidate_id, a.status, a.is_auto_submitted,
a.started_at, a.deadline_at, a.extension_minutes, a.submitted_at, a.graded_at, a.score_points,
a.max_points, a.shuffle_seed, a.active_session_id, a.last_heartbeat_at, a.version,
a.ip_address, a.user_agent, a.result_notified_at,
g.name, g.status, s.title, s.position, s.duration_minutes, s.is_shuffled, g.duration_minutes,
g.start_at, g.end_at, g.latest_start_at, g.proctoring_level, g.violation_threshold,
g.violation_action, g.pass_threshold_percent, g.score_visibility
FROM candidate_attempts a
JOIN assessment_groups g ON g.id = a.group_id
JOIN group_sections s ON s.id = a.section_id
`

func scanAttemptContext(row pgx.Row) (AttemptContext, error) {
	var a AttemptContext
	err := row.Scan(&a.ID, &a.GroupID, &a.SectionID, &a.CandidateID, &a.Status, &a.IsAutoSubmitted,
		&a.StartedAt, &a.DeadlineAt, &a.ExtensionMinutes, &a.SubmittedAt, &a.GradedAt, &a.ScorePoints,
		&a.MaxPoints, &a.ShuffleSeed, &a.ActiveSessionID, &a.LastHeartbeatAt, &a.Version,
		&a.IPAddress, &a.UserAgent, &a.ResultNotifiedAt,
		&a.GroupName, &a.GroupStatus, &a.SectionTitle, &a.SectionPosition, &a.SectionDuration, &a.IsShuffled,
		&a.GroupDuration, &a.StartAt, &a.EndAt, &a.LatestStartAt, &a.ProctoringLevel,
		&a.ViolationThreshold, &a.ViolationAction, &a.PassThreshold, &a.ScoreVisibility)
	return a, err
}

// SectionContext loads one section and its group, locking the group FOR SHARE.
func (r *Repository) SectionContext(ctx context.Context, tx pgx.Tx, sectionID uuid.UUID) (AttemptContext, error) {
	var out AttemptContext
	err := tx.QueryRow(ctx, `
SELECT s.id, s.group_id, s.position, s.title, s.duration_minutes, s.is_shuffled,
       g.status, g.start_at, g.end_at, g.duration_minutes, g.latest_start_at,
       g.proctoring_level, g.violation_threshold, g.violation_action,
       g.pass_threshold_percent, g.score_visibility, g.name
FROM group_sections s
JOIN assessment_groups g ON g.id = s.group_id
WHERE s.id = $1 AND g.deleted_at IS NULL
FOR SHARE OF g`, sectionID).
		Scan(&out.SectionID, &out.GroupID, &out.SectionPosition, &out.SectionTitle, &out.SectionDuration,
			&out.IsShuffled, &out.GroupStatus, &out.StartAt, &out.EndAt, &out.GroupDuration, &out.LatestStartAt,
			&out.ProctoringLevel, &out.ViolationThreshold, &out.ViolationAction, &out.PassThreshold,
			&out.ScoreVisibility, &out.GroupName)
	return out, err
}

func (r *Repository) GroupStatus(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM assessment_groups WHERE id = $1 AND deleted_at IS NULL`, groupID).Scan(&status)
	return status, err
}

func (r *Repository) IsMember(ctx context.Context, tx pgx.Tx, groupID, candidateID uuid.UUID) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM group_candidates WHERE group_id=$1 AND candidate_id=$2)`, groupID, candidateID).Scan(&ok)
	return ok, err
}

func (r *Repository) ExistingAttempt(ctx context.Context, tx pgx.Tx, sectionID, candidateID uuid.UUID) (Attempt, error) {
	return scanAttempt(tx.QueryRow(ctx, `SELECT `+attemptCols+` FROM candidate_attempts a
WHERE a.section_id = $1 AND a.candidate_id = $2 FOR UPDATE`, sectionID, candidateID))
}

func (r *Repository) GetAttempt(ctx context.Context, q queryer, id uuid.UUID) (AttemptContext, error) {
	return scanAttemptContext(q.QueryRow(ctx, contextSelect+` WHERE a.id = $1`, id))
}

func (r *Repository) GetAttemptForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID) (AttemptContext, error) {
	return scanAttemptContext(tx.QueryRow(ctx, contextSelect+` WHERE a.id = $1 FOR UPDATE OF a`, id))
}

func (r *Repository) PreviousSectionStatus(ctx context.Context, tx pgx.Tx, groupID uuid.UUID, position int, candidateID uuid.UUID) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `
SELECT COALESCE(a.status, '')
FROM group_sections s
LEFT JOIN candidate_attempts a ON a.section_id = s.id AND a.candidate_id = $3
WHERE s.group_id = $1 AND s.position = $2`, groupID, position, candidateID).Scan(&status)
	return status, err
}

func (r *Repository) SectionsForRules(ctx context.Context, q queryer, groupID uuid.UUID) ([]examrules.Section, error) {
	rows, err := q.Query(ctx, `SELECT position, duration_minutes FROM group_sections WHERE group_id=$1 ORDER BY position`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []examrules.Section
	for rows.Next() {
		var s examrules.Section
		if err := rows.Scan(&s.Position, &s.DurationMinutes); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) AgreementExists(ctx context.Context, q queryer, groupID, candidateID uuid.UUID, hash string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM exam_agreements WHERE group_id=$1 AND candidate_id=$2 AND rules_version_hash=$3)`,
		groupID, candidateID, hash).Scan(&ok)
	return ok, err
}

func (r *Repository) MaxPoints(ctx context.Context, tx pgx.Tx, sectionID uuid.UUID) (int, error) {
	var points int
	err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(points),0)::int FROM group_questions WHERE section_id=$1`, sectionID).Scan(&points)
	return points, err
}

func (r *Repository) InsertAttempt(ctx context.Context, tx pgx.Tx, a Attempt, sectionDuration, groupDuration *int, endAt *time.Time) (Attempt, error) {
	duration := sectionDuration
	if duration == nil {
		duration = groupDuration
	}
	if duration == nil && endAt == nil {
		return Attempt{}, errors.New("group has no duration or end_at")
	}
	return scanAttempt(tx.QueryRow(ctx, `
INSERT INTO candidate_attempts (id, group_id, section_id, candidate_id, started_at, deadline_at,
  max_points, shuffle_seed, active_session_id, last_heartbeat_at, ip_address, user_agent)
VALUES ($1,$2,$3,$4,NOW(),
  CASE WHEN $5::int IS NULL THEN $6::timestamptz
       ELSE LEAST(NOW() + make_interval(mins => $5), COALESCE($6::timestamptz, 'infinity')) END,
  $7,$8,$9,NOW(),$10,$11)
ON CONFLICT (section_id, candidate_id) DO NOTHING
RETURNING id, group_id, section_id, candidate_id, status, is_auto_submitted,
started_at, deadline_at, extension_minutes, submitted_at, graded_at, score_points,
max_points, shuffle_seed, active_session_id, last_heartbeat_at, version,
ip_address, user_agent, result_notified_at`, ids.New(), a.GroupID, a.SectionID, a.CandidateID, duration, endAt,
		a.MaxPoints, a.ShuffleSeed, a.ActiveSessionID, a.IPAddress, a.UserAgent))
}

func (r *Repository) ClaimSession(ctx context.Context, tx pgx.Tx, attemptID, sessionID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE candidate_attempts SET active_session_id=$2, last_heartbeat_at=NOW(), updated_at=NOW() WHERE id=$1`, attemptID, sessionID)
	return err
}

func (r *Repository) UpdateHeartbeat(ctx context.Context, tx pgx.Tx, attemptID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE candidate_attempts SET last_heartbeat_at=NOW(), updated_at=NOW() WHERE id=$1`, attemptID)
	return err
}

func (r *Repository) LastClientSeq(ctx context.Context, q queryer, attemptID uuid.UUID) (int64, error) {
	var seq int64
	err := q.QueryRow(ctx, `SELECT COALESCE(MAX(client_seq),0) FROM candidate_answers WHERE attempt_id=$1`, attemptID).Scan(&seq)
	return seq, err
}

func (r *Repository) Snapshots(ctx context.Context, q queryer, groupID, sectionID uuid.UUID) ([]groups.Snapshot, error) {
	rows, err := q.Query(ctx, `
SELECT snapshot FROM group_questions WHERE group_id=$1 AND section_id=$2 ORDER BY position`, groupID, sectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []groups.Snapshot
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if len(raw) == 0 {
			continue
		}
		var s groups.Snapshot
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

type AnswerRow struct {
	SelectedOptionID *uuid.UUID
	AnswerText       *string
	SourceCode       *string
	ClientSeq        int64
	IsMarked         bool
	Points           *int
	Feedback         *string
	ScoredBy         *uuid.UUID
	ScoredAt         *time.Time
}

func (r *Repository) Answers(ctx context.Context, q queryer, attemptID uuid.UUID) (map[uuid.UUID]AnswerRow, error) {
	rows, err := q.Query(ctx, `
SELECT question_id, selected_option_id, answer_text, source_code, client_seq, is_marked_for_review,
       points_awarded, feedback, scored_by, scored_at
FROM candidate_answers WHERE attempt_id=$1`, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID]AnswerRow)
	for rows.Next() {
		var qid uuid.UUID
		var a AnswerRow
		if err := rows.Scan(&qid, &a.SelectedOptionID, &a.AnswerText, &a.SourceCode, &a.ClientSeq, &a.IsMarked,
			&a.Points, &a.Feedback, &a.ScoredBy, &a.ScoredAt); err != nil {
			return nil, err
		}
		out[qid] = a
	}
	return out, rows.Err()
}

// UpsertAnswer applies a newer client_seq; applied=false means the request lost.
func (r *Repository) UpsertAnswer(ctx context.Context, tx pgx.Tx, attemptID, groupID, questionID uuid.UUID,
	selected *uuid.UUID, text, source *string, seq int64, marked bool) (bool, int64, time.Time, error) {
	var appliedSeq int64
	var updatedAt time.Time
	err := tx.QueryRow(ctx, `
INSERT INTO candidate_answers (attempt_id, group_id, question_id, selected_option_id, answer_text, source_code, client_seq, is_marked_for_review)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
ON CONFLICT (attempt_id, question_id) DO UPDATE
SET selected_option_id = EXCLUDED.selected_option_id,
    answer_text = CASE WHEN EXCLUDED.answer_text IS NULL THEN candidate_answers.answer_text ELSE EXCLUDED.answer_text END,
    source_code = CASE WHEN EXCLUDED.source_code IS NULL THEN candidate_answers.source_code ELSE EXCLUDED.source_code END,
    is_marked_for_review = EXCLUDED.is_marked_for_review,
    client_seq = EXCLUDED.client_seq,
    updated_at = NOW()
WHERE candidate_answers.client_seq < EXCLUDED.client_seq
RETURNING client_seq, updated_at`, attemptID, groupID, questionID, selected, text, source, seq, marked).
		Scan(&appliedSeq, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `SELECT client_seq, updated_at FROM candidate_answers WHERE attempt_id=$1 AND question_id=$2`, attemptID, questionID).
			Scan(&appliedSeq, &updatedAt)
		return false, appliedSeq, updatedAt, err
	}
	if err != nil {
		return false, 0, time.Time{}, err
	}
	return true, appliedSeq, updatedAt, nil
}

func (r *Repository) InsertEmptyAnswer(ctx context.Context, tx pgx.Tx, attemptID, groupID, questionID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
INSERT INTO candidate_answers (attempt_id, group_id, question_id, client_seq, points_awarded, scored_at)
VALUES ($1,$2,$3,0,0,NOW())
ON CONFLICT (attempt_id, question_id) DO NOTHING`, attemptID, groupID, questionID)
	return err
}

func (r *Repository) SetPoints(ctx context.Context, tx pgx.Tx, attemptID, questionID uuid.UUID, points int) error {
	_, err := tx.Exec(ctx, `
UPDATE candidate_answers SET points_awarded=$3, scored_at=NOW(), updated_at=NOW()
WHERE attempt_id=$1 AND question_id=$2 AND points_awarded IS NULL`, attemptID, questionID, points)
	return err
}

func (r *Repository) AllScored(ctx context.Context, q queryer, attemptID uuid.UUID) (bool, int, error) {
	var remaining int
	var total *int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM candidate_answers WHERE attempt_id=$1 AND points_awarded IS NULL`, attemptID).Scan(&remaining); err != nil {
		return false, 0, err
	}
	if err := q.QueryRow(ctx, `SELECT SUM(points_awarded) FROM candidate_answers WHERE attempt_id=$1`, attemptID).Scan(&total); err != nil {
		return false, 0, err
	}
	score := 0
	if total != nil {
		score = *total
	}
	return remaining == 0, score, nil
}

func (r *Repository) MarkSubmitted(ctx context.Context, tx pgx.Tx, attemptID uuid.UUID, status string, auto bool) error {
	_, err := tx.Exec(ctx, `
UPDATE candidate_attempts
SET status=$2, is_auto_submitted=$3, submitted_at=NOW(), updated_at=NOW()
WHERE id=$1 AND status='IN_PROGRESS'`, attemptID, status, auto)
	return err
}

func (r *Repository) MarkGraded(ctx context.Context, tx pgx.Tx, attemptID uuid.UUID, score int) error {
	_, err := tx.Exec(ctx, `
UPDATE candidate_attempts
SET status='GRADED', graded_at=COALESCE(graded_at,NOW()), score_points=$2, updated_at=NOW()
WHERE id=$1`, attemptID, score)
	return err
}

func (r *Repository) BumpVersion(ctx context.Context, tx pgx.Tx, attemptID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE candidate_attempts SET version=version+1, updated_at=NOW() WHERE id=$1`, attemptID)
	return err
}

func (r *Repository) InsertProctoring(ctx context.Context, tx pgx.Tx, attemptID uuid.UUID, id uuid.UUID, eventType string, occurred time.Time, details []byte) error {
	_, err := tx.Exec(ctx, `
INSERT INTO proctoring_events (id, attempt_id, event_type, occurred_at, details, created_at)
VALUES ($1,$2,$3,$4,$5::jsonb,NOW())
ON CONFLICT (id, created_at) DO NOTHING`, id, attemptID, eventType, occurred, string(details))
	return err
}

func (r *Repository) CountViolations(ctx context.Context, q queryer, attemptID uuid.UUID) (int, error) {
	var n int
	err := q.QueryRow(ctx, `
SELECT COUNT(DISTINCT id) FROM proctoring_events
WHERE attempt_id=$1 AND event_type IN ('TAB_HIDDEN','FULLSCREEN_EXIT','COPY','PASTE','SESSION_REPLACED')`, attemptID).Scan(&n)
	return n, err
}

func (r *Repository) InsertSystemFlag(ctx context.Context, tx pgx.Tx, attemptID uuid.UUID, reason string) (bool, error) {
	tag, err := tx.Exec(ctx, `
INSERT INTO attempt_flags (id, attempt_id, source, reason)
VALUES ($1,$2,'SYSTEM',$3)
ON CONFLICT DO NOTHING`, ids.New(), attemptID, reason)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repository) Flags(ctx context.Context, q queryer, attemptID uuid.UUID) ([]AttemptFlag, error) {
	rows, err := q.Query(ctx, `SELECT id, attempt_id, source, reason, created_by, created_at FROM attempt_flags WHERE attempt_id=$1 ORDER BY created_at`, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AttemptFlag{}
	for rows.Next() {
		var f AttemptFlag
		if err := rows.Scan(&f.ID, &f.AttemptID, &f.Source, &f.Reason, &f.CreatedBy, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *Repository) InsertFlag(ctx context.Context, tx pgx.Tx, attemptID uuid.UUID, reason string, actor uuid.UUID) error {
	_, err := tx.Exec(ctx, `INSERT INTO attempt_flags (id, attempt_id, source, reason, created_by) VALUES ($1,$2,'ADMIN',$3,$4)`,
		ids.New(), attemptID, reason, actor)
	return err
}

func (r *Repository) Extensions(ctx context.Context, q queryer, attemptID uuid.UUID) ([]TimeExtension, error) {
	rows, err := q.Query(ctx, `SELECT id, attempt_id, minutes, reason, created_by, created_at FROM attempt_time_extensions WHERE attempt_id=$1 ORDER BY created_at`, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TimeExtension{}
	for rows.Next() {
		var e TimeExtension
		if err := rows.Scan(&e.ID, &e.AttemptID, &e.Minutes, &e.Reason, &e.CreatedBy, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Repository) InsertExtension(ctx context.Context, tx pgx.Tx, e TimeExtension) error {
	_, err := tx.Exec(ctx, `INSERT INTO attempt_time_extensions (id, attempt_id, minutes, reason, created_by, created_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		e.ID, e.AttemptID, e.Minutes, e.Reason, e.CreatedBy, e.CreatedAt)
	return err
}

func (r *Repository) ExtendDeadline(ctx context.Context, tx pgx.Tx, attemptID uuid.UUID, minutes int) error {
	_, err := tx.Exec(ctx, `
UPDATE candidate_attempts
SET deadline_at = deadline_at + make_interval(mins => $2),
    extension_minutes = extension_minutes + $2, updated_at=NOW()
WHERE id=$1 AND status='IN_PROGRESS'`, attemptID, minutes)
	return err
}

func (r *Repository) SignalCounts(ctx context.Context, q queryer, attemptID uuid.UUID) (map[string]int, error) {
	rows, err := q.Query(ctx, `
SELECT event_type, count(DISTINCT id) FROM proctoring_events WHERE attempt_id=$1 GROUP BY event_type`, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int)
	for rows.Next() {
		var t string
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, rows.Err()
}

func (r *Repository) ProctoringEvents(ctx context.Context, q queryer, attemptID uuid.UUID, limit, offset int) ([]ProctoringEvent, error) {
	rows, err := q.Query(ctx, `
SELECT DISTINCT ON (id) id, event_type, occurred_at, created_at, details
FROM proctoring_events WHERE attempt_id=$1
ORDER BY id, created_at`, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []ProctoringEvent
	for rows.Next() {
		var e ProctoringEvent
		var raw []byte
		if err := rows.Scan(&e.ID, &e.EventType, &e.OccurredAt, &e.CreatedAt, &raw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &e.Details)
		all = append(all, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if offset >= len(all) {
		return []ProctoringEvent{}, nil
	}
	end := offset + limit
	if end > len(all) {
		end = len(all)
	}
	return all[offset:end], nil
}

func (r *Repository) InsertCodeRun(ctx context.Context, tx pgx.Tx, attemptID, questionID uuid.UUID, language, source string) (CodeRun, error) {
	id := ids.New()
	var created time.Time
	err := tx.QueryRow(ctx, `
INSERT INTO code_submissions (id, attempt_id, question_id, kind, code_language, source_code)
VALUES ($1,$2,$3,'RUN',$4,$5)
RETURNING created_at`, id, attemptID, questionID, language, source).Scan(&created)
	return CodeRun{ID: id, Status: "QUEUED", Results: []CodeRunResult{}, CreatedAt: created}, err
}

func (r *Repository) InsertScoreRun(ctx context.Context, tx pgx.Tx, attemptID, questionID uuid.UUID, language, source string) error {
	_, err := tx.Exec(ctx, `
INSERT INTO code_submissions (id, attempt_id, question_id, kind, code_language, source_code)
VALUES ($1,$2,$3,'SCORE',$4,$5)
ON CONFLICT (attempt_id, question_id) WHERE kind='SCORE' DO NOTHING`, ids.New(), attemptID, questionID, language, source)
	return err
}

func (r *Repository) CodeRuns(ctx context.Context, q queryer, attemptID, questionID uuid.UUID, limit int) ([]CodeRun, error) {
	rows, err := q.Query(ctx, `
SELECT id, status, passed_count, total_count, results, created_at, finished_at
FROM code_submissions WHERE attempt_id=$1 AND question_id=$2 AND kind='RUN'
ORDER BY created_at DESC LIMIT $3`, attemptID, questionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CodeRun{}
	for rows.Next() {
		var item CodeRun
		var raw []byte
		if err := rows.Scan(&item.ID, &item.Status, &item.PassedCount, &item.TotalCount, &raw, &item.CreatedAt, &item.FinishedAt); err != nil {
			return nil, err
		}
		var results []struct {
			Position      int    `json:"position"`
			IsHidden      bool   `json:"is_hidden"`
			Verdict       string `json:"verdict"`
			StdoutPreview string `json:"stdout_preview"`
			StderrPreview string `json:"stderr_preview"`
			DurationMS    int64  `json:"duration_ms"`
		}
		_ = json.Unmarshal(raw, &results)
		item.Results = []CodeRunResult{}
		for _, r := range results {
			if r.IsHidden {
				continue
			}
			item.Results = append(item.Results, CodeRunResult{Position: r.Position, Verdict: r.Verdict, StdoutPreview: r.StdoutPreview, StderrPreview: r.StderrPreview, DurationMS: r.DurationMS})
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
