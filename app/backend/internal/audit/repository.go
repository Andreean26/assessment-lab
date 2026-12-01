package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/platform/ids"
)

const insertSQL = `
INSERT INTO audit_logs (id, actor_user_id, action, entity_type, entity_id, changes, request_id, ip_address, user_agent)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`

const listSQL = `
SELECT al.id, al.actor_user_id, u.email, al.action, al.entity_type, al.entity_id, al.changes,
       al.request_id, al.ip_address, al.user_agent, al.created_at
FROM audit_logs al
LEFT JOIN users u ON u.id = al.actor_user_id
WHERE ($1 = '' OR al.action = $1)
  AND ($2 = '' OR al.entity_type = $2)
  AND ($3 = '' OR al.entity_id = $3)
  AND ($4::uuid IS NULL OR al.actor_user_id = $4)
  AND ($5 = '' OR u.email ILIKE $5)
  AND ($6::timestamptz IS NULL OR al.created_at >= $6)
  AND ($7::timestamptz IS NULL OR al.created_at < $7)
ORDER BY al.created_at DESC, al.id DESC
LIMIT $8 OFFSET $9`

const countSQL = `
SELECT count(*)
FROM audit_logs al
LEFT JOIN users u ON u.id = al.actor_user_id
WHERE ($1 = '' OR al.action = $1)
  AND ($2 = '' OR al.entity_type = $2)
  AND ($3 = '' OR al.entity_id = $3)
  AND ($4::uuid IS NULL OR al.actor_user_id = $4)
  AND ($5 = '' OR u.email ILIKE $5)
  AND ($6::timestamptz IS NULL OR al.created_at >= $6)
  AND ($7::timestamptz IS NULL OR al.created_at < $7)`

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

// Insert writes inside the caller's transaction so audit and change commit
// together.
func (r *Repository) Insert(ctx context.Context, tx pgx.Tx, e Entry) error {
	changes := e.Changes
	if changes == nil {
		changes = map[string]any{}
	}
	raw, err := json.Marshal(changes)
	if err != nil {
		return fmt.Errorf("marshal audit changes: %w", err)
	}
	_, err = tx.Exec(ctx, insertSQL,
		ids.New(), e.ActorUserID, e.Action, e.EntityType, e.EntityID, string(raw),
		e.RequestID, nullString(e.IPAddress), nullString(e.UserAgent),
	)
	if err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}

func (r *Repository) List(ctx context.Context, f Filter) ([]Item, int64, error) {
	actor := ""
	if f.Actor != "" {
		actor = "%" + escapeLike(f.Actor) + "%"
	}
	var total int64
	if err := r.pool.QueryRow(ctx, countSQL, f.Action, f.EntityType, f.EntityID, f.ActorUserID, actor, f.From, f.To).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count audit logs: %w", err)
	}
	rows, err := r.pool.Query(ctx, listSQL, f.Action, f.EntityType, f.EntityID, f.ActorUserID, actor, f.From, f.To, f.PageSize, (f.Page-1)*f.PageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()

	items := make([]Item, 0, f.PageSize)
	for rows.Next() {
		var it Item
		var changes []byte
		if err := rows.Scan(&it.ID, &it.ActorUserID, &it.ActorEmail, &it.Action, &it.EntityType, &it.EntityID,
			&changes, &it.RequestID, &it.IPAddress, &it.UserAgent, &it.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan audit log: %w", err)
		}
		if len(changes) > 0 {
			_ = json.Unmarshal(changes, &it.Changes)
		}
		if it.Changes == nil {
			it.Changes = map[string]any{}
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func escapeLike(s string) string {
	r := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', '%', '_':
			r = append(r, '\\')
		}
		r = append(r, s[i])
	}
	return string(r)
}
