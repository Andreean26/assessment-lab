package divisions

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/platform/ids"
)

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

const columns = `id, code, name, status, created_at, updated_at`

func scan(row pgx.Row) (Division, error) {
	var d Division
	err := row.Scan(&d.ID, &d.Code, &d.Name, &d.Status, &d.CreatedAt, &d.UpdatedAt)
	return d, err
}

func (r *Repository) Insert(ctx context.Context, tx pgx.Tx, code, name string, actor uuid.UUID) (Division, error) {
	d, err := scan(tx.QueryRow(ctx, `
INSERT INTO divisions (id, code, name, status, created_by, updated_by)
VALUES ($1, $2, $3, 'ACTIVE', $4, $4)
RETURNING `+columns, ids.New(), code, name, actor))
	return d, err
}

func (r *Repository) Update(ctx context.Context, tx pgx.Tx, id uuid.UUID, name, status string, actor uuid.UUID) (Division, error) {
	return scan(tx.QueryRow(ctx, `
UPDATE divisions SET name = $2, status = $3, updated_by = $4, updated_at = NOW()
WHERE id = $1
RETURNING `+columns, id, name, status, actor))
}

func (r *Repository) GetForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Division, error) {
	return scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM divisions WHERE id = $1 FOR UPDATE`, id))
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Division, error) {
	return scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM divisions WHERE id = $1`, id))
}

func (r *Repository) List(ctx context.Context, status string) ([]Division, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM divisions
WHERE ($1 = '' OR status = $1)
ORDER BY code ASC`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Division, 0, 16)
	for rows.Next() {
		d, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func isUnique(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == "23505" && (constraint == "" || pgErr.ConstraintName == constraint)
}
