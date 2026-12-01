package attempts

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/groups"
	"assessmentlab/internal/platform/ids"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/reqctx"
)

type Meta struct {
	RequestID string
	IP        string
	UserAgent string
}

func MetaFrom(ctx context.Context) Meta {
	return Meta{RequestID: reqctx.RequestID(ctx), IP: reqctx.ClientIP(ctx), UserAgent: reqctx.UserAgent(ctx)}
}

// Limiter is a per-key fixed-window limiter (per pod, as documented).
type Limiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	m      map[string]*window
	now    func() time.Time
}

type window struct {
	start time.Time
	count int
}

func NewLimiter(limit int, win time.Duration) *Limiter {
	return &Limiter{limit: limit, window: win, m: make(map[string]*window), now: time.Now}
}

func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	w, ok := l.m[key]
	if !ok || now.Sub(w.start) >= l.window {
		l.m[key] = &window{start: now, count: 1}
		return true
	}
	w.count++
	return w.count <= l.limit
}

// finalizeTx scores objective answers and closes the attempt. It is safe to
// call with a non-IN_PROGRESS attempt.
func (s *Service) finalizeTx(ctx context.Context, tx pgx.Tx, attempt AttemptContext, auto bool, meta Meta) *problem.Error {
	if attempt.Status != "IN_PROGRESS" {
		return nil
	}
	snaps, err := s.repo.Snapshots(ctx, tx, attempt.GroupID, attempt.SectionID)
	if err != nil {
		return problem.AsError(err)
	}
	answers, err := s.repo.Answers(ctx, tx, attempt.ID)
	if err != nil {
		return problem.AsError(err)
	}
	for _, snap := range snaps {
		ans, ok := answers[snap.ID]
		if !ok {
			if err := s.repo.InsertEmptyAnswer(ctx, tx, attempt.ID, attempt.GroupID, snap.ID); err != nil {
				return problem.AsError(err)
			}
			continue
		}
		if ans.Points != nil {
			continue
		}
		switch snap.Type {
		case "MULTIPLE_CHOICE":
			points := 0
			if ans.SelectedOptionID != nil {
				for _, o := range snap.Options {
					if o.ID == *ans.SelectedOptionID && o.IsCorrect {
						points = snap.Points
						break
					}
				}
			}
			if err := s.repo.SetPoints(ctx, tx, attempt.ID, snap.ID, points); err != nil {
				return problem.AsError(err)
			}
		case "WEIGHTED_CHOICE":
			points := 0
			if ans.SelectedOptionID != nil {
				for _, o := range snap.Options {
					if o.ID == *ans.SelectedOptionID {
						weight := int16(0)
						if o.Weight != nil {
							weight = *o.Weight
						}
						points = snap.Points * int(weight) / 100
						break
					}
				}
			}
			if err := s.repo.SetPoints(ctx, tx, attempt.ID, snap.ID, points); err != nil {
				return problem.AsError(err)
			}
		case "CODING":
			if ans.SourceCode != nil && strings.TrimSpace(*ans.SourceCode) != "" {
				language := ""
				if snap.CodeLanguage != nil {
					language = *snap.CodeLanguage
				}
				if language != "" {
					if err := s.repo.InsertScoreRun(ctx, tx, attempt.ID, snap.ID, language, *ans.SourceCode); err != nil {
						return problem.AsError(err)
					}
					continue
				}
			}
			if err := s.repo.SetPoints(ctx, tx, attempt.ID, snap.ID, 0); err != nil {
				return problem.AsError(err)
			}
		case "ESSAY":
			if ans.AnswerText == nil || strings.TrimSpace(*ans.AnswerText) == "" {
				if err := s.repo.SetPoints(ctx, tx, attempt.ID, snap.ID, 0); err != nil {
					return problem.AsError(err)
				}
			}
		}
	}
	allScored, score, err := s.repo.AllScored(ctx, tx, attempt.ID)
	if err != nil {
		return problem.AsError(err)
	}
	status := "SUBMITTED"
	action := "ATTEMPT_SUBMITTED"
	if auto {
		status = "AUTO_SUBMITTED"
		action = "ATTEMPT_AUTO_SUBMITTED"
	}
	if err := s.repo.MarkSubmitted(ctx, tx, attempt.ID, status, auto); err != nil {
		return problem.AsError(err)
	}
	changes := map[string]any{"status": status}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		EntityType: "candidate_attempts", EntityID: attempt.ID.String(), Action: action,
		Changes: changes, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return problem.AsError(err)
	}
	if allScored {
		if err := s.repo.MarkGraded(ctx, tx, attempt.ID, score); err != nil {
			return problem.AsError(err)
		}
		if err := s.audit.Record(ctx, tx, audit.Entry{
			EntityType: "candidate_attempts", EntityID: attempt.ID.String(), Action: "ATTEMPT_GRADED",
			Changes: map[string]any{"score_points": score}, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
		}); err != nil {
			return problem.AsError(err)
		}
	}
	if s.email != nil {
		if err := s.email.EnqueueResultEmail(ctx, tx, attempt.GroupID, attempt.CandidateID); err != nil {
			return problem.AsError(err)
		}
	}
	return nil
}

// ProctoringEventInput is one browser signal.
type ProctoringEventInput struct {
	ID         uuid.UUID       `json:"id"`
	EventType  string          `json:"event_type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Details    json.RawMessage `json:"details"`
}

var allowedEvents = map[string]bool{
	"TAB_HIDDEN": true, "WINDOW_BLUR": true, "FULLSCREEN_EXIT": true,
	"COPY": true, "PASTE": true, "SESSION_REPLACED": true,
}

// validateProctoringEvents validates the client-generated UUIDv7 dedupe keys,
// event types, timestamps, and details. Repeated ids within one batch are
// collapsed to the first occurrence so a retry cannot fail on a duplicate.
func validateProctoringEvents(events []ProctoringEventInput, low, high time.Time) ([]ProctoringEventInput, *problem.Error) {
	unique := make([]ProctoringEventInput, 0, len(events))
	seen := make(map[uuid.UUID]struct{}, len(events))
	for _, ev := range events {
		if ev.ID == uuid.Nil || ev.ID.Version() != 7 {
			return nil, problem.New(problem.CodeValidationFailed, "event id must be a UUID version 7")
		}
		if _, ok := seen[ev.ID]; ok {
			continue
		}
		if !allowedEvents[ev.EventType] {
			return nil, problem.New(problem.CodeValidationFailed, "unknown proctoring event type")
		}
		if ev.OccurredAt.Before(low) || ev.OccurredAt.After(high) {
			return nil, problem.New(problem.CodeValidationFailed, "occurred_at is outside the attempt window")
		}
		details := ev.Details
		if len(details) == 0 {
			details = []byte(`{}`)
		}
		var obj map[string]any
		if err := json.Unmarshal(details, &obj); err != nil || len(details) > 1024 {
			return nil, problem.New(problem.CodeValidationFailed, "details must be a JSON object of at most 1 KiB")
		}
		ev.Details = details
		seen[ev.ID] = struct{}{}
		unique = append(unique, ev)
	}
	return unique, nil
}

// RecordProctoring stores a batch and applies the configured threshold.
func (s *Service) RecordProctoring(ctx context.Context, candidateID, attemptID, sessionID uuid.UUID, events []ProctoringEventInput, meta Meta) (ProctoringResponse, *problem.Error) {
	if !s.proctor.Allow(attemptID.String()) {
		return ProctoringResponse{}, problem.New(problem.CodeRateLimited, "too many proctoring batches")
	}
	if len(events) < 1 || len(events) > 50 {
		return ProctoringResponse{}, problem.New(problem.CodeValidationFailed, "events must contain between 1 and 50 entries")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ProctoringResponse{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := s.repo.GetAttemptForUpdate(ctx, tx, attemptID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && attempt.CandidateID != candidateID) {
		return ProctoringResponse{}, problem.New(problem.CodeNotFound, "attempt not found")
	}
	if err != nil {
		return ProctoringResponse{}, problem.AsError(err)
	}
	if attempt.ActiveSessionID == nil || *attempt.ActiveSessionID != sessionID {
		return ProctoringResponse{}, problem.New(problem.CodeAttemptSessionReplaced, "another session owns this attempt")
	}
	if attempt.Status != "IN_PROGRESS" {
		return ProctoringResponse{}, problem.New(problem.CodeAttemptAlreadySubmitted, "attempt is not in progress")
	}
	now := s.dbNowTx(ctx, tx)
	if now.After(attempt.DeadlineAt.Add(10 * time.Second)) {
		if perr := s.finalizeTx(ctx, tx, attempt, true, meta); perr != nil {
			return ProctoringResponse{}, perr
		}
		if err := tx.Commit(ctx); err != nil {
			return ProctoringResponse{}, problem.AsError(err)
		}
		return ProctoringResponse{Accepted: 0, AttemptStatus: "AUTO_SUBMITTED"}, problem.New(problem.CodeAttemptAlreadySubmitted, "attempt is not in progress")
	}
	low := attempt.StartedAt.Add(-time.Minute)
	high := attempt.DeadlineAt.Add(time.Minute)
	unique, perr := validateProctoringEvents(events, low, high)
	if perr != nil {
		return ProctoringResponse{}, perr
	}
	for _, ev := range unique {
		if err := s.repo.InsertProctoring(ctx, tx, attemptID, ev.ID, ev.EventType, ev.OccurredAt, ev.Details); err != nil {
			return ProctoringResponse{}, problem.AsError(err)
		}
	}
	status := attempt.Status
	if attempt.ViolationThreshold != nil {
		count, err := s.repo.CountViolations(ctx, tx, attemptID)
		if err != nil {
			return ProctoringResponse{}, problem.AsError(err)
		}
		if count >= int(*attempt.ViolationThreshold) {
			reason := "Violation threshold reached"
			inserted, err := s.repo.InsertSystemFlag(ctx, tx, attemptID, reason)
			if err != nil {
				return ProctoringResponse{}, problem.AsError(err)
			}
			if inserted {
				if err := s.audit.Record(ctx, tx, audit.Entry{
					EntityType: "candidate_attempts", EntityID: attemptID.String(), Action: "ATTEMPT_FLAGGED",
					Changes:   map[string]any{"source": "SYSTEM", "reason": reason},
					RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
				}); err != nil {
					return ProctoringResponse{}, problem.AsError(err)
				}
			}
			if attempt.ViolationAction == "AUTO_SUBMIT" {
				if perr := s.finalizeTx(ctx, tx, attempt, true, meta); perr != nil {
					return ProctoringResponse{}, perr
				}
				status = "AUTO_SUBMITTED"
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ProctoringResponse{}, problem.AsError(err)
	}
	return ProctoringResponse{Accepted: len(unique), AttemptStatus: status}, nil
}

// CreateCodeRun queues a RUN against the visible tests.
func (s *Service) CreateCodeRun(ctx context.Context, candidateID, attemptID, questionID, sessionID uuid.UUID, source string, meta Meta) (CodeRun, *problem.Error) {
	if !s.codeRuns.Allow(attemptID.String()) {
		return CodeRun{}, problem.New(problem.CodeRateLimited, "too many code runs")
	}
	if len(source) < 1 || len(source) > 65536 {
		return CodeRun{}, problem.New(problem.CodeSubmissionNotCoding, "source_code must be between 1 byte and 64 KiB")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CodeRun{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := s.repo.GetAttemptForUpdate(ctx, tx, attemptID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && attempt.CandidateID != candidateID) {
		return CodeRun{}, problem.New(problem.CodeNotFound, "attempt not found")
	}
	if err != nil {
		return CodeRun{}, problem.AsError(err)
	}
	if attempt.Status != "IN_PROGRESS" {
		return CodeRun{}, problem.New(problem.CodeAttemptAlreadySubmitted, "attempt is not in progress")
	}
	if attempt.ActiveSessionID == nil || *attempt.ActiveSessionID != sessionID {
		return CodeRun{}, problem.New(problem.CodeAttemptSessionReplaced, "another session owns this attempt")
	}
	now := s.dbNowTx(ctx, tx)
	if now.After(attempt.DeadlineAt.Add(10 * time.Second)) {
		if perr := s.finalizeTx(ctx, tx, attempt, true, meta); perr != nil {
			return CodeRun{}, perr
		}
		if err := tx.Commit(ctx); err != nil {
			return CodeRun{}, problem.AsError(err)
		}
		return CodeRun{}, problem.New(problem.CodeExamDeadlinePassed, "the attempt deadline has passed")
	}
	snap, perr := s.snapshotQuestion(ctx, tx, attempt, questionID)
	if perr != nil {
		return CodeRun{}, perr
	}
	if snap.Type != "CODING" {
		return CodeRun{}, problem.New(problem.CodeSubmissionNotCoding, "only CODING questions can be run")
	}
	if snap.CodeLanguage == nil || *snap.CodeLanguage == "" {
		return CodeRun{}, problem.New(problem.CodeSubmissionNotCoding, "coding question has no language")
	}
	run, err := s.repo.InsertCodeRun(ctx, tx, attemptID, questionID, *snap.CodeLanguage, source)
	if err != nil {
		return CodeRun{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return CodeRun{}, problem.AsError(err)
	}
	return run, nil
}

// CodeRuns returns the latest ten visible-only runs.
func (s *Service) CodeRuns(ctx context.Context, candidateID, attemptID, questionID uuid.UUID) ([]CodeRun, *problem.Error) {
	attempt, err := s.repo.GetAttempt(ctx, s.pool, attemptID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && attempt.CandidateID != candidateID) {
		return nil, problem.New(problem.CodeNotFound, "attempt not found")
	}
	if err != nil {
		return nil, problem.AsError(err)
	}
	snap, perr := s.snapshotQuestion(ctx, s.pool, attempt, questionID)
	if perr != nil {
		return nil, perr
	}
	if snap.Type != "CODING" {
		return nil, problem.New(problem.CodeSubmissionNotCoding, "only CODING questions can be run")
	}
	out, err := s.repo.CodeRuns(ctx, s.pool, attemptID, questionID, 10)
	if err != nil {
		return nil, problem.AsError(err)
	}
	return out, nil
}

func (s *Service) snapshotQuestion(ctx context.Context, q queryer, attempt AttemptContext, questionID uuid.UUID) (*groups.Snapshot, *problem.Error) {
	snaps, err := s.repo.Snapshots(ctx, q, attempt.GroupID, attempt.SectionID)
	if err != nil {
		return nil, problem.AsError(err)
	}
	for i := range snaps {
		if snaps[i].ID == questionID {
			return &snaps[i], nil
		}
	}
	return nil, problem.New(problem.CodeNotFound, "question not found in attempt")
}

// ExtendAttempt adds minutes to one IN_PROGRESS attempt.
func (s *Service) ExtendAttempt(ctx context.Context, actor, attemptID uuid.UUID, minutes int, reason string, meta Meta) (ExtensionResponse, *problem.Error) {
	if err := validateExtension(minutes, reason); err != nil {
		return ExtensionResponse{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ExtensionResponse{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := s.repo.GetAttemptForUpdate(ctx, tx, attemptID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ExtensionResponse{}, problem.New(problem.CodeNotFound, "attempt not found")
	}
	if err != nil {
		return ExtensionResponse{}, problem.AsError(err)
	}
	if attempt.Status != "IN_PROGRESS" {
		return ExtensionResponse{}, problem.New(problem.CodeAttemptExtensionNotAllowed, "only IN_PROGRESS attempts can be extended")
	}
	if attempt.ExtensionMinutes+minutes > 600 {
		return ExtensionResponse{}, problem.New(problem.CodeValidationFailed, "total extension cannot exceed 600 minutes")
	}
	ext := TimeExtension{ID: ids.New(), AttemptID: attemptID, Minutes: minutes, Reason: reason, CreatedBy: actor, CreatedAt: time.Now().UTC()}
	if err := s.repo.InsertExtension(ctx, tx, ext); err != nil {
		return ExtensionResponse{}, problem.AsError(err)
	}
	if err := s.repo.ExtendDeadline(ctx, tx, attemptID, minutes); err != nil {
		return ExtensionResponse{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, EntityType: "candidate_attempts", EntityID: attemptID.String(),
		Action: "ATTEMPT_TIME_EXTENDED", Changes: map[string]any{"minutes": minutes, "reason": reason},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return ExtensionResponse{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ExtensionResponse{}, problem.AsError(err)
	}
	updated, err := s.repo.GetAttempt(ctx, s.pool, attemptID)
	if err != nil {
		return ExtensionResponse{}, problem.AsError(err)
	}
	return ExtensionResponse{Extension: ext, DeadlineAt: updated.DeadlineAt, ExtensionMinutes: updated.ExtensionMinutes}, nil
}

// ExtendGroup extends every IN_PROGRESS attempt in a group/section and reports
// the skipped attempts.
func (s *Service) ExtendGroup(ctx context.Context, actor, groupID uuid.UUID, minutes int, reason string, sectionID *uuid.UUID, meta Meta) (GroupExtensionResponse, *problem.Error) {
	if err := validateExtension(minutes, reason); err != nil {
		return GroupExtensionResponse{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return GroupExtensionResponse{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `
SELECT id, extension_minutes, status FROM candidate_attempts
WHERE group_id=$1 AND ($2::uuid IS NULL OR section_id=$2)
FOR UPDATE`, groupID, sectionID)
	if err != nil {
		return GroupExtensionResponse{}, problem.AsError(err)
	}
	type item struct {
		id     uuid.UUID
		ext    int
		status string
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.ext, &it.status); err != nil {
			rows.Close()
			return GroupExtensionResponse{}, problem.AsError(err)
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return GroupExtensionResponse{}, problem.AsError(err)
	}
	result := GroupExtensionResponse{Minutes: minutes, ExtendedIDs: []uuid.UUID{}, SkippedIDs: []uuid.UUID{}}
	for _, it := range items {
		if it.status != "IN_PROGRESS" || it.ext+minutes > 600 {
			result.SkippedIDs = append(result.SkippedIDs, it.id)
			continue
		}
		ext := TimeExtension{ID: ids.New(), AttemptID: it.id, Minutes: minutes, Reason: reason, CreatedBy: actor, CreatedAt: time.Now().UTC()}
		if err := s.repo.InsertExtension(ctx, tx, ext); err != nil {
			return GroupExtensionResponse{}, problem.AsError(err)
		}
		if err := s.repo.ExtendDeadline(ctx, tx, it.id, minutes); err != nil {
			return GroupExtensionResponse{}, problem.AsError(err)
		}
		if err := s.audit.Record(ctx, tx, audit.Entry{
			ActorUserID: &actor, EntityType: "candidate_attempts", EntityID: it.id.String(),
			Action: "ATTEMPT_TIME_EXTENDED", Changes: map[string]any{"minutes": minutes, "reason": reason},
			RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
		}); err != nil {
			return GroupExtensionResponse{}, problem.AsError(err)
		}
		result.ExtendedIDs = append(result.ExtendedIDs, it.id)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, EntityType: "assessment_groups", EntityID: groupID.String(),
		Action: "GROUP_TIME_EXTENDED", Changes: map[string]any{"minutes": minutes, "reason": reason, "extended": len(result.ExtendedIDs)},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return GroupExtensionResponse{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return GroupExtensionResponse{}, problem.AsError(err)
	}
	return result, nil
}

func validateExtension(minutes int, reason string) *problem.Error {
	if minutes < 1 || minutes > 120 {
		return problem.New(problem.CodeValidationFailed, "minutes must be between 1 and 120")
	}
	if n := len([]rune(strings.TrimSpace(reason))); n < 5 || n > 500 {
		return problem.New(problem.CodeValidationFailed, "reason must be between 5 and 500 characters")
	}
	return nil
}

// ScoreAnswer applies a manual score to an essay or a failed coding submission.
func (s *Service) ScoreAnswer(ctx context.Context, actor, attemptID, questionID uuid.UUID, version, points int, feedback *string, meta Meta) (ScoreResponse, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ScoreResponse{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := s.repo.GetAttemptForUpdate(ctx, tx, attemptID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ScoreResponse{}, problem.New(problem.CodeNotFound, "attempt not found")
	}
	if err != nil {
		return ScoreResponse{}, problem.AsError(err)
	}
	if attempt.Status == "IN_PROGRESS" {
		now := s.dbNowTx(ctx, tx)
		if !now.After(attempt.DeadlineAt.Add(10 * time.Second)) {
			return ScoreResponse{}, problem.New(problem.CodeAttemptNotSubmitted, "attempt is still in progress")
		}
		if perr := s.finalizeTx(ctx, tx, attempt, true, meta); perr != nil {
			return ScoreResponse{}, perr
		}
		attempt, err = s.repo.GetAttemptForUpdate(ctx, tx, attemptID)
		if err != nil {
			return ScoreResponse{}, problem.AsError(err)
		}
	}
	if attempt.Version != version {
		return ScoreResponse{}, problem.New(problem.CodeConcurrencyConflict, "Version conflict; please reload latest data")
	}
	snap, perr := s.snapshotQuestion(ctx, tx, attempt, questionID)
	if perr != nil {
		return ScoreResponse{}, perr
	}
	if feedback != nil && len([]rune(*feedback)) > 2000 {
		return ScoreResponse{}, problem.New(problem.CodeValidationFailed, "feedback must be at most 2000 characters")
	}
	if points < 0 || points > snap.Points {
		return ScoreResponse{}, problem.New(problem.CodeAttemptScoreOutOfRange, "points are outside the question range")
	}
	switch snap.Type {
	case "ESSAY":
	case "CODING":
		var runStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM code_submissions WHERE attempt_id=$1 AND question_id=$2 AND kind='SCORE'`, attemptID, questionID).Scan(&runStatus); err != nil || runStatus != "ERROR" {
			return ScoreResponse{}, problem.New(problem.CodeAttemptAnswerInvalid, "coding answers can only be scored after a failed SCORE run")
		}
	default:
		return ScoreResponse{}, problem.New(problem.CodeAttemptAnswerInvalid, "only essay or failed coding answers can be scored manually")
	}
	tag, err := tx.Exec(ctx, `
UPDATE candidate_answers
SET points_awarded=$3, feedback=$4, scored_by=$5, scored_at=NOW(), updated_at=NOW()
WHERE attempt_id=$1 AND question_id=$2`, attemptID, questionID, points, feedback, actor)
	if err != nil {
		return ScoreResponse{}, problem.AsError(err)
	}
	if tag.RowsAffected() == 0 {
		return ScoreResponse{}, problem.New(problem.CodeNotFound, "answer not found")
	}
	if err := s.repo.BumpVersion(ctx, tx, attemptID); err != nil {
		return ScoreResponse{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, EntityType: "candidate_attempts", EntityID: attemptID.String(),
		Action: "ATTEMPT_ANSWER_SCORED", Changes: map[string]any{"question_id": questionID, "points_awarded": points},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return ScoreResponse{}, problem.AsError(err)
	}
	allScored, score, err := s.repo.AllScored(ctx, tx, attemptID)
	if err != nil {
		return ScoreResponse{}, problem.AsError(err)
	}
	if allScored {
		if err := s.repo.MarkGraded(ctx, tx, attemptID, score); err != nil {
			return ScoreResponse{}, problem.AsError(err)
		}
		if err := s.audit.Record(ctx, tx, audit.Entry{
			ActorUserID: &actor, EntityType: "candidate_attempts", EntityID: attemptID.String(),
			Action: "ATTEMPT_GRADED", Changes: map[string]any{"score_points": score},
			RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
		}); err != nil {
			return ScoreResponse{}, problem.AsError(err)
		}
	}
	if s.email != nil {
		if err := s.email.EnqueueResultEmail(ctx, tx, attempt.GroupID, attempt.CandidateID); err != nil {
			return ScoreResponse{}, problem.AsError(err)
		}
	}
	updated, err := s.repo.GetAttempt(ctx, tx, attemptID)
	if err != nil {
		return ScoreResponse{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ScoreResponse{}, problem.AsError(err)
	}
	summary, perr := s.attemptSummary(ctx, s.pool, updated, true)
	if perr != nil {
		return ScoreResponse{}, perr
	}
	answers, err := s.repo.Answers(ctx, s.pool, attemptID)
	if err != nil {
		return ScoreResponse{}, problem.AsError(err)
	}
	item, perr := s.answerItem(ctx, s.pool, attemptID, snap, answers[questionID], true)
	if perr != nil {
		return ScoreResponse{}, perr
	}
	return ScoreResponse{Answer: item, Attempt: summary}, nil
}
