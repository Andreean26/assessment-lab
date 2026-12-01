package attempts

import (
	"context"
	"errors"
	"time"

	"assessmentlab/internal/groups"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/platform/pii"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/questions"
)

// AdminAttempts lists attempts of a group with optional status filtering.
func (s *Service) AdminAttempts(ctx context.Context, groupID uuid.UUID, status string, page, pageSize int, canPII bool) ([]CandidateAttemptSummary, int64, *problem.Error) {
	var total int64
	if err := s.pool.QueryRow(ctx, `
SELECT count(*) FROM candidate_attempts a WHERE a.group_id=$1 AND ($2='' OR a.status=$2)`, groupID, status).Scan(&total); err != nil {
		return nil, 0, problem.AsError(err)
	}
	rows, err := s.pool.Query(ctx, `
SELECT a.id, a.group_id, a.candidate_id, c.full_name, c.email,
       a.status, a.is_auto_submitted, a.started_at, a.deadline_at, a.submitted_at, a.graded_at,
       a.score_points, a.max_points, a.version,
       (SELECT count(DISTINCT e.id) FROM proctoring_events e WHERE e.attempt_id=a.id),
       a.section_id, s.title, a.extension_minutes,
       (SELECT count(*) FROM attempt_flags f WHERE f.attempt_id=a.id),
       a.last_heartbeat_at
FROM candidate_attempts a
JOIN candidates c ON c.id=a.candidate_id
JOIN group_sections s ON s.id=a.section_id
WHERE a.group_id=$1 AND ($2='' OR a.status=$2)
ORDER BY a.started_at DESC, a.id DESC
LIMIT $3 OFFSET $4`, groupID, status, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, problem.AsError(err)
	}
	defer rows.Close()
	out := make([]CandidateAttemptSummary, 0, pageSize)
	for rows.Next() {
		var a CandidateAttemptSummary
		if err := rows.Scan(&a.ID, &a.GroupID, &a.CandidateID, &a.CandidateFullName, &a.CandidateEmail,
			&a.Status, &a.IsAutoSubmitted, &a.StartedAt, &a.DeadlineAt, &a.SubmittedAt, &a.GradedAt,
			&a.ScorePoints, &a.MaxPoints, &a.Version, &a.ProctoringEventCount,
			&a.SectionID, &a.SectionTitle, &a.ExtensionMinutes, &a.FlagsCount, &a.LastHeartbeatAt); err != nil {
			return nil, 0, problem.AsError(err)
		}
		a.PIIMasked = !canPII
		if !canPII {
			a.CandidateEmail = pii.MaskEmail(a.CandidateEmail)
		}
		out = append(out, a)
	}
	return out, total, problem.AsError(rows.Err())
}

// AdminDetail returns the documented CandidateAttemptDetail.
func (s *Service) AdminDetail(ctx context.Context, attemptID uuid.UUID, canPII, canKey bool) (CandidateAttemptDetail, *problem.Error) {
	a, err := s.repo.GetAttempt(ctx, s.pool, attemptID)
	if errors.Is(err, pgx.ErrNoRows) {
		return CandidateAttemptDetail{}, problem.New(problem.CodeNotFound, "attempt not found")
	}
	if err != nil {
		return CandidateAttemptDetail{}, problem.AsError(err)
	}
	summary, perr := s.attemptSummary(ctx, s.pool, a, canPII)
	if perr != nil {
		return CandidateAttemptDetail{}, perr
	}
	snaps, err := s.repo.Snapshots(ctx, s.pool, a.GroupID, a.SectionID)
	if err != nil {
		return CandidateAttemptDetail{}, problem.AsError(err)
	}
	answers, err := s.repo.Answers(ctx, s.pool, attemptID)
	if err != nil {
		return CandidateAttemptDetail{}, problem.AsError(err)
	}
	items := make([]AttemptAnswerItem, 0, len(snaps))
	for _, snap := range snaps {
		item, perr := s.answerItem(ctx, s.pool, attemptID, &snap, answers[snap.ID], canKey)
		if perr != nil {
			return CandidateAttemptDetail{}, perr
		}
		items = append(items, item)
	}
	counts, err := s.repo.SignalCounts(ctx, s.pool, attemptID)
	if err != nil {
		return CandidateAttemptDetail{}, problem.AsError(err)
	}
	extensions, err := s.repo.Extensions(ctx, s.pool, attemptID)
	if err != nil {
		return CandidateAttemptDetail{}, problem.AsError(err)
	}
	flags, err := s.repo.Flags(ctx, s.pool, attemptID)
	if err != nil {
		return CandidateAttemptDetail{}, problem.AsError(err)
	}
	return CandidateAttemptDetail{
		Attempt: summary, Answers: items, ProctoringCounts: counts,
		ShuffleSeed: a.ShuffleSeed, TimeExtensions: extensions, Flags: flags,
	}, nil
}

func (s *Service) attemptSummary(ctx context.Context, q queryer, a AttemptContext, canPII bool) (CandidateAttemptSummary, *problem.Error) {
	var fullName, email string
	if err := q.QueryRow(ctx, `SELECT full_name, email FROM candidates WHERE id=$1`, a.CandidateID).Scan(&fullName, &email); err != nil {
		return CandidateAttemptSummary{}, problem.AsError(err)
	}
	var proctoring, flags int
	if err := q.QueryRow(ctx, `SELECT count(DISTINCT id) FROM proctoring_events WHERE attempt_id=$1`, a.ID).Scan(&proctoring); err != nil {
		return CandidateAttemptSummary{}, problem.AsError(err)
	}
	if err := q.QueryRow(ctx, `SELECT count(*) FROM attempt_flags WHERE attempt_id=$1`, a.ID).Scan(&flags); err != nil {
		return CandidateAttemptSummary{}, problem.AsError(err)
	}
	if !canPII {
		email = pii.MaskEmail(email)
	}
	return CandidateAttemptSummary{
		ID: a.ID, GroupID: a.GroupID, CandidateID: a.CandidateID,
		CandidateFullName: fullName, CandidateEmail: email, PIIMasked: !canPII,
		Status: a.Status, IsAutoSubmitted: a.IsAutoSubmitted, StartedAt: a.StartedAt,
		DeadlineAt: a.DeadlineAt, SubmittedAt: a.SubmittedAt, GradedAt: a.GradedAt,
		ScorePoints: a.ScorePoints, MaxPoints: a.MaxPoints, Version: a.Version,
		ProctoringEventCount: proctoring, SectionID: a.SectionID, SectionTitle: a.SectionTitle,
		ExtensionMinutes: a.ExtensionMinutes, FlagsCount: flags, LastHeartbeatAt: a.LastHeartbeatAt,
	}, nil
}

func (s *Service) answerItem(ctx context.Context, q queryer, attemptID uuid.UUID, snap *groups.Snapshot, ans AnswerRow, canKey bool) (AttemptAnswerItem, *problem.Error) {
	item := AttemptAnswerItem{
		QuestionID: snap.ID, Position: snap.Position, Type: snap.Type, Body: snap.Body, Points: snap.Points,
		Options:          make([]GroupQuestionOptionItem, 0, len(snap.Options)),
		Attachments:      make([]questions.AttachmentDTO, 0, len(snap.Attachments)),
		SelectedOptionID: ans.SelectedOptionID, AnswerText: ans.AnswerText, SourceCode: ans.SourceCode,
		PointsAwarded: ans.Points, Feedback: ans.Feedback, ScoredBy: ans.ScoredBy, ScoredAt: ans.ScoredAt,
	}
	if canKey {
		item.AnswerGuideline = snap.AnswerGuideline
	}
	for _, o := range snap.Options {
		opt := GroupQuestionOptionItem{ID: o.ID, Position: o.Position, Body: o.Body}
		if canKey {
			correct := o.IsCorrect
			opt.IsCorrect = &correct
			opt.Weight = o.Weight
		}
		item.Options = append(item.Options, opt)
	}
	for _, a := range snap.Attachments {
		ad := questions.AttachmentDTO{
			MediaID: a.MediaID, Position: a.Position, ContentType: a.ContentType,
			SizeBytes: a.SizeBytes, OriginalFilename: a.OriginalFilename,
		}
		if s.presign != nil {
			if url, expires, err := s.presign.PresignAttachmentWithExpiry(ctx, a.MediaID); err == nil {
				ad.URL = url
				ad.ExpiresAt = expires
			}
		}
		item.Attachments = append(item.Attachments, ad)
	}
	if snap.Type == "CODING" {
		var status string
		var passed, total int
		err := q.QueryRow(ctx, `SELECT status, passed_count, total_count FROM code_submissions WHERE attempt_id=$1 AND question_id=$2 AND kind='SCORE'`, attemptID, snap.ID).
			Scan(&status, &passed, &total)
		if err == nil {
			item.CodeScore = &CodeScore{Status: status, PassedCount: passed, TotalCount: total}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return AttemptAnswerItem{}, problem.AsError(err)
		}
	}
	return item, nil
}

// AddFlag appends an ADMIN flag.
func (s *Service) AddFlag(ctx context.Context, actor, attemptID uuid.UUID, reason string, meta Meta) (AttemptFlag, *problem.Error) {
	if n := len([]rune(reason)); n < 5 || n > 500 {
		return AttemptFlag{}, problem.New(problem.CodeValidationFailed, "reason must be between 5 and 500 characters")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AttemptFlag{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := s.repo.GetAttemptForUpdate(ctx, tx, attemptID); errors.Is(err, pgx.ErrNoRows) {
		return AttemptFlag{}, problem.New(problem.CodeNotFound, "attempt not found")
	} else if err != nil {
		return AttemptFlag{}, problem.AsError(err)
	}
	if err := s.repo.InsertFlag(ctx, tx, attemptID, reason, actor); err != nil {
		return AttemptFlag{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, EntityType: "candidate_attempts", EntityID: attemptID.String(),
		Action: "ATTEMPT_FLAGGED", Changes: map[string]any{"source": "ADMIN", "reason": reason},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return AttemptFlag{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AttemptFlag{}, problem.AsError(err)
	}
	flags, err := s.repo.Flags(ctx, s.pool, attemptID)
	if err != nil || len(flags) == 0 {
		return AttemptFlag{}, problem.AsError(err)
	}
	return flags[len(flags)-1], nil
}

// AdminProctoring returns the deduplicated timeline and total.
func (s *Service) AdminProctoring(ctx context.Context, attemptID uuid.UUID, page, pageSize int) ([]ProctoringEvent, int64, *problem.Error) {
	if _, err := s.repo.GetAttempt(ctx, s.pool, attemptID); errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, problem.New(problem.CodeNotFound, "attempt not found")
	} else if err != nil {
		return nil, 0, problem.AsError(err)
	}
	events, err := s.repo.ProctoringEvents(ctx, s.pool, attemptID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, problem.AsError(err)
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(DISTINCT id) FROM proctoring_events WHERE attempt_id=$1`, attemptID).Scan(&total); err != nil {
		return nil, 0, problem.AsError(err)
	}
	return events, total, nil
}

// Monitor returns the documented live supervision page.
func (s *Service) Monitor(ctx context.Context, groupID uuid.UUID, page, pageSize int, canPII bool) (MonitorResponse, *problem.Error) {
	now := s.dbNow(ctx)
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM group_candidates WHERE group_id=$1`, groupID).Scan(&total); err != nil {
		return MonitorResponse{}, problem.AsError(err)
	}
	rows, err := s.pool.Query(ctx, `
SELECT gc.candidate_id, c.full_name, c.email,
       a.section_id, s.title, a.id, COALESCE(a.status,'NOT_STARTED'),
       a.deadline_at, COALESCE(a.extension_minutes,0), a.last_heartbeat_at,
       (SELECT count(DISTINCT e.id) FROM proctoring_events e WHERE e.attempt_id=a.id AND e.event_type <> 'WINDOW_BLUR'),
       (SELECT count(*) FROM attempt_flags f WHERE f.attempt_id=a.id)
FROM group_candidates gc
JOIN candidates c ON c.id=gc.candidate_id
LEFT JOIN candidate_attempts a ON a.group_id=gc.group_id AND a.candidate_id=gc.candidate_id
LEFT JOIN group_sections s ON s.id=a.section_id
WHERE gc.group_id=$1
ORDER BY c.full_name, s.position
LIMIT $2 OFFSET $3`, groupID, pageSize, (page-1)*pageSize)
	if err != nil {
		return MonitorResponse{}, problem.AsError(err)
	}
	defer rows.Close()
	out := make([]MonitorRow, 0, pageSize)
	for rows.Next() {
		var r MonitorRow
		var deadline, heartbeat *time.Time
		var sectionID, attemptID *uuid.UUID
		var sectionTitle *string
		if err := rows.Scan(&r.CandidateID, &r.CandidateFullName, &r.CandidateEmail,
			&sectionID, &sectionTitle, &attemptID, &r.Status, &deadline,
			&r.ExtensionMinutes, &heartbeat, &r.ViolationCount, &r.FlagsCount); err != nil {
			return MonitorResponse{}, problem.AsError(err)
		}
		r.SectionID, r.SectionTitle, r.AttemptID = sectionID, sectionTitle, attemptID
		r.DeadlineAt, r.LastHeartbeatAt = deadline, heartbeat
		if deadline != nil {
			remaining := int64(deadline.Sub(now).Seconds())
			if remaining < 0 {
				remaining = 0
			}
			r.RemainingSeconds = &remaining
		}
		r.IsOnline = heartbeat != nil && now.Sub(*heartbeat) < 45*time.Second
		r.PIIMasked = !canPII
		if !canPII {
			r.CandidateEmail = pii.MaskEmail(r.CandidateEmail)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return MonitorResponse{}, problem.AsError(err)
	}
	pages := 0
	if pageSize > 0 && total > 0 {
		pages = int((total + int64(pageSize) - 1) / int64(pageSize))
	}
	return MonitorResponse{
		Data: out, ServerNow: now,
		Meta: PageMeta{Page: page, PageSize: pageSize, TotalItems: total, TotalPages: pages},
	}, nil
}
