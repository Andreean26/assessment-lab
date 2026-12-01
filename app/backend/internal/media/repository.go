package media

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/platform/ids"
)

const columns = `id, bucket, object_key, content_type, size_bytes, checksum_sha256, original_filename, status, uploaded_by, created_at, updated_at, deleted_at`

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func scan(row pgx.Row) (Media, error) {
	var m Media
	err := row.Scan(&m.ID, &m.Bucket, &m.ObjectKey, &m.ContentType, &m.SizeBytes, &m.ChecksumSHA256,
		&m.OriginalFilename, &m.Status, &m.UploadedBy, &m.CreatedAt, &m.UpdatedAt, &m.DeletedAt)
	return m, err
}

func (r *Repository) Insert(ctx context.Context, tx pgx.Tx, m Media) (Media, error) {
	return scan(tx.QueryRow(ctx, `
INSERT INTO media_objects (id, bucket, object_key, content_type, size_bytes, checksum_sha256, original_filename, status, uploaded_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, 'PENDING', $8)
RETURNING `+columns, ids.New(), m.Bucket, m.ObjectKey, m.ContentType, m.SizeBytes, m.ChecksumSHA256, m.OriginalFilename, m.UploadedBy))
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Media, error) {
	return scan(r.pool.QueryRow(ctx, `SELECT `+columns+` FROM media_objects WHERE id = $1 AND deleted_at IS NULL`, id))
}

func (r *Repository) MarkAttached(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) error {
	_, err := tx.Exec(ctx, `
UPDATE media_objects SET status = 'ATTACHED', updated_at = NOW()
WHERE id = ANY($1::uuid[]) AND deleted_at IS NULL`, ids)
	return err
}

// MarkAttachedTx is the questions-module port entry point.
func (r *Repository) MarkAttachedTx(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) error {
	return r.MarkAttached(ctx, tx, ids)
}

func IsNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
