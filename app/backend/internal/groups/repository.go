package groups

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/platform/ids"
)

const groupCols = `g.id, g.division_id, g.name, g.description, g.status, g.start_at, g.end_at,
g.published_at, g.published_by, g.closed_reason, g.archived_at, g.version,
g.duration_minutes, g.pass_threshold_percent, g.score_visibility, g.latest_start_at,
g.proctoring_level, g.violation_threshold, g.violation_action,
g.created_by, g.updated_by, g.created_at, g.updated_at, g.deleted_at`

const countsSelect = `,
(SELECT count(*) FROM group_candidates gc WHERE gc.group_id = g.id),
(SELECT count(*) FROM group_questions gq WHERE gq.group_id = g.id),
(SELECT COALESCE(sum(gq.points), 0)::int FROM group_questions gq WHERE gq.group_id = g.id)`

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func scanGroup(row pgx.Row) (Group, error) {
	var g Group
	err := row.Scan(&g.ID, &g.DivisionID, &g.Name, &g.Description, &g.Status, &g.StartAt, &g.EndAt,
		&g.PublishedAt, &g.PublishedBy, &g.ClosedReason, &g.ArchivedAt, &g.Version,
		&g.DurationMinutes, &g.PassThresholdPercent, &g.ScoreVisibility, &g.LatestStartAt,
		&g.ProctoringLevel, &g.ViolationThreshold, &g.ViolationAction,
		&g.CreatedBy, &g.UpdatedBy, &g.CreatedAt, &g.UpdatedAt, &g.DeletedAt,
		&g.DivisionCode, &g.DivisionName, &g.CandidatesCount, &g.QuestionsCount, &g.TotalPoints)
	return g, err
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Group, error) {
	return scanGroup(r.pool.QueryRow(ctx, `
SELECT `+groupCols+`, d.code, d.name`+countsSelect+`
FROM assessment_groups g JOIN divisions d ON d.id = g.division_id
WHERE g.id = $1 AND g.deleted_at IS NULL`, id))
}

func (r *Repository) GetForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Group, error) {
	return scanGroup(tx.QueryRow(ctx, `
SELECT `+groupCols+`, d.code, d.name, 0, 0, 0
FROM assessment_groups g JOIN divisions d ON d.id = g.division_id
WHERE g.id = $1 AND g.deleted_at IS NULL
FOR UPDATE OF g`, id))
}

func (r *Repository) Insert(ctx context.Context, tx pgx.Tx, g Group) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO assessment_groups (id, division_id, name, description, status, start_at, end_at, version, created_by, updated_by)
VALUES ($1, $2, $3, $4, 'DRAFT', $5, $6, 1, $7, $7)
RETURNING id`, ids.New(), g.DivisionID, g.Name, g.Description, g.StartAt, g.EndAt, g.CreatedBy).Scan(&id)
	return id, err
}

func (r *Repository) UpdateMetadata(ctx context.Context, tx pgx.Tx, id uuid.UUID, divisionID uuid.UUID, name string, description *string, startAt, endAt *time.Time,
	durationMinutes *int, passThreshold *int16, scoreVisibility string, latestStartAt *time.Time,
	proctoringLevel string, violationThreshold *int16, violationAction string, actor uuid.UUID) error {
	_, err := tx.Exec(ctx, `
UPDATE assessment_groups
SET division_id = $2, name = $3, description = $4, start_at = $5, end_at = $6,
    duration_minutes = $7, pass_threshold_percent = $8, score_visibility = $9,
    latest_start_at = $10, proctoring_level = $11, violation_threshold = $12,
    violation_action = $13,
    version = version + 1, updated_by = $14, updated_at = NOW()
WHERE id = $1`, id, divisionID, name, description, startAt, endAt,
		durationMinutes, passThreshold, scoreVisibility, latestStartAt,
		proctoringLevel, violationThreshold, violationAction, actor)
	return err
}

type ListRow struct {
	Group
}

func (r *Repository) List(ctx context.Context, f ListFilter) ([]Group, int64, error) {
	q := ""
	if f.Q != "" {
		q = "%" + escapeLike(f.Q) + "%"
	}
	args := []any{f.Status, f.DivisionID, q, f.Phase}
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM assessment_groups g
WHERE g.deleted_at IS NULL AND (`+filterClause+`)`, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
SELECT `+groupCols+`, d.code, d.name`+countsSelect+`
FROM assessment_groups g JOIN divisions d ON d.id = g.division_id
WHERE g.deleted_at IS NULL AND (`+filterClause+`)
ORDER BY g.created_at DESC, g.id DESC
LIMIT $5 OFFSET $6`, append(args, f.PageSize, (f.Page-1)*f.PageSize)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]Group, 0, f.PageSize)
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, g)
	}
	return out, total, rows.Err()
}

const filterClause = `($1 = '' OR g.status = $1)
  AND ($2::uuid IS NULL OR g.division_id = $2)
  AND ($3 = '' OR g.name ILIKE $3)
  AND ($4 = '' OR ($4 = 'UPCOMING' AND g.status = 'PUBLISHED' AND NOW() < g.start_at)
            OR ($4 = 'ONGOING' AND g.status = 'PUBLISHED' AND NOW() >= g.start_at AND NOW() < g.end_at)
            OR ($4 = 'ENDED' AND g.status = 'PUBLISHED' AND NOW() >= g.end_at))`

func (r *Repository) Transition(ctx context.Context, tx pgx.Tx, id uuid.UUID, status string, actor uuid.UUID) error {
	_, err := tx.Exec(ctx, `
UPDATE assessment_groups
SET status = $2, published_at = CASE WHEN $2 = 'PUBLISHED' THEN NOW() ELSE published_at END,
    published_by = CASE WHEN $2 = 'PUBLISHED' THEN $3 ELSE published_by END,
    version = version + 1, updated_by = $3, updated_at = NOW()
WHERE id = $1`, id, status, actor)
	return err
}

func (r *Repository) Unpublish(ctx context.Context, tx pgx.Tx, id, actor uuid.UUID) error {
	_, err := tx.Exec(ctx, `
UPDATE assessment_groups
SET status = 'DRAFT', published_at = NULL, published_by = NULL,
    version = version + 1, updated_by = $2, updated_at = NOW()
WHERE id = $1`, id, actor)
	return err
}

func (r *Repository) Close(ctx context.Context, tx pgx.Tx, id uuid.UUID, reason string, actor uuid.UUID) error {
	_, err := tx.Exec(ctx, `
UPDATE assessment_groups
SET end_at = NOW(), closed_reason = $2, version = version + 1, updated_by = $3, updated_at = NOW()
WHERE id = $1`, id, reason, actor)
	return err
}

func (r *Repository) Archive(ctx context.Context, tx pgx.Tx, id, actor uuid.UUID) error {
	_, err := tx.Exec(ctx, `
UPDATE assessment_groups
SET status = 'ARCHIVED', archived_at = NOW(), version = version + 1, updated_by = $2, updated_at = NOW()
WHERE id = $1`, id, actor)
	return err
}

func (r *Repository) SoftDelete(ctx context.Context, tx pgx.Tx, id, actor uuid.UUID) error {
	_, err := tx.Exec(ctx, `
UPDATE assessment_groups
SET deleted_at = NOW(), version = version + 1, updated_by = $2, updated_at = NOW()
WHERE id = $1 AND status = 'DRAFT' AND deleted_at IS NULL`, id, actor)
	return err
}

// ListCandidates returns members without PII masking (caller masks).
func (r *Repository) ListCandidates(ctx context.Context, groupID uuid.UUID) ([]CandidateRow, error) {
	rows, err := r.pool.Query(ctx, `
SELECT gc.candidate_id, c.full_name, c.email, c.phone, c.status, gc.created_at
FROM group_candidates gc JOIN candidates c ON c.id = gc.candidate_id
WHERE gc.group_id = $1
ORDER BY gc.created_at DESC, gc.candidate_id DESC`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CandidateRow
	for rows.Next() {
		var c CandidateRow
		if err := rows.Scan(&c.ID, &c.FullName, &c.Email, &c.Phone, &c.Status, &c.AddedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type CandidateRow struct {
	ID       uuid.UUID
	FullName string
	Email    string
	Phone    *string
	Status   string
	AddedAt  time.Time
}

func (r *Repository) MemberIDs(ctx context.Context, tx pgx.Tx, groupID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT candidate_id FROM group_candidates WHERE group_id = $1 AND candidate_id = ANY($2::uuid[])`, groupID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *Repository) AddCandidates(ctx context.Context, tx pgx.Tx, groupID, actor uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
INSERT INTO group_candidates (group_id, candidate_id, added_by)
SELECT $1, c.id, $2 FROM candidates c
WHERE c.id = ANY($3::uuid[]) AND c.status = 'ACTIVE' AND c.anonymized_at IS NULL
ON CONFLICT (group_id, candidate_id) DO NOTHING
RETURNING candidate_id`, groupID, actor, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *Repository) RemoveCandidate(ctx context.Context, tx pgx.Tx, groupID, candidateID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM group_candidates WHERE group_id = $1 AND candidate_id = $2`, groupID, candidateID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// LockPublishMembers locks candidate rows for the publish preconditions.
func (r *Repository) LockPublishMembers(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) ([]MemberState, error) {
	rows, err := tx.Query(ctx, `
SELECT c.id, c.status, c.anonymized_at
FROM group_candidates gc JOIN candidates c ON c.id = gc.candidate_id
WHERE gc.group_id = $1
ORDER BY c.id ASC
FOR SHARE OF c`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemberState
	for rows.Next() {
		var m MemberState
		if err := rows.Scan(&m.ID, &m.Status, &m.AnonymizedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

type MemberState struct {
	ID           uuid.UUID
	Status       string
	AnonymizedAt *time.Time
}

func (r *Repository) LockDivision(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM divisions WHERE id = $1 FOR SHARE`, id).Scan(&status)
	return status, err
}

// QuestionRow is a group_questions row with its optional snapshot.
type QuestionRow struct {
	QuestionID      uuid.UUID
	SectionID       uuid.UUID
	Position        int
	Points          int
	QuestionVersion *int
	Snapshot        []byte
}

func (r *Repository) ListQuestionRows(ctx context.Context, groupID uuid.UUID) ([]QuestionRow, error) {
	return r.listQuestionRows(ctx, r.pool, groupID)
}

func (r *Repository) ListQuestionRowsTx(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) ([]QuestionRow, error) {
	return r.listQuestionRows(ctx, tx, groupID)
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (r *Repository) listQuestionRows(ctx context.Context, q queryer, groupID uuid.UUID) ([]QuestionRow, error) {
	rows, err := q.Query(ctx, `
SELECT question_id, section_id, position, points, question_version, snapshot
FROM group_questions WHERE group_id = $1 ORDER BY position ASC`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []QuestionRow
	for rows.Next() {
		var row QuestionRow
		if err := rows.Scan(&row.QuestionID, &row.SectionID, &row.Position, &row.Points, &row.QuestionVersion, &row.Snapshot); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// HasSections reports whether the Phase 2 group_sections table exists. V1
// stays runnable with migrations 00001 only, while later migrations get a
// default section so V1 group question inserts keep working.
func (r *Repository) HasSections(ctx context.Context, tx pgx.Tx) (bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass('public.group_sections') IS NOT NULL`).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// EnsureDefaultSection creates "Bagian 1" with id = group_id when the Phase 2
// schema is present. It is idempotent.
func (r *Repository) EnsureDefaultSection(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) error {
	present, err := r.HasSections(ctx, tx)
	if err != nil || !present {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO group_sections (id, group_id, position, title)
VALUES ($1, $1, 1, 'Bagian 1')
ON CONFLICT (id) DO NOTHING`, groupID)
	return err
}

func (r *Repository) AddQuestions(ctx context.Context, tx pgx.Tx, groupID, actor uuid.UUID, ids []uuid.UUID, points int) ([]uuid.UUID, error) {
	var maxPos int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(position), 0) FROM group_questions WHERE group_id = $1`, groupID).Scan(&maxPos); err != nil {
		return nil, err
	}
	present, err := r.HasSections(ctx, tx)
	if err != nil {
		return nil, err
	}
	if present {
		if err := r.EnsureDefaultSection(ctx, tx, groupID); err != nil {
			return nil, err
		}
	}
	var added []uuid.UUID
	for i, id := range ids {
		var tag pgconn.CommandTag
		if present {
			tag, err = tx.Exec(ctx, `
INSERT INTO group_questions (group_id, section_id, question_id, position, points, added_by)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (group_id, question_id) DO NOTHING`, groupID, groupID, id, maxPos+i+1, points, actor)
		} else {
			tag, err = tx.Exec(ctx, `
INSERT INTO group_questions (group_id, question_id, position, points, added_by)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (group_id, question_id) DO NOTHING`, groupID, id, maxPos+i+1, points, actor)
		}
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() > 0 {
			added = append(added, id)
		}
	}
	return added, nil
}

func (r *Repository) RemoveQuestion(ctx context.Context, tx pgx.Tx, groupID, questionID uuid.UUID) (int, error) {
	var position int
	err := tx.QueryRow(ctx, `DELETE FROM group_questions WHERE group_id = $1 AND question_id = $2 RETURNING position`, groupID, questionID).Scan(&position)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `SET CONSTRAINTS uq_group_questions_position DEFERRED`); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
UPDATE group_questions SET position = position - 1, updated_at = NOW()
WHERE group_id = $1 AND position > $2`, groupID, position); err != nil {
		return 0, err
	}
	return position, nil
}

func (r *Repository) ReorderQuestions(ctx context.Context, tx pgx.Tx, groupID uuid.UUID, ids []uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SET CONSTRAINTS uq_group_questions_position DEFERRED`); err != nil {
		return err
	}
	for i, id := range ids {
		tag, err := tx.Exec(ctx, `UPDATE group_questions SET position = $3, updated_at = NOW() WHERE group_id = $1 AND question_id = $2`, groupID, id, i+1)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
	}
	return nil
}

func (r *Repository) SetSnapshot(ctx context.Context, tx pgx.Tx, groupID, questionID uuid.UUID, version int, snapshot []byte) error {
	_, err := tx.Exec(ctx, `
UPDATE group_questions SET snapshot = $3, question_version = $4, updated_at = NOW()
WHERE group_id = $1 AND question_id = $2`, groupID, questionID, string(snapshot), version)
	return err
}

func (r *Repository) ClearSnapshots(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) error {
	_, err := tx.Exec(ctx, `
UPDATE group_questions SET snapshot = NULL, question_version = NULL, updated_at = NOW()
WHERE group_id = $1`, groupID)
	return err
}

// LockPublishQuestions locks every question used by the group.
func (r *Repository) LockPublishQuestions(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) ([]MemberState, error) {
	rows, err := tx.Query(ctx, `
SELECT q.id, q.status, q.deleted_at
FROM group_questions gq JOIN questions q ON q.id = gq.question_id
WHERE gq.group_id = $1
ORDER BY q.id ASC
FOR SHARE OF q`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemberState
	for rows.Next() {
		var m MemberState
		if err := rows.Scan(&m.ID, &m.Status, &m.AnonymizedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *Repository) CandidateGroups(ctx context.Context, candidateID uuid.UUID) ([]CandidateGroupRow, error) {
	rows, err := r.pool.Query(ctx, `
SELECT g.id, g.name, d.code, d.name, g.status, g.start_at, g.end_at, gc.created_at
FROM group_candidates gc
JOIN assessment_groups g ON g.id = gc.group_id
JOIN divisions d ON d.id = g.division_id
WHERE gc.candidate_id = $1 AND g.deleted_at IS NULL
ORDER BY gc.created_at DESC`, candidateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CandidateGroupRow
	for rows.Next() {
		var row CandidateGroupRow
		if err := rows.Scan(&row.ID, &row.Name, &row.DivisionCode, &row.DivisionName, &row.Status, &row.StartAt, &row.EndAt, &row.AddedAt); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

type CandidateGroupRow struct {
	ID           uuid.UUID
	Name         string
	DivisionCode string
	DivisionName string
	Status       string
	StartAt      *time.Time
	EndAt        *time.Time
	AddedAt      time.Time
}

func escapeLike(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', '%', '_':
			out = append(out, '\\')
		}
		out = append(out, s[i])
	}
	return string(out)
}

// ListSections returns ordered sections with their question ids.
func (r *Repository) ListSections(ctx context.Context, groupID uuid.UUID) ([]Section, error) {
	rows, err := r.pool.Query(ctx, `
SELECT s.id, s.group_id, s.position, s.title, s.category_id, c.code,
       s.duration_minutes, s.is_shuffled,
       COALESCE(array_agg(gq.question_id ORDER BY gq.position) FILTER (WHERE gq.question_id IS NOT NULL), '{}'::uuid[])
FROM group_sections s
LEFT JOIN categories c ON c.id = s.category_id
LEFT JOIN group_questions gq ON gq.section_id = s.id AND gq.group_id = s.group_id
WHERE s.group_id = $1
GROUP BY s.id, s.group_id, s.position, s.title, s.category_id, c.code, s.duration_minutes, s.is_shuffled
ORDER BY s.position ASC`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Section, 0, 10)
	for rows.Next() {
		var s Section
		if err := rows.Scan(&s.ID, &s.GroupID, &s.Position, &s.Title, &s.CategoryID, &s.CategoryCode,
			&s.DurationMinutes, &s.IsShuffled, &s.QuestionIDs); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// QuestionIDsInGroup returns every group question id.
func (r *Repository) QuestionIDsInGroup(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) (map[uuid.UUID]struct{}, error) {
	rows, err := tx.Query(ctx, `SELECT question_id FROM group_questions WHERE group_id = $1`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID]struct{})
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = struct{}{}
	}
	return out, rows.Err()
}

// ReplaceSections rewrites section rows, question membership, and global
// question positions in one transaction. The caller validates the input.
func (r *Repository) ReplaceSections(ctx context.Context, tx pgx.Tx, groupID, actor uuid.UUID, sections []SectionInput) ([]uuid.UUID, error) {
	if _, err := tx.Exec(ctx, `SET CONSTRAINTS uq_group_sections_position DEFERRED`); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `SET CONSTRAINTS uq_group_questions_position DEFERRED`); err != nil {
		return nil, err
	}

	existingRows, err := tx.Query(ctx, `SELECT id FROM group_sections WHERE group_id = $1 FOR UPDATE`, groupID)
	if err != nil {
		return nil, err
	}
	existing := make(map[uuid.UUID]struct{})
	for existingRows.Next() {
		var id uuid.UUID
		if err := existingRows.Scan(&id); err != nil {
			existingRows.Close()
			return nil, err
		}
		existing[id] = struct{}{}
	}
	existingRows.Close()
	if err := existingRows.Err(); err != nil {
		return nil, err
	}

	finalIDs := make([]uuid.UUID, 0, len(sections))
	seen := make(map[uuid.UUID]struct{}, len(sections))
	globalPosition := 1
	for i, sec := range sections {
		id := uuid.Nil
		if sec.ID != nil {
			id = *sec.ID
			if _, ok := existing[id]; !ok {
				return nil, pgx.ErrNoRows
			}
		} else {
			id = newSectionID()
		}
		if _, dup := seen[id]; dup {
			return nil, pgx.ErrNoRows
		}
		seen[id] = struct{}{}
		position := i + 1
		if sec.ID != nil {
			if _, err := tx.Exec(ctx, `
UPDATE group_sections
SET position = $3, title = $4, category_id = $5, duration_minutes = $6, is_shuffled = $7, updated_at = NOW()
WHERE id = $1 AND group_id = $2`, id, groupID, position, sec.Title, sec.CategoryID, sec.DurationMinutes, sec.IsShuffled); err != nil {
				return nil, err
			}
		} else {
			if _, err := tx.Exec(ctx, `
INSERT INTO group_sections (id, group_id, position, title, category_id, duration_minutes, is_shuffled)
VALUES ($1, $2, $3, $4, $5, $6, $7)`, id, groupID, position, sec.Title, sec.CategoryID, sec.DurationMinutes, sec.IsShuffled); err != nil {
				return nil, err
			}
		}
		for _, questionID := range sec.QuestionIDs {
			if _, err := tx.Exec(ctx, `
UPDATE group_questions
SET section_id = $3, position = $4, updated_at = NOW()
WHERE group_id = $1 AND question_id = $2`, groupID, questionID, id, globalPosition); err != nil {
				return nil, err
			}
			globalPosition++
		}
		finalIDs = append(finalIDs, id)
	}
	if len(finalIDs) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM group_sections WHERE group_id = $1 AND id <> ALL($2::uuid[])`, groupID, finalIDs); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `
UPDATE assessment_groups SET version = version + 1, updated_by = $2, updated_at = NOW() WHERE id = $1`, groupID, actor); err != nil {
		return nil, err
	}
	return finalIDs, nil
}

func newSectionID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}
