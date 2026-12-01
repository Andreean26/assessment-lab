// Package workers runs the Phase 2/3 background jobs inside the API process.
package workers

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"assessmentlab/internal/attempts"
	"assessmentlab/internal/audit"
)

const SweeperLock int64 = 748291039

type Sweeper struct {
	pool     *pgxpool.Pool
	attempts *attempts.Service
	audit    *audit.Service
	log      *zap.Logger
}

func NewSweeper(pool *pgxpool.Pool, svc *attempts.Service, auditSvc *audit.Service, log *zap.Logger) *Sweeper {
	return &Sweeper{pool: pool, attempts: svc, audit: auditSvc, log: log}
}

func (s *Sweeper) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.RunOnce(ctx)
		}
	}
}

func (s *Sweeper) RunOnce(ctx context.Context) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		s.log.Warn("sweeper acquire failed", zap.String("error", err.Error()))
		return
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, SweeperLock).Scan(&locked); err != nil || !locked {
		return
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, SweeperLock) }()

	if _, err := conn.Exec(ctx, `
UPDATE candidate_answers ca
SET points_awarded = (gq.points * cs.passed_count) / cs.total_count, scored_at = NOW(), updated_at = NOW()
FROM code_submissions cs
JOIN candidate_attempts a ON a.id = cs.attempt_id
JOIN group_questions gq ON gq.group_id = a.group_id AND gq.question_id = cs.question_id
WHERE cs.kind='SCORE' AND cs.status='COMPLETED' AND cs.total_count > 0
  AND ca.attempt_id = cs.attempt_id AND ca.question_id = cs.question_id
  AND ca.points_awarded IS NULL`); err != nil {
		s.log.Warn("sweeper score apply failed", zap.String("error", err.Error()))
	}

	rows, err := conn.Query(ctx, `
SELECT id FROM candidate_attempts
WHERE status='IN_PROGRESS' AND deadline_at + INTERVAL '10 seconds' < NOW()
ORDER BY deadline_at
LIMIT 100
FOR UPDATE SKIP LOCKED`)
	if err != nil {
		s.log.Warn("sweeper select failed", zap.String("error", err.Error()))
		return
	}
	var expired []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			s.log.Warn("sweeper scan failed", zap.String("error", err.Error()))
			return
		}
		expired = append(expired, id)
	}
	rows.Close()
	for _, id := range expired {
		if perr := s.attempts.FinalizeExpired(ctx, id); perr != nil {
			s.log.Warn("sweeper finalize failed", zap.String("attempt_id", id.String()), zap.String("error", perr.Error()))
		}
	}

	graded, err := conn.Query(ctx, `
UPDATE candidate_attempts a
SET status='GRADED', graded_at=COALESCE(a.graded_at, NOW()),
    score_points=(SELECT COALESCE(SUM(points_awarded),0) FROM candidate_answers WHERE attempt_id=a.id),
    updated_at=NOW()
WHERE a.status IN ('SUBMITTED','AUTO_SUBMITTED')
  AND EXISTS (SELECT 1 FROM candidate_answers WHERE attempt_id=a.id)
  AND NOT EXISTS (SELECT 1 FROM candidate_answers WHERE attempt_id=a.id AND points_awarded IS NULL)
RETURNING a.id, a.score_points`)
	if err != nil {
		s.log.Warn("sweeper grade failed", zap.String("error", err.Error()))
		return
	}
	type gradedRow struct {
		id    uuid.UUID
		score int
	}
	var gradedRows []gradedRow
	for graded.Next() {
		var row gradedRow
		if err := graded.Scan(&row.id, &row.score); err == nil {
			gradedRows = append(gradedRows, row)
		}
	}
	graded.Close()
	for _, row := range gradedRows {
		if tx, err := s.pool.Begin(ctx); err == nil {
			_ = s.audit.Record(ctx, tx, audit.Entry{
				EntityType: "candidate_attempts", EntityID: row.id.String(), Action: "ATTEMPT_GRADED",
				Changes: map[string]any{"source": "sweeper", "score_points": row.score},
			})
			_ = tx.Commit(ctx)
		}
		if err := s.attempts.NotifyGroupResult(ctx, row.id); err != nil {
			s.log.Warn("sweeper result enqueue failed", zap.String("attempt_id", row.id.String()), zap.String("error", err.Error()))
		}
	}
	if len(expired)+len(gradedRows) > 0 {
		s.log.Info("sweeper tick", zap.Int("expired", len(expired)), zap.Int("graded", len(gradedRows)))
	}
}
