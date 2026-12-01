package candidates

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/platform/ids"
)

const columns = `id, full_name, email, phone, notes, status, version, anonymized_at, created_by, updated_by, created_at, updated_at`

const (
	insertSQL = `
INSERT INTO candidates (id, full_name, email, phone, notes, status, version, created_by, updated_by)
VALUES ($1, $2, $3, $4, $5, 'ACTIVE', 1, $6, $6)`

	getSQL       = `SELECT ` + columns + ` FROM candidates WHERE id = $1`
	getForUpdSQL = `SELECT ` + columns + ` FROM candidates WHERE id = $1 FOR UPDATE`

	updateSQL = `
UPDATE candidates
SET full_name = $3, email = $4, phone = $5, notes = $6, version = version + 1, updated_by = $7, updated_at = NOW()
WHERE id = $1 AND version = $2 AND anonymized_at IS NULL
RETURNING ` + columns

	statusSQL = `
UPDATE candidates
SET status = $2, version = version + 1, updated_by = $3, updated_at = NOW()
WHERE id = $1 AND anonymized_at IS NULL
RETURNING ` + columns

	anonymizeSQL = `
UPDATE candidates
SET full_name = 'Anonymized Candidate #' || substring(id::text, 1, 8),
    email = 'anon-' || id::text || '@redacted.invalid',
    phone = NULL, notes = NULL, google_sub = NULL, last_login_at = NULL,
    status = 'INACTIVE', anonymized_at = NOW(),
    version = version + 1, updated_by = $2, updated_at = NOW()
WHERE id = $1 AND anonymized_at IS NULL
RETURNING ` + columns

	listSQL = `SELECT ` + columns + ` FROM candidates
WHERE ($1 = '' OR status = $1)
  AND ($2 = '' OR full_name ILIKE $2 OR ($3 AND (email ILIKE $2 OR COALESCE(phone, '') ILIKE $2)))
ORDER BY created_at DESC, id DESC
LIMIT $4 OFFSET $5`

	countSQL = `SELECT count(*) FROM candidates
WHERE ($1 = '' OR status = $1)
  AND ($2 = '' OR full_name ILIKE $2 OR ($3 AND (email ILIKE $2 OR COALESCE(phone, '') ILIKE $2)))`
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func scan(row pgx.Row) (Candidate, error) {
	var c Candidate
	err := row.Scan(&c.ID, &c.FullName, &c.Email, &c.Phone, &c.Notes, &c.Status, &c.Version,
		&c.AnonymizedAt, &c.CreatedBy, &c.UpdatedBy, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (r *Repository) Insert(ctx context.Context, tx pgx.Tx, c Candidate) (Candidate, error) {
	return scan(tx.QueryRow(ctx, insertSQL+" RETURNING "+columns,
		ids.New(), c.FullName, c.Email, c.Phone, c.Notes, c.CreatedBy))
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Candidate, error) {
	return scan(r.pool.QueryRow(ctx, getSQL, id))
}

func (r *Repository) GetForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Candidate, error) {
	return scan(tx.QueryRow(ctx, getForUpdSQL, id))
}

func (r *Repository) Update(ctx context.Context, tx pgx.Tx, c Candidate, actor uuid.UUID) (Candidate, error) {
	return scan(tx.QueryRow(ctx, updateSQL, c.ID, c.Version, c.FullName, c.Email, c.Phone, c.Notes, actor))
}

func (r *Repository) SetStatus(ctx context.Context, tx pgx.Tx, id uuid.UUID, status string, actor uuid.UUID) (Candidate, error) {
	return scan(tx.QueryRow(ctx, statusSQL, id, status, actor))
}

func (r *Repository) Anonymize(ctx context.Context, tx pgx.Tx, id, actor uuid.UUID) (Candidate, error) {
	return scan(tx.QueryRow(ctx, anonymizeSQL, id, actor))
}

func (r *Repository) List(ctx context.Context, f ListFilter) ([]Candidate, int64, error) {
	q := ""
	if f.Q != "" {
		q = "%" + escapeLike(f.Q) + "%"
	}
	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, f.Status, q, f.CanPIISearch).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, listSQL, f.Status, q, f.CanPIISearch, f.PageSize, (f.Page-1)*f.PageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]Candidate, 0, f.PageSize)
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	return out, total, rows.Err()
}

// LockForGroup validates and locks candidates for bulk group membership. Rows
// are locked in ascending id order to avoid deadlocks.
func (r *Repository) LockForGroup(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) ([]Candidate, error) {
	rows, err := tx.Query(ctx, `SELECT `+columns+` FROM candidates WHERE id = ANY($1::uuid[]) ORDER BY id ASC FOR SHARE`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Candidate
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == "23505" && pgErr.ConstraintName == "uq_candidates_email"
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
