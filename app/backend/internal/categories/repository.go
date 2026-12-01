package categories

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/platform/ids"
)

const columns = `id, code, name, status, created_by, updated_by, created_at, updated_at`

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func scan(row pgx.Row) (Category, error) {
	var c Category
	err := row.Scan(&c.ID, &c.Code, &c.Name, &c.Status, &c.CreatedBy, &c.UpdatedBy, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (r *Repository) List(ctx context.Context, status string) ([]Category, error) {
	rows, err := r.pool.Query(ctx, `
SELECT `+columns+` FROM categories
WHERE ($1 = '' OR status = $1)
ORDER BY code ASC`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Category, 0, 8)
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Category, error) {
	return scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM categories WHERE id = $1`, id))
}

func (r *Repository) GetForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Category, error) {
	return scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM categories WHERE id = $1 FOR UPDATE`, id))
}

func (r *Repository) Insert(ctx context.Context, tx pgx.Tx, code, name string, actor uuid.UUID) (Category, error) {
	return scan(tx.QueryRow(ctx, `
INSERT INTO categories (id, code, name, status, created_by, updated_by)
VALUES ($1, $2, $3, 'ACTIVE', $4, $4)
RETURNING `+columns, ids.New(), code, name, actor))
}

func (r *Repository) Update(ctx context.Context, tx pgx.Tx, id uuid.UUID, name, status string, actor uuid.UUID) (Category, error) {
	return scan(tx.QueryRow(ctx, `
UPDATE categories SET name = $2, status = $3, updated_by = $4, updated_at = NOW()
WHERE id = $1
RETURNING `+columns, id, name, status, actor))
}

// Active checks a category for a new section.
func (r *Repository) Active(ctx context.Context, tx pgx.Tx, id uuid.UUID) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM categories WHERE id = $1 AND status = 'ACTIVE')`, id).Scan(&ok)
	return ok, err
}
