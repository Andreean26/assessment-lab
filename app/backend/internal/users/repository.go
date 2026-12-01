package users

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/platform/ids"
)

const userColumns = `id, email, full_name, avatar_url, google_sub, role, status, invited_by, last_login_at, created_at, updated_at`

const (
	insertSQL = `
INSERT INTO users (id, email, full_name, role, status, invited_by)
VALUES ($1, $2, $3, $4, 'INVITED', $5)`
	getByIDSQL       = `SELECT ` + userColumns + ` FROM users WHERE id = $1`
	getByIDForUpdSQL = `SELECT ` + userColumns + ` FROM users WHERE id = $1 FOR UPDATE`
	getStatusSQL     = `SELECT role, status FROM users WHERE id = $1`
	getByEmailSQL    = `SELECT ` + userColumns + ` FROM users WHERE email = $1`
	getBySubForUpd   = `SELECT ` + userColumns + ` FROM users WHERE google_sub = $1 FOR UPDATE`
	getByEmailForUpd = `SELECT ` + userColumns + ` FROM users WHERE email = $1 FOR UPDATE`
	bindSQL          = `
UPDATE users
SET google_sub = $2, status = 'ACTIVE', last_login_at = NOW(),
    avatar_url = COALESCE($3, avatar_url), updated_at = NOW()
WHERE id = $1 AND status = 'INVITED' AND google_sub IS NULL`
	touchLoginSQL = `UPDATE users SET last_login_at = NOW(), updated_at = updated_at WHERE id = $1`

	listSQL = `SELECT ` + userColumns + ` FROM users
WHERE ($1 = '' OR email ILIKE $1 OR full_name ILIKE $1)
  AND ($2 = '' OR role = $2)
  AND ($3 = '' OR status = $3)
ORDER BY created_at DESC, id DESC
LIMIT $4 OFFSET $5`
	countSQL = `SELECT count(*) FROM users
WHERE ($1 = '' OR email ILIKE $1 OR full_name ILIKE $1)
  AND ($2 = '' OR role = $2)
  AND ($3 = '' OR status = $3)`

	updateSQL = `UPDATE users SET full_name = $2, role = $3, status = $4, updated_at = NOW() WHERE id = $1 RETURNING ` + userColumns
)

const lockActiveSuperAdminsSQL = `SELECT id FROM users WHERE role = 'SUPER_ADMIN' AND status = 'ACTIVE' FOR UPDATE`

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.FullName, &u.AvatarURL, &u.GoogleSub, &u.Role, &u.Status,
		&u.InvitedBy, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt)
	return u, err
}

func (r *Repository) Insert(ctx context.Context, tx pgx.Tx, u User) (User, error) {
	if _, err := tx.Exec(ctx, insertSQL, ids.New(), u.Email, u.FullName, u.Role, u.InvitedBy); err != nil {
		return User{}, err
	}
	return scanUser(tx.QueryRow(ctx, getByEmailSQL, u.Email))
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (User, error) {
	return scanUser(r.pool.QueryRow(ctx, getByIDSQL, id))
}

func (r *Repository) GetByIDForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID) (User, error) {
	return scanUser(tx.QueryRow(ctx, getByIDForUpdSQL, id))
}

func (r *Repository) GetByGoogleSubForUpdate(ctx context.Context, tx pgx.Tx, sub string) (User, error) {
	return scanUser(tx.QueryRow(ctx, getBySubForUpd, sub))
}

func (r *Repository) Status(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, id uuid.UUID) (role, status string, err error) {
	err = q.QueryRow(ctx, getStatusSQL, id).Scan(&role, &status)
	return role, status, err
}

func (r *Repository) GetByEmailForUpdate(ctx context.Context, tx pgx.Tx, email string) (User, error) {
	return scanUser(tx.QueryRow(ctx, getByEmailForUpd, email))
}

func (r *Repository) BindFirstLogin(ctx context.Context, tx pgx.Tx, id uuid.UUID, googleSub string, avatar *string) error {
	tag, err := tx.Exec(ctx, bindSQL, id, googleSub, avatar)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		// The row changed between lookup and bind; the caller re-reads it.
		return errors.New("users: first-login binding no longer applies")
	}
	return nil
}

func (r *Repository) TouchLogin(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, touchLoginSQL, id)
	return err
}

func (r *Repository) Update(ctx context.Context, tx pgx.Tx, id uuid.UUID, fullName, role, status string) (User, error) {
	return scanUser(tx.QueryRow(ctx, updateSQL, id, fullName, role, status))
}

func (r *Repository) List(ctx context.Context, f ListFilter) ([]User, int64, error) {
	q := ""
	if f.Q != "" {
		q = "%" + escapeLike(f.Q) + "%"
	}
	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, q, f.Role, f.Status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, listSQL, q, f.Role, f.Status, f.PageSize, (f.Page-1)*f.PageSize)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]User, 0, f.PageSize)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

// LockActiveSuperAdmins locks every ACTIVE SUPER_ADMIN row in id order and
// returns their identifiers.
func (r *Repository) LockActiveSuperAdmins(ctx context.Context, tx pgx.Tx) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, lockActiveSuperAdminsSQL)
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

// HasAnySuperAdmin is used by the idempotent bootstrap.
func (r *Repository) HasAnySuperAdmin(ctx context.Context) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE role = 'SUPER_ADMIN')`).Scan(&exists)
	return exists, err
}

// Bootstrap inserts the configured initial Super Admin only when no Super
// Admin exists. ON CONFLICT keeps retries idempotent.
func (r *Repository) Bootstrap(ctx context.Context, email string) error {
	_, err := r.pool.Exec(ctx, `
INSERT INTO users (id, email, full_name, role, status)
VALUES ($1, $2, 'Initial Super Admin', 'SUPER_ADMIN', 'INVITED')
ON CONFLICT (email) DO NOTHING`, ids.New(), email)
	return err
}

// IsUniqueViolation reports whether err is a duplicate key error for constraint.
func IsUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	if pgErr.Code != "23505" {
		return false
	}
	return constraint == "" || pgErr.ConstraintName == constraint
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (r *Repository) String() string { return fmt.Sprintf("users.Repository(%p)", r.pool) }
