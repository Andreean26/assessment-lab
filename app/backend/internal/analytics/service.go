package analytics

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/outbox"
	"assessmentlab/internal/platform/pii"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/reqctx"
)

type Service struct {
	readPool  *pgxpool.Pool
	writePool *pgxpool.Pool
	audit     *audit.Service
	queue     *outbox.Service
	webhookOn bool
}

func NewService(readPool, writePool *pgxpool.Pool, auditSvc *audit.Service, queue *outbox.Service, webhookConfigured bool) *Service {
	return &Service{readPool: readPool, writePool: writePool, audit: auditSvc, queue: queue, webhookOn: webhookConfigured}
}

// Analytics computes aggregates over GRADED attempts only.
func (s *Service) Analytics(ctx context.Context, groupID uuid.UUID) (GroupAnalytics, *problem.Error) {
	var threshold *int16
	if err := s.readPool.QueryRow(ctx, `SELECT pass_threshold_percent FROM assessment_groups WHERE id=$1 AND deleted_at IS NULL`, groupID).Scan(&threshold); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return GroupAnalytics{}, problem.New(problem.CodeNotFound, "assessment group not found")
		}
		return GroupAnalytics{}, problem.AsError(err)
	}
	tx, err := s.readPool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return GroupAnalytics{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout = '10s'`); err != nil {
		return GroupAnalytics{}, problem.AsError(err)
	}
	out := GroupAnalytics{
		GroupID:      groupID,
		Distribution: make([]Bucket, 0, 10),
		Items:        make([]ItemStat, 0),
	}
	if threshold != nil {
		v := int(*threshold)
		out.PassThresholdPercent = &v
	}
	if err := tx.QueryRow(ctx, `SELECT NOW()`).Scan(&out.AsOf); err != nil {
		return GroupAnalytics{}, problem.AsError(err)
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(points),0)::int FROM group_questions WHERE group_id=$1`, groupID).Scan(&out.MaxPoints); err != nil {
		return GroupAnalytics{}, problem.AsError(err)
	}
	var mean, median, stddev sql.NullFloat64
	var minScore, maxScore sql.NullInt64
	var passCount int
	if err := tx.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE status='GRADED'),
       avg(score_points) FILTER (WHERE status='GRADED'),
       percentile_cont(0.5) WITHIN GROUP (ORDER BY score_points) FILTER (WHERE status='GRADED'),
       stddev_samp(score_points) FILTER (WHERE status='GRADED'),
       min(score_points) FILTER (WHERE status='GRADED'),
       max(score_points) FILTER (WHERE status='GRADED'),
       count(*) FILTER (WHERE status='GRADED' AND $2::int IS NOT NULL AND score_points*100 >= $2*max_points)
FROM candidate_attempts WHERE group_id=$1`, groupID, threshold).
		Scan(&out.GradedAttempts, &mean, &median, &stddev, &minScore, &maxScore, &passCount); err != nil {
		return GroupAnalytics{}, problem.AsError(err)
	}
	if mean.Valid {
		v := round4(mean.Float64)
		out.Score.Mean = &v
	}
	if median.Valid {
		v := round4(median.Float64)
		out.Score.Median = &v
	}
	if stddev.Valid {
		v := round4(stddev.Float64)
		out.Score.Stddev = &v
	}
	if minScore.Valid {
		v := int(minScore.Int64)
		out.Score.Min = &v
	}
	if maxScore.Valid {
		v := int(maxScore.Int64)
		out.Score.Max = &v
	}
	if threshold != nil && out.GradedAttempts > 0 {
		v := float64(passCount) / float64(out.GradedAttempts)
		out.PassRate = &v
	}

	rows, err := tx.Query(ctx, `
SELECT LEAST(9, FLOOR(score_points * 10.0 / NULLIF(max_points,0)))::int AS bucket, count(*)
FROM candidate_attempts WHERE group_id=$1 AND status='GRADED'
GROUP BY bucket ORDER BY bucket`, groupID)
	if err != nil {
		return GroupAnalytics{}, problem.AsError(err)
	}
	counts := make(map[int]int)
	for rows.Next() {
		var bucket, n int
		if err := rows.Scan(&bucket, &n); err != nil {
			rows.Close()
			return GroupAnalytics{}, problem.AsError(err)
		}
		counts[bucket] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return GroupAnalytics{}, problem.AsError(err)
	}
	for i := 0; i < 10; i++ {
		out.Distribution = append(out.Distribution, Bucket{
			BucketStartPercent: i * 10,
			BucketEndPercent:   (i + 1) * 10,
			Count:              counts[i],
		})
	}

	available := out.GradedAttempts >= 10
	k := 0
	if available {
		k = sampleSize(out.GradedAttempts)
	}
	items, err := s.items(ctx, tx, groupID, k, available)
	if err != nil {
		return GroupAnalytics{}, problem.AsError(err)
	}
	out.Items = items
	if err := tx.Commit(ctx); err != nil {
		return GroupAnalytics{}, problem.AsError(err)
	}
	return out, nil
}

// sampleSize is round(0.27 * n) for the upper/lower item-analysis groups.
func sampleSize(n int) int {
	return (n*27 + 50) / 100
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func (s *Service) items(ctx context.Context, tx pgx.Tx, groupID uuid.UUID, k int, available bool) ([]ItemStat, error) {
	rows, err := tx.Query(ctx, `
WITH graded AS (
  SELECT id, score_points*100.0/NULLIF(max_points,0) AS pct
  FROM candidate_attempts WHERE group_id=$1 AND status='GRADED'
), ranked AS (
  SELECT id,
         ROW_NUMBER() OVER (ORDER BY pct DESC, id) AS top_rank,
         ROW_NUMBER() OVER (ORDER BY pct ASC, id) AS bottom_rank
  FROM graded
), answers AS (
  SELECT gq.question_id, gq.position, COALESCE(gq.snapshot->>'type', q.type) AS type, gq.points,
         ca.attempt_id, COALESCE(ca.points_awarded,0)::numeric / NULLIF(gq.points,0) AS share
  FROM group_questions gq
  JOIN questions q ON q.id=gq.question_id
  LEFT JOIN candidate_answers ca
    ON ca.group_id=gq.group_id AND ca.question_id=gq.question_id
   AND ca.attempt_id IN (SELECT id FROM graded)
  WHERE gq.group_id=$1
)
SELECT a.question_id, a.position, a.type, a.points,
       CASE WHEN $3::boolean AND count(a.attempt_id)>0 THEN round(avg(a.share),4) END AS p_value,
       CASE WHEN $3::boolean AND count(a.attempt_id)>0
            THEN round((avg(a.share) FILTER (WHERE r.top_rank <= $2))
                     - (avg(a.share) FILTER (WHERE r.bottom_rank <= $2)),4) END AS discrimination_index
FROM answers a
LEFT JOIN ranked r ON r.id=a.attempt_id
GROUP BY a.question_id, a.position, a.type, a.points
ORDER BY a.position, a.question_id`, groupID, k, available)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ItemStat, 0)
	for rows.Next() {
		var item ItemStat
		var pv, di sql.NullFloat64
		if err := rows.Scan(&item.QuestionID, &item.Position, &item.Type, &item.Points, &pv, &di); err != nil {
			return nil, err
		}
		if pv.Valid {
			item.PValue = &pv.Float64
		}
		if di.Valid {
			item.DiscriminationIndex = &di.Float64
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ResultRow is one CSV attempt row. PII is already masked for callers without
// candidates.read_pii.
type ResultRow struct {
	FullName        string
	Email           string
	Phone           *string
	Status          string
	IsAutoSubmitted bool
	ScorePoints     *int
	MaxPoints       int
	SubmittedAt     *time.Time
	GradedAt        *time.Time
}

// Results loads one row per attempt for CSV export.
func (s *Service) Results(ctx context.Context, groupID uuid.UUID, includePII, canPII bool) ([]ResultRow, *problem.Error) {
	var exists bool
	if err := s.writePool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM assessment_groups WHERE id=$1 AND deleted_at IS NULL)`, groupID).Scan(&exists); err != nil {
		return nil, problem.AsError(err)
	}
	if !exists {
		return nil, problem.New(problem.CodeNotFound, "assessment group not found")
	}
	rows, err := s.writePool.Query(ctx, `
SELECT c.full_name, c.email, c.phone, a.status, a.is_auto_submitted,
       a.score_points, a.max_points, a.submitted_at, a.graded_at
FROM candidate_attempts a
JOIN candidates c ON c.id=a.candidate_id
WHERE a.group_id=$1
ORDER BY c.full_name, a.id`, groupID)
	if err != nil {
		return nil, problem.AsError(err)
	}
	defer rows.Close()
	out := make([]ResultRow, 0)
	for rows.Next() {
		var r ResultRow
		if err := rows.Scan(&r.FullName, &r.Email, &r.Phone, &r.Status, &r.IsAutoSubmitted,
			&r.ScorePoints, &r.MaxPoints, &r.SubmittedAt, &r.GradedAt); err != nil {
			return nil, problem.AsError(err)
		}
		if !includePII || !canPII {
			r.Email = pii.MaskEmail(r.Email)
			if r.Phone != nil {
				m := pii.MaskPhone(*r.Phone)
				r.Phone = &m
			}
		}
		out = append(out, r)
	}
	return out, problem.AsError(rows.Err())
}

// AuditExport records EXPORT_RESULTS_CSV in its own transaction. The caller
// must not stream the CSV when this fails.
func (s *Service) AuditExport(ctx context.Context, actor, groupID uuid.UUID, includePII bool, meta Meta) *problem.Error {
	tx, err := s.writePool.Begin(ctx)
	if err != nil {
		return problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, EntityType: "assessment_groups", EntityID: groupID.String(),
		Action: "EXPORT_RESULTS_CSV", Changes: map[string]any{"format": "csv", "include_pii": includePII},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return problem.AsError(err)
	}
	return problem.AsError(tx.Commit(ctx))
}

// QueueWebhook stores the HRIS webhook payload in the outbox.
func (s *Service) QueueWebhook(ctx context.Context, actor, groupID uuid.UUID, includePII, canPII bool, meta Meta) (uuid.UUID, *problem.Error) {
	if s.queue == nil || !s.webhookOn {
		return uuid.Nil, problem.New(problem.CodeExportWebhookNotConfigured, "HRIS webhook is not configured")
	}
	var exists bool
	if err := s.writePool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM assessment_groups WHERE id=$1 AND deleted_at IS NULL)`, groupID).Scan(&exists); err != nil {
		return uuid.Nil, problem.AsError(err)
	}
	if !exists {
		return uuid.Nil, problem.New(problem.CodeNotFound, "assessment group not found")
	}
	tx, err := s.writePool.Begin(ctx)
	if err != nil {
		return uuid.Nil, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// The outbox stores only routing data; the worker reads GRADED results and
	// applies PII masking at delivery time.
	id, err := s.queue.EnqueueHRIS(ctx, tx, groupID, map[string]any{
		"group_id": groupID, "include_pii": includePII && canPII,
	})
	if err != nil {
		return uuid.Nil, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, EntityType: "assessment_groups", EntityID: groupID.String(),
		Action: "EXPORT_RESULTS_WEBHOOK_QUEUED", Changes: map[string]any{"outbox_id": id, "include_pii": includePII && canPII},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return uuid.Nil, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, problem.AsError(err)
	}
	return id, nil
}

// CSV renders formula-injection-safe rows with the documented columns.
func CSV(rows []ResultRow) string {
	var b strings.Builder
	b.WriteString("candidate_full_name,candidate_email,candidate_phone,status,is_auto_submitted,score_points,max_points,submitted_at,graded_at\r\n")
	for _, r := range rows {
		phone := ""
		if r.Phone != nil {
			phone = *r.Phone
		}
		score := ""
		if r.ScorePoints != nil {
			score = fmt.Sprintf("%d", *r.ScorePoints)
		}
		submitted := ""
		if r.SubmittedAt != nil {
			submitted = r.SubmittedAt.UTC().Format(time.RFC3339)
		}
		graded := ""
		if r.GradedAt != nil {
			graded = r.GradedAt.UTC().Format(time.RFC3339)
		}
		fields := []string{
			r.FullName, r.Email, phone, r.Status,
			fmt.Sprintf("%t", r.IsAutoSubmitted), score, fmt.Sprintf("%d", r.MaxPoints),
			submitted, graded,
		}
		for i, f := range fields {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(CSVField(f))
		}
		b.WriteString("\r\n")
	}
	return b.String()
}

// CSVField quotes and protects against spreadsheet formula injection.
func CSVField(v string) string {
	if v != "" {
		switch v[0] {
		case '=', '+', '-', '@', '\t', '\r':
			v = "'" + v
		}
	}
	if strings.ContainsAny(v, ",\"\r\n") {
		return `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
	}
	return v
}

type Meta struct {
	RequestID string
	IP        string
	UserAgent string
}

func MetaFrom(ctx context.Context) Meta {
	return Meta{RequestID: reqctx.RequestID(ctx), IP: reqctx.ClientIP(ctx), UserAgent: reqctx.UserAgent(ctx)}
}
