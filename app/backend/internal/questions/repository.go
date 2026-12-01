package questions

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/platform/ids"
)

const columns = `id, type, body, difficulty, tags, answer_guideline, code_language, starter_code, status, version, created_by, updated_by, created_at, updated_at, deleted_at`

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func scan(row pgx.Row) (Question, error) {
	var q Question
	err := row.Scan(&q.ID, &q.Type, &q.Body, &q.Difficulty, &q.Tags, &q.AnswerGuideline,
		&q.CodeLanguage, &q.StarterCode, &q.Status,
		&q.Version, &q.CreatedBy, &q.UpdatedBy, &q.CreatedAt, &q.UpdatedAt, &q.DeletedAt)
	return q, err
}

func (r *Repository) Insert(ctx context.Context, tx pgx.Tx, q Question) (Question, error) {
	return scan(tx.QueryRow(ctx, `
INSERT INTO questions (id, type, body, difficulty, tags, answer_guideline, code_language, starter_code, status, version, created_by, updated_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'ACTIVE', 1, $9, $9)
RETURNING `+columns, ids.New(), q.Type, q.Body, q.Difficulty, q.Tags, q.AnswerGuideline, q.CodeLanguage, q.StarterCode, q.CreatedBy))
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Question, error) {
	return scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM questions WHERE id = $1`, id))
}

func (r *Repository) GetForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Question, error) {
	return scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM questions WHERE id = $1 FOR UPDATE`, id))
}

func (r *Repository) Update(ctx context.Context, tx pgx.Tx, q Question, actor uuid.UUID) (Question, error) {
	return scan(tx.QueryRow(ctx, `
UPDATE questions
SET type = $3, body = $4, difficulty = $5, tags = $6, answer_guideline = $7,
    code_language = $8, starter_code = $9,
    version = version + 1, updated_by = $10, updated_at = NOW()
WHERE id = $1 AND version = $2 AND deleted_at IS NULL
RETURNING `+columns, q.ID, q.Version, q.Type, q.Body, q.Difficulty, q.Tags, q.AnswerGuideline, q.CodeLanguage, q.StarterCode, actor))
}

func (r *Repository) SetStatus(ctx context.Context, tx pgx.Tx, id uuid.UUID, status string, actor uuid.UUID) (Question, error) {
	return scan(tx.QueryRow(ctx, `
UPDATE questions SET status = $2, version = version + 1, updated_by = $3, updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING `+columns, id, status, actor))
}

func (r *Repository) SoftDelete(ctx context.Context, tx pgx.Tx, id, actor uuid.UUID) error {
	tag, err := tx.Exec(ctx, `
UPDATE questions SET deleted_at = NOW(), version = version + 1, updated_by = $2, updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL`, id, actor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteOptions(ctx context.Context, tx pgx.Tx, questionID uuid.UUID) error {
	_, err := tx.Exec(ctx, `DELETE FROM question_options WHERE question_id = $1`, questionID)
	return err
}

func (r *Repository) InsertOptions(ctx context.Context, tx pgx.Tx, questionID uuid.UUID, opts []Option) error {
	for _, o := range opts {
		if _, err := tx.Exec(ctx, `
INSERT INTO question_options (id, question_id, position, body, is_correct, weight)
VALUES ($1, $2, $3, $4, $5, $6)`, ids.New(), questionID, o.Position, o.Body, o.IsCorrect, o.Weight); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) DeleteAttachments(ctx context.Context, tx pgx.Tx, questionID uuid.UUID) error {
	_, err := tx.Exec(ctx, `DELETE FROM question_attachments WHERE question_id = $1`, questionID)
	return err
}

func (r *Repository) InsertAttachments(ctx context.Context, tx pgx.Tx, questionID uuid.UUID, mediaIDs []uuid.UUID) error {
	for i, mediaID := range mediaIDs {
		if _, err := tx.Exec(ctx, `
INSERT INTO question_attachments (question_id, media_id, position)
VALUES ($1, $2, $3)`, questionID, mediaID, i+1); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) LoadOptions(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]Option, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, question_id, position, body, is_correct, weight FROM question_options
WHERE question_id = ANY($1::uuid[]) ORDER BY question_id, position`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID][]Option, len(ids))
	for rows.Next() {
		var o Option
		if err := rows.Scan(&o.ID, &o.QuestionID, &o.Position, &o.Body, &o.IsCorrect, &o.Weight); err != nil {
			return nil, err
		}
		out[o.QuestionID] = append(out[o.QuestionID], o)
	}
	return out, rows.Err()
}

func (r *Repository) LoadAttachments(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]Attachment, error) {
	rows, err := r.pool.Query(ctx, `
SELECT question_id, media_id, position FROM question_attachments
WHERE question_id = ANY($1::uuid[]) ORDER BY question_id, position`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID][]Attachment, len(ids))
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.QuestionID, &a.MediaID, &a.Position); err != nil {
			return nil, err
		}
		out[a.QuestionID] = append(out[a.QuestionID], a)
	}
	return out, rows.Err()
}

func (r *Repository) UsageCounts(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	rows, err := r.pool.Query(ctx, `
SELECT question_id, count(*) FROM group_questions WHERE question_id = ANY($1::uuid[]) GROUP BY question_id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID]int, len(ids))
	for rows.Next() {
		var id uuid.UUID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func (r *Repository) UsageCount(ctx context.Context, id uuid.UUID) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM group_questions WHERE question_id = $1`, id).Scan(&n)
	return n, err
}

type ListRow struct {
	Question
	UsedInGroups int
}

func (r *Repository) List(ctx context.Context, f ListFilter) ([]ListRow, int64, error) {
	q := ""
	if f.Q != "" {
		q = "%" + escapeLike(f.Q) + "%"
	}
	args := []any{f.Status, f.Type, f.Difficulty, q, f.Tag}
	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, listSQL, append(args, f.PageSize, (f.Page-1)*f.PageSize)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]ListRow, 0, f.PageSize)
	for rows.Next() {
		var q Question
		var used int
		if err := rows.Scan(&q.ID, &q.Type, &q.Body, &q.Difficulty, &q.Tags, &q.AnswerGuideline,
			&q.CodeLanguage, &q.StarterCode, &q.Status,
			&q.Version, &q.CreatedBy, &q.UpdatedBy, &q.CreatedAt, &q.UpdatedAt, &q.DeletedAt, &used); err != nil {
			return nil, 0, err
		}
		out = append(out, ListRow{Question: q, UsedInGroups: used})
	}
	return out, total, rows.Err()
}

const filterSQL = `
WHERE deleted_at IS NULL
  AND ($1 = '' OR status = $1)
  AND ($2 = '' OR type = $2)
  AND ($3 = '' OR difficulty = $3)
  AND ($4 = '' OR body ILIKE $4)
  AND ($5 = '' OR $5 = ANY(tags))`

const countSQL = `SELECT count(*) FROM questions ` + filterSQL

const listSQL = `SELECT ` + columns + `, (SELECT count(*) FROM group_questions gq WHERE gq.question_id = questions.id)
FROM questions ` + filterSQL + `
ORDER BY created_at DESC, id DESC
LIMIT $6 OFFSET $7`

// LockForGroup validates question eligibility for a bulk add. Lock order is
// ascending id to avoid deadlocks.
func (r *Repository) LockForGroup(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) ([]Question, error) {
	rows, err := tx.Query(ctx, `SELECT `+columns+` FROM questions WHERE id = ANY($1::uuid[]) ORDER BY id ASC FOR SHARE`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Question
	for rows.Next() {
		q, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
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

// LoadTestCases returns test cases grouped by question id.
func (r *Repository) LoadTestCases(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]TestCase, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, question_id, position, input, expected_output, is_hidden
FROM question_test_cases WHERE question_id = ANY($1::uuid[])
ORDER BY question_id, position`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID][]TestCase, len(ids))
	for rows.Next() {
		var tc TestCase
		if err := rows.Scan(&tc.ID, &tc.QuestionID, &tc.Position, &tc.Input, &tc.ExpectedOutput, &tc.IsHidden); err != nil {
			return nil, err
		}
		out[tc.QuestionID] = append(out[tc.QuestionID], tc)
	}
	return out, rows.Err()
}

func (r *Repository) LoadTestCasesFor(ctx context.Context, questionID uuid.UUID) ([]TestCase, error) {
	m, err := r.LoadTestCases(ctx, []uuid.UUID{questionID})
	if err != nil {
		return nil, err
	}
	return m[questionID], nil
}

func (r *Repository) DeleteTestCases(ctx context.Context, tx pgx.Tx, questionID uuid.UUID) error {
	_, err := tx.Exec(ctx, `DELETE FROM question_test_cases WHERE question_id = $1`, questionID)
	return err
}

func (r *Repository) InsertTestCases(ctx context.Context, tx pgx.Tx, questionID uuid.UUID, cases []TestCaseInput) error {
	for _, tc := range cases {
		if _, err := tx.Exec(ctx, `
INSERT INTO question_test_cases (id, question_id, position, input, expected_output, is_hidden)
VALUES ($1, $2, $3, $4, $5, $6)`, ids.New(), questionID, tc.Position, tc.Input, tc.ExpectedOutput, tc.IsHidden); err != nil {
			return err
		}
	}
	return nil
}

// BumpVersion increments a question version after test cases are replaced.
func (r *Repository) BumpVersion(ctx context.Context, tx pgx.Tx, id uuid.UUID, actor uuid.UUID) (int, error) {
	var version int
	err := tx.QueryRow(ctx, `
UPDATE questions SET version = version + 1, updated_by = $2, updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING version`, id, actor).Scan(&version)
	return version, err
}
