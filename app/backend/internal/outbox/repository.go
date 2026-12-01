// Package outbox owns the transactional outbox and its email/HRIS worker.
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/platform/ids"
)

const (
	TopicEmail  = "EXAM_RESULT_EMAIL"
	TopicHRIS   = "HRIS_RESULTS_WEBHOOK"
	MaxAttempts = 8
)

type Message struct {
	ID            uuid.UUID
	Topic         string
	AggregateType string
	AggregateID   string
	Payload       []byte
	AttemptCount  int
}

type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) Insert(ctx context.Context, tx pgx.Tx, topic, aggregateType, aggregateID string, payload any) (uuid.UUID, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return uuid.Nil, err
	}
	id := ids.New()
	_, err = tx.Exec(ctx, `
INSERT INTO outbox_messages (id, topic, aggregate_type, aggregate_id, payload)
VALUES ($1,$2,$3,$4,$5::jsonb)`, id, topic, aggregateType, aggregateID, string(raw))
	return id, err
}

// EnqueueResultEmail implements attempts.EmailQueue.
func (s *Service) EnqueueResultEmail(ctx context.Context, tx pgx.Tx, groupID, candidateID uuid.UUID) error {
	var visibility string
	if err := tx.QueryRow(ctx, `SELECT score_visibility FROM assessment_groups WHERE id=$1 FOR UPDATE`, groupID).Scan(&visibility); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	var total, inProgress, graded, notified, score, max int
	err := tx.QueryRow(ctx, `
SELECT count(*),
       count(*) FILTER (WHERE status='IN_PROGRESS'),
       count(*) FILTER (WHERE status='GRADED'),
       count(*) FILTER (WHERE result_notified_at IS NOT NULL),
       COALESCE(sum(score_points),0)::int,
       COALESCE(sum(max_points),0)::int
FROM candidate_attempts WHERE group_id=$1 AND candidate_id=$2`, groupID, candidateID).
		Scan(&total, &inProgress, &graded, &notified, &score, &max)
	if err != nil {
		return err
	}
	if visibility == "NEVER" || notified > 0 || total == 0 {
		return nil
	}
	var sectionCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM group_sections WHERE group_id=$1`, groupID).Scan(&sectionCount); err != nil {
		return err
	}
	if sectionCount == 0 || total < sectionCount {
		return nil
	}
	if visibility == "AFTER_SUBMIT" && inProgress > 0 {
		return nil
	}
	if visibility == "AFTER_GRADED" && graded != total {
		return nil
	}
	payload := map[string]any{"group_id": groupID, "candidate_id": candidateID}
	aggregateID := groupID.String() + ":" + candidateID.String()
	if _, err := s.repo.Insert(ctx, tx, TopicEmail, "group_candidates", aggregateID, payload); err != nil {
		return err
	}
	if s.audit != nil {
		if err := s.audit.Record(ctx, tx, audit.Entry{
			EntityType: "group_candidates", EntityID: aggregateID, Action: "ATTEMPT_RESULT_EMAIL_QUEUED",
			Changes: map[string]any{"group_id": groupID, "candidate_id": candidateID},
		}); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `
UPDATE candidate_attempts
SET result_notified_at=NOW(), result_notified_points=$3, result_notified_passed=NULL, updated_at=NOW()
WHERE group_id=$1 AND candidate_id=$2`, groupID, candidateID, score)
	return err
}

// EnqueueHRIS stores a signed webhook payload for the worker.
func (s *Service) EnqueueHRIS(ctx context.Context, tx pgx.Tx, groupID uuid.UUID, payload any) (uuid.UUID, error) {
	return s.repo.Insert(ctx, tx, TopicHRIS, "assessment_groups", groupID.String(), payload)
}

const claimSQL = `
WITH due AS (
  SELECT id FROM outbox_messages
  WHERE (status='PENDING' AND available_at <= NOW())
     OR (status='PROCESSING' AND locked_until < NOW())
  ORDER BY available_at
  FOR UPDATE SKIP LOCKED
  LIMIT $1
)
UPDATE outbox_messages o
SET status='PROCESSING', locked_until=NOW() + INTERVAL '2 minutes', updated_at=NOW()
FROM due WHERE o.id=due.id
RETURNING o.id, o.topic, o.aggregate_type, o.aggregate_id, o.payload, o.attempt_count`

func (r *Repository) Claim(ctx context.Context, batch int) ([]Message, error) {
	rows, err := r.pool.Query(ctx, claimSQL, batch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.Topic, &m.AggregateType, &m.AggregateID, &m.Payload, &m.AttemptCount); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *Repository) MarkSent(ctx context.Context, id uuid.UUID, attempts int) error {
	_, err := r.pool.Exec(ctx, `
UPDATE outbox_messages
SET status='SENT', sent_at=NOW(), locked_until=NULL, attempt_count=$2, last_error=NULL, updated_at=NOW()
WHERE id=$1`, id, attempts+1)
	return err
}

func (r *Repository) MarkFailed(ctx context.Context, id uuid.UUID, attempts int, message string, availableAt time.Time) error {
	if len(message) > 2000 {
		message = message[:2000]
	}
	next := attempts + 1
	if next >= MaxAttempts {
		_, err := r.pool.Exec(ctx, `
UPDATE outbox_messages
SET status='DEAD', locked_until=NULL, attempt_count=$2, last_error=$3, updated_at=NOW()
WHERE id=$1`, id, next, message)
		return err
	}
	_, err := r.pool.Exec(ctx, `
UPDATE outbox_messages
SET status='PENDING', locked_until=NULL, attempt_count=$2, last_error=$3, available_at=$4, updated_at=NOW()
WHERE id=$1`, id, next, message, availableAt)
	return err
}

// Defer leaves a PENDING message in place without consuming an attempt.
func (r *Repository) Defer(ctx context.Context, id uuid.UUID, message string, availableAt time.Time) error {
	if len(message) > 2000 {
		message = message[:2000]
	}
	_, err := r.pool.Exec(ctx, `
UPDATE outbox_messages
SET status='PENDING', locked_until=NULL, last_error=$2, available_at=$3, updated_at=NOW()
WHERE id=$1`, id, message, availableAt)
	return err
}

func (r *Repository) Cleanup(ctx context.Context, olderThan time.Duration) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
DELETE FROM outbox_messages
WHERE status IN ('SENT','DEAD') AND updated_at < NOW() - make_interval(secs => $1)`, int64(olderThan.Seconds()))
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// Backoff is the documented 30s..1h exponential retry delay.
func Backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := 30 * time.Second
	for i := 1; i < attempt; i++ {
		d *= 2
		if d >= time.Hour {
			return time.Hour
		}
	}
	return d
}
