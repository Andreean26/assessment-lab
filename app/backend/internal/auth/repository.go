package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/platform/ids"
)

const refreshColumns = `id, family_id, user_id, token_hash, replaced_by_id, user_agent, ip_address,
expires_at, absolute_expires_at, last_used_at, revoked_at, revoked_reason, created_at, updated_at`

const (
	getByHashForUpd = `SELECT ` + refreshColumns + ` FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`
	insertRefresh   = `
INSERT INTO refresh_tokens (id, family_id, user_id, token_hash, user_agent, ip_address, expires_at, absolute_expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	markRotated = `
UPDATE refresh_tokens
SET replaced_by_id = $2, revoked_at = NOW(), revoked_reason = 'ROTATED', last_used_at = NOW(), updated_at = NOW()
WHERE id = $1 AND revoked_at IS NULL`
	revokeFamily = `
UPDATE refresh_tokens
SET revoked_at = NOW(), revoked_reason = $2, updated_at = NOW()
WHERE family_id = $1 AND revoked_at IS NULL`
	revokeAllForUser = `
UPDATE refresh_tokens
SET revoked_at = NOW(), revoked_reason = $2, updated_at = NOW()
WHERE user_id = $1 AND revoked_at IS NULL`
)

type RefreshRepository struct{ pool *pgxpool.Pool }

func NewRefreshRepository(pool *pgxpool.Pool) *RefreshRepository {
	return &RefreshRepository{pool: pool}
}

func scanRefresh(row pgx.Row) (RefreshToken, error) {
	var t RefreshToken
	err := row.Scan(&t.ID, &t.FamilyID, &t.UserID, &t.TokenHash, &t.ReplacedByID, &t.UserAgent, &t.IPAddress,
		&t.ExpiresAt, &t.AbsoluteExpiry, &t.LastUsedAt, &t.RevokedAt, &t.RevokedReason, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

func (r *RefreshRepository) GetByHashForUpdate(ctx context.Context, tx pgx.Tx, hash string) (RefreshToken, error) {
	return scanRefresh(tx.QueryRow(ctx, getByHashForUpd, hash))
}

func (r *RefreshRepository) Insert(ctx context.Context, tx pgx.Tx, t RefreshToken) (RefreshToken, error) {
	row, err := scanRefresh(tx.QueryRow(ctx, insertRefresh+" RETURNING "+refreshColumns,
		ids.New(), t.FamilyID, t.UserID, t.TokenHash, t.UserAgent, t.IPAddress, t.ExpiresAt, t.AbsoluteExpiry))
	if err != nil {
		return RefreshToken{}, fmt.Errorf("insert refresh token: %w", err)
	}
	return row, nil
}

func (r *RefreshRepository) MarkRotated(ctx context.Context, tx pgx.Tx, oldID, newID uuid.UUID) error {
	tag, err := tx.Exec(ctx, markRotated, oldID, newID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("auth: refresh token was already rotated")
	}
	return nil
}

func (r *RefreshRepository) RevokeFamily(ctx context.Context, tx pgx.Tx, familyID uuid.UUID, reason string) error {
	_, err := tx.Exec(ctx, revokeFamily, familyID, reason)
	return err
}

func (r *RefreshRepository) RevokeAllForUser(ctx context.Context, tx pgx.Tx, userID uuid.UUID, reason string) error {
	_, err := tx.Exec(ctx, revokeAllForUser, userID, reason)
	return err
}
