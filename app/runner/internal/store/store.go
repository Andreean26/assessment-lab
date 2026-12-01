// Package store owns every SQL statement the runner executes. The cap_runner
// role can SELECT code_submissions, candidate_attempts, and group_questions and
// UPDATE code_submissions; nothing else is touched.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Submission is one claimed code_submissions row.
type Submission struct {
	ID           string
	AttemptID    string
	QuestionID   string
	Kind         string
	CodeLanguage string
	SourceCode   string
	AttemptCount int
}

// TestCase is one entry of group_questions.snapshot.test_cases.
type TestCase struct {
	Position       int    `json:"position"`
	Input          string `json:"input"`
	ExpectedOutput string `json:"expected_output"`
	IsHidden       bool   `json:"is_hidden"`
}

// Snapshot is the frozen coding payload written at publish time.
type Snapshot struct {
	CodeLanguage string     `json:"code_language"`
	TestCases    []TestCase `json:"test_cases"`
}

// Store wraps the pgx pool.
type Store struct {
	pool *pgxpool.Pool
}

// New opens a pool with the runner's database URL.
func New(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Close releases the pool.
func (s *Store) Close() { s.pool.Close() }

// Ping verifies the connection and role at startup.
func (s *Store) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.pool.Ping(ctx)
}

const claimSQL = `
WITH candidate AS (
  SELECT id
  FROM code_submissions
  WHERE status = 'QUEUED' AND attempt_count < 3
  ORDER BY (kind = 'RUN'), created_at
  FOR UPDATE SKIP LOCKED
  LIMIT 1
)
UPDATE code_submissions AS cs
SET status = 'RUNNING',
    locked_until = NOW() + make_interval(secs => $1),
    started_at = NOW(),
    attempt_count = cs.attempt_count + 1
FROM candidate
WHERE cs.id = candidate.id
RETURNING cs.id, cs.attempt_id, cs.question_id, cs.kind, cs.code_language,
          cs.source_code, cs.attempt_count`

// Claim locks one queued submission, preferring SCORE over RUN. It returns
// pgx.ErrNoRows when the queue is empty.
func (s *Store) Claim(ctx context.Context, lease time.Duration) (Submission, error) {
	var sub Submission
	err := s.pool.QueryRow(ctx, claimSQL, int64(lease/time.Second)).Scan(
		&sub.ID, &sub.AttemptID, &sub.QuestionID, &sub.Kind,
		&sub.CodeLanguage, &sub.SourceCode, &sub.AttemptCount,
	)
	if err != nil {
		return Submission{}, err
	}
	return sub, nil
}

const reclaimSQL = `
UPDATE code_submissions
SET status = CASE WHEN attempt_count >= 3 THEN 'ERROR' ELSE 'QUEUED' END,
    locked_until = NULL,
    finished_at = CASE WHEN attempt_count >= 3 THEN NOW() ELSE NULL END,
    error_message = CASE WHEN attempt_count >= 3 THEN 'lease expired after 3 attempts' ELSE error_message END
WHERE status = 'RUNNING' AND locked_until < NOW()`

// ReclaimExpired returns expired leases to the queue, or marks them ERROR after
// the third attempt.
func (s *Store) ReclaimExpired(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, reclaimSQL)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

const snapshotSQL = `
SELECT gq.snapshot
FROM candidate_attempts AS ca
JOIN group_questions AS gq
  ON gq.group_id = ca.group_id AND gq.question_id = $2
 AND gq.section_id = ca.section_id
WHERE ca.id = $1`

// ErrNoSnapshot means the attempt has no frozen coding payload.
var ErrNoSnapshot = errors.New("question snapshot is missing")

// LoadSnapshot reads the frozen test cases for the submission's question.
func (s *Store) LoadSnapshot(ctx context.Context, attemptID, questionID string) (Snapshot, error) {
	var raw []byte
	if err := s.pool.QueryRow(ctx, snapshotSQL, attemptID, questionID).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Snapshot{}, ErrNoSnapshot
		}
		return Snapshot{}, err
	}
	if len(raw) == 0 {
		return Snapshot{}, ErrNoSnapshot
	}
	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return Snapshot{}, fmt.Errorf("decode snapshot: %w", err)
	}
	if snap.CodeLanguage == "" || len(snap.TestCases) == 0 {
		return Snapshot{}, ErrNoSnapshot
	}
	return snap, nil
}

const renewSQL = `
UPDATE code_submissions
SET locked_until = NOW() + make_interval(secs => $2)
WHERE id = $1 AND status = 'RUNNING'`

// RenewLease extends the claim so a long 20-test evaluation is not reclaimed
// by another replica before it finishes.
func (s *Store) RenewLease(ctx context.Context, id string, lease time.Duration) error {
	_, err := s.pool.Exec(ctx, renewSQL, id, int64(lease/time.Second))
	return err
}

const completeSQL = `
UPDATE code_submissions
SET status = 'COMPLETED',
    locked_until = NULL,
    finished_at = NOW(),
    passed_count = $2,
    total_count = $3,
    results = $4::jsonb,
    error_message = NULL
WHERE id = $1 AND status = 'RUNNING'`

// Complete stores a finished evaluation.
func (s *Store) Complete(ctx context.Context, id string, passed, total int, results []byte) error {
	_, err := s.pool.Exec(ctx, completeSQL, id, passed, total, results)
	return err
}

const retrySQL = `
UPDATE code_submissions
SET status = CASE WHEN attempt_count >= 3 THEN 'ERROR' ELSE 'QUEUED' END,
    locked_until = NULL,
    finished_at = CASE WHEN attempt_count >= 3 THEN NOW() ELSE NULL END,
    error_message = $2
WHERE id = $1 AND status = 'RUNNING'`

// Retry requeues an infrastructure failure or marks it ERROR after three claims.
func (s *Store) Retry(ctx context.Context, id, message string) error {
	if len(message) > 2000 {
		message = message[:2000]
	}
	_, err := s.pool.Exec(ctx, retrySQL, id, message)
	return err
}
