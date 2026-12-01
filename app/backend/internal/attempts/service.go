package attempts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/examrules"
	"assessmentlab/internal/groups"
	"assessmentlab/internal/platform/clock"
	"assessmentlab/internal/platform/ids"
	"assessmentlab/internal/platform/problem"
)

type EmailQueue interface {
	EnqueueResultEmail(ctx context.Context, tx pgx.Tx, groupID, candidateID uuid.UUID) error
}

type Presigner interface {
	PresignAttachmentWithExpiry(ctx context.Context, mediaID uuid.UUID) (string, time.Time, error)
}

type Options struct {
	MinuteSeconds     int
	AnswerPerMinute   int
	HeartbeatPerMin   int
	ProctorPerMinute  int
	CodeRunsPerMinute int
}

type Service struct {
	repo     *Repository
	pool     *pgxpool.Pool
	audit    *audit.Service
	clock    clock.Clock
	opts     Options
	email    EmailQueue
	presign  Presigner
	answers  *Limiter
	beats    *Limiter
	proctor  *Limiter
	codeRuns *Limiter
}

func NewService(repo *Repository, pool *pgxpool.Pool, auditSvc *audit.Service, opts Options) *Service {
	if opts.MinuteSeconds <= 0 {
		opts.MinuteSeconds = 60
	}
	if opts.AnswerPerMinute <= 0 {
		opts.AnswerPerMinute = 120
	}
	if opts.HeartbeatPerMin <= 0 {
		opts.HeartbeatPerMin = 12
	}
	if opts.ProctorPerMinute <= 0 {
		opts.ProctorPerMinute = 30
	}
	if opts.CodeRunsPerMinute <= 0 {
		opts.CodeRunsPerMinute = 6
	}
	return &Service{
		repo: repo, pool: pool, audit: auditSvc, clock: clock.System{}, opts: opts,
		answers:  NewLimiter(opts.AnswerPerMinute, time.Minute),
		beats:    NewLimiter(opts.HeartbeatPerMin, time.Minute),
		proctor:  NewLimiter(opts.ProctorPerMinute, time.Minute),
		codeRuns: NewLimiter(opts.CodeRunsPerMinute, time.Minute),
	}
}

func (s *Service) SetEmailQueue(q EmailQueue) { s.email = q }
func (s *Service) SetPresigner(p Presigner)   { s.presign = p }

// Start starts or resumes one section attempt.
func (s *Service) Start(ctx context.Context, candidateID, sectionID, sessionID uuid.UUID, meta Meta) (ExamAttempt, bool, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ExamAttempt{}, false, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	sec, err := s.repo.SectionContext(ctx, tx, sectionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ExamAttempt{}, false, problem.New(problem.CodeNotFound, "exam section not found")
	}
	if err != nil {
		return ExamAttempt{}, false, problem.AsError(err)
	}
	member, err := s.repo.IsMember(ctx, tx, sec.GroupID, candidateID)
	if err != nil {
		return ExamAttempt{}, false, problem.AsError(err)
	}
	if !member {
		return ExamAttempt{}, false, problem.New(problem.CodeNotFound, "exam section not found")
	}

	existing, err := s.repo.ExistingAttempt(ctx, tx, sectionID, candidateID)
	if err == nil {
		resp, perr := s.resume(ctx, tx, existing, sessionID, meta)
		if perr != nil {
			return ExamAttempt{}, false, perr
		}
		if err := tx.Commit(ctx); err != nil {
			return ExamAttempt{}, false, problem.AsError(err)
		}
		return resp, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ExamAttempt{}, false, problem.AsError(err)
	}

	now := s.dbNowTx(ctx, tx)
	if sec.GroupStatus != "PUBLISHED" {
		return ExamAttempt{}, false, problem.New(problem.CodeExamNotOpen, "exam is not published")
	}
	if sec.StartAt != nil && now.Before(*sec.StartAt) {
		return ExamAttempt{}, false, problem.New(problem.CodeExamNotOpen, "exam has not started")
	}
	if sec.EndAt != nil && !now.Before(*sec.EndAt) {
		return ExamAttempt{}, false, problem.New(problem.CodeExamClosed, "exam has ended")
	}

	rules, err := s.repo.SectionsForRules(ctx, tx, sec.GroupID)
	if err != nil {
		return ExamAttempt{}, false, problem.AsError(err)
	}
	hash := examrules.VersionHash(sec.ProctoringLevel, sec.ViolationThreshold, sec.ViolationAction, rules)
	agreed, err := s.repo.AgreementExists(ctx, tx, sec.GroupID, candidateID, hash)
	if err != nil {
		return ExamAttempt{}, false, problem.AsError(err)
	}
	if !agreed {
		return ExamAttempt{}, false, problem.New(problem.CodeExamAgreementRequired, "accept the current rules before starting")
	}
	if sec.SectionPosition == 1 && sec.LatestStartAt != nil && now.After(*sec.LatestStartAt) {
		return ExamAttempt{}, false, problem.New(problem.CodeExamLatestStartPassed, "the latest start time has passed")
	}
	if sec.SectionPosition > 1 {
		prev, err := s.repo.PreviousSectionStatus(ctx, tx, sec.GroupID, sec.SectionPosition-1, candidateID)
		if err != nil {
			return ExamAttempt{}, false, problem.AsError(err)
		}
		if prev == "" || prev == "IN_PROGRESS" {
			return ExamAttempt{}, false, problem.New(problem.CodeExamSectionLocked, "the previous section is not finished")
		}
	}
	maxPoints, err := s.repo.MaxPoints(ctx, tx, sectionID)
	if err != nil {
		return ExamAttempt{}, false, problem.AsError(err)
	}
	if maxPoints < 1 {
		return ExamAttempt{}, false, problem.New(problem.CodeExamNotOpen, "this section has no scored questions")
	}
	var seed *int64
	if sec.IsShuffled {
		v := randomSeed()
		seed = &v
	}
	attempt, err := s.repo.InsertAttempt(ctx, tx, Attempt{
		GroupID: sec.GroupID, SectionID: sectionID, CandidateID: candidateID,
		MaxPoints: maxPoints, ShuffleSeed: seed, ActiveSessionID: &sessionID,
		IPAddress: optString(meta.IP), UserAgent: optString(meta.UserAgent),
	}, sec.SectionDuration, sec.GroupDuration, sec.EndAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// Another request won the unique (section_id, candidate_id) race.
		existing, e := s.repo.ExistingAttempt(ctx, tx, sectionID, candidateID)
		if e != nil {
			return ExamAttempt{}, false, problem.AsError(e)
		}
		resp, perr := s.resume(ctx, tx, existing, sessionID, meta)
		if perr != nil {
			return ExamAttempt{}, false, perr
		}
		if err := tx.Commit(ctx); err != nil {
			return ExamAttempt{}, false, problem.AsError(err)
		}
		return resp, false, nil
	}
	if err != nil {
		return ExamAttempt{}, false, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		EntityType: "candidate_attempts", EntityID: attempt.ID.String(), Action: "ATTEMPT_STARTED",
		Changes:   map[string]any{"section_id": sectionID},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return ExamAttempt{}, false, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ExamAttempt{}, false, problem.AsError(err)
	}
	seq, _ := s.repo.LastClientSeq(ctx, s.pool, attempt.ID)
	return examAttempt(attempt, seq, now), true, nil
}

func (s *Service) resume(ctx context.Context, tx pgx.Tx, existing Attempt, sessionID uuid.UUID, meta Meta) (ExamAttempt, *problem.Error) {
	if existing.Status == "IN_PROGRESS" && (existing.ActiveSessionID == nil || *existing.ActiveSessionID != sessionID) {
		now := s.dbNowTx(ctx, tx)
		if s.isStrict(ctx, tx, existing.ID) && existing.LastHeartbeatAt != nil && now.Sub(*existing.LastHeartbeatAt) < 45*time.Second {
			return ExamAttempt{}, problem.New(problem.CodeAttemptSessionElsewhere, "another session is active for this attempt")
		}
		if err := s.repo.ClaimSession(ctx, tx, existing.ID, sessionID); err != nil {
			return ExamAttempt{}, problem.AsError(err)
		}
		details := []byte(`{"reason":"session_replaced"}`)
		_ = s.repo.InsertProctoring(ctx, tx, existing.ID, ids.New(), "SESSION_REPLACED", now, details)
		if err := s.audit.Record(ctx, tx, audit.Entry{
			EntityType: "candidate_attempts", EntityID: existing.ID.String(), Action: "ATTEMPT_SESSION_REPLACED",
			Changes:   map[string]any{"session_id": sessionID},
			RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
		}); err != nil {
			return ExamAttempt{}, problem.AsError(err)
		}
		existing.ActiveSessionID = &sessionID
	}
	seq, err := s.repo.LastClientSeq(ctx, tx, existing.ID)
	if err != nil {
		return ExamAttempt{}, problem.AsError(err)
	}
	return examAttempt(existing, seq, s.dbNowTx(ctx, tx)), nil
}

func (s *Service) isStrict(ctx context.Context, tx pgx.Tx, attemptID uuid.UUID) bool {
	var level string
	err := tx.QueryRow(ctx, `SELECT g.proctoring_level FROM candidate_attempts a JOIN assessment_groups g ON g.id=a.group_id WHERE a.id=$1`, attemptID).Scan(&level)
	return err == nil && level == "STRICT"
}

func (s *Service) dbNow(ctx context.Context) time.Time {
	var now time.Time
	if err := s.pool.QueryRow(ctx, `SELECT NOW()`).Scan(&now); err != nil {
		return s.clock.Now()
	}
	return now
}

func (s *Service) dbNowTx(ctx context.Context, tx pgx.Tx) time.Time {
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT NOW()`).Scan(&now); err != nil {
		return s.clock.Now()
	}
	return now
}

// Questions returns the candidate's questions without any answer key.
func (s *Service) Questions(ctx context.Context, candidateID, attemptID uuid.UUID) (QuestionsResponse, *problem.Error) {
	attempt, err := s.repo.GetAttempt(ctx, s.pool, attemptID)
	if errors.Is(err, pgx.ErrNoRows) {
		return QuestionsResponse{}, problem.New(problem.CodeNotFound, "attempt not found")
	}
	if err != nil {
		return QuestionsResponse{}, problem.AsError(err)
	}
	if attempt.CandidateID != candidateID {
		return QuestionsResponse{}, problem.New(problem.CodeNotFound, "attempt not found")
	}
	now := s.dbNow(ctx)
	if attempt.Status == "IN_PROGRESS" && now.After(attempt.DeadlineAt.Add(10*time.Second)) {
		if perr := s.autoSubmit(ctx, attemptID, Meta{}); perr != nil {
			return QuestionsResponse{}, perr
		}
		return QuestionsResponse{}, problem.New(problem.CodeExamDeadlinePassed, "the attempt deadline has passed")
	}
	snaps, err := s.repo.Snapshots(ctx, s.pool, attempt.GroupID, attempt.SectionID)
	if err != nil {
		return QuestionsResponse{}, problem.AsError(err)
	}
	answers, err := s.repo.Answers(ctx, s.pool, attemptID)
	if err != nil {
		return QuestionsResponse{}, problem.AsError(err)
	}
	if attempt.IsShuffled && attempt.ShuffleSeed != nil {
		snaps = shuffleSnapshots(snaps, *attempt.ShuffleSeed)
	}
	seq, _ := s.repo.LastClientSeq(ctx, s.pool, attemptID)
	resp := QuestionsResponse{
		Attempt:   examAttempt(attempt.Attempt, seq, now),
		Questions: make([]ExamQuestion, 0, len(snaps)),
	}
	for _, snap := range snaps {
		qv := ExamQuestion{
			QuestionID: snap.ID, Position: snap.Position, Type: snap.Type, Body: snap.Body,
			Points: snap.Points, Options: make([]OptionView, 0, len(snap.Options)),
			CodeLanguage: snap.CodeLanguage, StarterCode: snap.StarterCode,
			VisibleTestCases: []VisibleTestCase{},
		}
		options := snap.Options
		if attempt.IsShuffled && attempt.ShuffleSeed != nil {
			options = shuffleOptions(options, *attempt.ShuffleSeed)
		}
		for _, o := range options {
			qv.Options = append(qv.Options, OptionView{ID: o.ID, Position: o.Position, Body: o.Body})
		}
		for _, tc := range snap.TestCases {
			if !tc.IsHidden {
				qv.VisibleTestCases = append(qv.VisibleTestCases, VisibleTestCase{Position: tc.Position, Input: tc.Input, ExpectedOutput: tc.ExpectedOutput})
			}
		}
		if ans, ok := answers[snap.ID]; ok {
			qv.Answer = &AnswerView{
				SelectedOptionID: ans.SelectedOptionID, AnswerText: ans.AnswerText, SourceCode: ans.SourceCode,
				ClientSeq: ans.ClientSeq, IsMarkedForReview: ans.IsMarked,
			}
		}
		resp.Questions = append(resp.Questions, qv)
	}
	return resp, nil
}

type SaveAnswerInput struct {
	ClientSeq         int64      `json:"client_seq"`
	SelectedOptionID  *uuid.UUID `json:"selected_option_id"`
	AnswerText        *string    `json:"answer_text"`
	SourceCode        *string    `json:"source_code"`
	IsMarkedForReview bool       `json:"is_marked_for_review"`
}

// SaveAnswer upserts one answer when client_seq is newer.
func (s *Service) SaveAnswer(ctx context.Context, candidateID, attemptID, questionID, sessionID uuid.UUID, in SaveAnswerInput, meta Meta) (SaveAnswerResponse, *problem.Error) {
	if !s.answers.Allow(attemptID.String()) {
		return SaveAnswerResponse{}, problem.New(problem.CodeRateLimited, "too many answer saves")
	}
	if in.ClientSeq < 0 {
		return SaveAnswerResponse{}, problem.New(problem.CodeAttemptAnswerInvalid, "client_seq must be zero or greater")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SaveAnswerResponse{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := s.repo.GetAttemptForUpdate(ctx, tx, attemptID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && attempt.CandidateID != candidateID) {
		return SaveAnswerResponse{}, problem.New(problem.CodeNotFound, "attempt not found")
	}
	if err != nil {
		return SaveAnswerResponse{}, problem.AsError(err)
	}
	if attempt.Status != "IN_PROGRESS" {
		return SaveAnswerResponse{}, problem.New(problem.CodeAttemptAlreadySubmitted, "attempt is not in progress")
	}
	if attempt.ActiveSessionID == nil || *attempt.ActiveSessionID != sessionID {
		return SaveAnswerResponse{}, problem.New(problem.CodeAttemptSessionReplaced, "another session owns this attempt")
	}
	now := s.dbNowTx(ctx, tx)
	if now.After(attempt.DeadlineAt.Add(10 * time.Second)) {
		if perr := s.finalizeTx(ctx, tx, attempt, true, meta); perr != nil {
			return SaveAnswerResponse{}, perr
		}
		if err := tx.Commit(ctx); err != nil {
			return SaveAnswerResponse{}, problem.AsError(err)
		}
		return SaveAnswerResponse{}, problem.New(problem.CodeExamDeadlinePassed, "the attempt deadline has passed")
	}
	snaps, err := s.repo.Snapshots(ctx, tx, attempt.GroupID, attempt.SectionID)
	if err != nil {
		return SaveAnswerResponse{}, problem.AsError(err)
	}
	var snap *groups.Snapshot
	for i := range snaps {
		if snaps[i].ID == questionID {
			snap = &snaps[i]
			break
		}
	}
	if snap == nil {
		return SaveAnswerResponse{}, problem.New(problem.CodeAttemptAnswerInvalid, "question is not part of this attempt")
	}
	if perr := validateAnswer(snap, in); perr != nil {
		return SaveAnswerResponse{}, perr
	}
	applied, seq, updatedAt, err := s.repo.UpsertAnswer(ctx, tx, attemptID, attempt.GroupID, questionID,
		in.SelectedOptionID, in.AnswerText, in.SourceCode, in.ClientSeq, in.IsMarkedForReview)
	if err != nil {
		return SaveAnswerResponse{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return SaveAnswerResponse{}, problem.AsError(err)
	}
	return SaveAnswerResponse{QuestionID: questionID, ClientSeq: seq, Applied: applied, UpdatedAt: updatedAt}, nil
}

func validateAnswer(snap *groups.Snapshot, in SaveAnswerInput) *problem.Error {
	nonNull := 0
	if in.SelectedOptionID != nil {
		nonNull++
	}
	if in.AnswerText != nil {
		nonNull++
	}
	if in.SourceCode != nil {
		nonNull++
	}
	if nonNull > 1 {
		return problem.New(problem.CodeAttemptAnswerInvalid, "an answer must use exactly one answer kind")
	}
	switch snap.Type {
	case "MULTIPLE_CHOICE", "WEIGHTED_CHOICE":
		if in.AnswerText != nil || in.SourceCode != nil {
			return problem.New(problem.CodeAttemptAnswerInvalid, "choice answers only accept selected_option_id")
		}
		if in.SelectedOptionID != nil {
			found := false
			for _, o := range snap.Options {
				if o.ID == *in.SelectedOptionID {
					found = true
					break
				}
			}
			if !found {
				return problem.New(problem.CodeAttemptAnswerInvalid, "selected option is not part of the snapshot")
			}
		}
	case "ESSAY":
		if in.SelectedOptionID != nil || in.SourceCode != nil {
			return problem.New(problem.CodeAttemptAnswerInvalid, "essay answers only accept answer_text")
		}
		if in.AnswerText != nil && len([]rune(*in.AnswerText)) > 20000 {
			return problem.New(problem.CodeAttemptAnswerInvalid, "essay answers must be at most 20000 characters")
		}
	case "CODING":
		if in.SelectedOptionID != nil || in.AnswerText != nil {
			return problem.New(problem.CodeAttemptAnswerInvalid, "coding answers only accept source_code")
		}
		if in.SourceCode != nil && len(*in.SourceCode) > 65536 {
			return problem.New(problem.CodeAttemptAnswerInvalid, "source_code must be at most 64 KiB")
		}
	}
	return nil
}

// Submit finalizes an in-progress attempt.
func (s *Service) Submit(ctx context.Context, candidateID, attemptID, sessionID uuid.UUID, meta Meta) (ExamAttempt, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ExamAttempt{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := s.repo.GetAttemptForUpdate(ctx, tx, attemptID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && attempt.CandidateID != candidateID) {
		return ExamAttempt{}, problem.New(problem.CodeNotFound, "attempt not found")
	}
	if err != nil {
		return ExamAttempt{}, problem.AsError(err)
	}
	if attempt.Status != "IN_PROGRESS" {
		return ExamAttempt{}, problem.New(problem.CodeAttemptAlreadySubmitted, "attempt is not in progress")
	}
	if attempt.ActiveSessionID == nil || *attempt.ActiveSessionID != sessionID {
		return ExamAttempt{}, problem.New(problem.CodeAttemptSessionReplaced, "another session owns this attempt")
	}
	now := s.dbNowTx(ctx, tx)
	auto := now.After(attempt.DeadlineAt.Add(10 * time.Second))
	if perr := s.finalizeTx(ctx, tx, attempt, auto, meta); perr != nil {
		return ExamAttempt{}, perr
	}
	updated, err := s.repo.GetAttempt(ctx, tx, attemptID)
	if err != nil {
		return ExamAttempt{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ExamAttempt{}, problem.AsError(err)
	}
	seq, _ := s.repo.LastClientSeq(ctx, s.pool, attemptID)
	return examAttempt(updated.Attempt, seq, now), nil
}

// Heartbeat updates the session and lazily finalizes after the deadline.
func (s *Service) Heartbeat(ctx context.Context, candidateID, attemptID, sessionID uuid.UUID, meta Meta) (HeartbeatResponse, *problem.Error) {
	if !s.beats.Allow(attemptID.String()) {
		return HeartbeatResponse{}, problem.New(problem.CodeRateLimited, "too many heartbeats")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return HeartbeatResponse{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := s.repo.GetAttemptForUpdate(ctx, tx, attemptID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && attempt.CandidateID != candidateID) {
		return HeartbeatResponse{}, problem.New(problem.CodeNotFound, "attempt not found")
	}
	if err != nil {
		return HeartbeatResponse{}, problem.AsError(err)
	}
	if attempt.ActiveSessionID == nil || *attempt.ActiveSessionID != sessionID {
		return HeartbeatResponse{}, problem.New(problem.CodeAttemptSessionReplaced, "another session owns this attempt")
	}
	now := s.dbNowTx(ctx, tx)
	if attempt.Status == "IN_PROGRESS" {
		if now.After(attempt.DeadlineAt.Add(10 * time.Second)) {
			if perr := s.finalizeTx(ctx, tx, attempt, true, meta); perr != nil {
				return HeartbeatResponse{}, perr
			}
			attempt.Status = "AUTO_SUBMITTED"
		} else if err := s.repo.UpdateHeartbeat(ctx, tx, attemptID); err != nil {
			return HeartbeatResponse{}, problem.AsError(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return HeartbeatResponse{}, problem.AsError(err)
	}
	return HeartbeatResponse{AttemptID: attempt.ID, Status: attempt.Status, DeadlineAt: attempt.DeadlineAt, ExtensionMinutes: attempt.ExtensionMinutes, ServerNow: now}, nil
}

// FinalizeExpired finalizes one expired attempt for the sweeper.
func (s *Service) FinalizeExpired(ctx context.Context, attemptID uuid.UUID) *problem.Error {
	return s.autoSubmit(ctx, attemptID, Meta{})
}

// NotifyGroupResult enqueues the result email for a graded attempt.
func (s *Service) NotifyGroupResult(ctx context.Context, attemptID uuid.UUID) error {
	var groupID, candidateID uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT group_id, candidate_id FROM candidate_attempts WHERE id=$1`, attemptID).Scan(&groupID, &candidateID); err != nil {
		return err
	}
	if s.email == nil {
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.email.EnqueueResultEmail(ctx, tx, groupID, candidateID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// autoSubmit finalizes outside an existing transaction (used by Questions).
func (s *Service) autoSubmit(ctx context.Context, attemptID uuid.UUID, meta Meta) *problem.Error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	attempt, err := s.repo.GetAttemptForUpdate(ctx, tx, attemptID)
	if err != nil {
		return problem.AsError(err)
	}
	if attempt.Status == "IN_PROGRESS" {
		if perr := s.finalizeTx(ctx, tx, attempt, true, meta); perr != nil {
			return perr
		}
	}
	return problem.AsError(tx.Commit(ctx))
}

func examAttempt(a Attempt, lastSeq int64, now time.Time) ExamAttempt {
	return ExamAttempt{
		ID: a.ID, SectionID: a.SectionID, Status: a.Status, StartedAt: a.StartedAt,
		DeadlineAt: a.DeadlineAt, ExtensionMinutes: a.ExtensionMinutes, SubmittedAt: a.SubmittedAt,
		LastClientSeq: lastSeq, ServerNow: now,
	}
}

func randomSeed() int64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return time.Now().UnixNano() & (1<<62 - 1)
	}
	return int64(binary.BigEndian.Uint64(b[:]) & (1<<62 - 1))
}

func optString(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func isUnique(err error) bool {
	type pger interface{ SQLState() string }
	var p pger
	return errors.As(err, &p) && p.SQLState() == "23505"
}

func shuffleSnapshots(in []groups.Snapshot, seed int64) []groups.Snapshot {
	out := append([]groups.Snapshot(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		return keyLess(seed, out[i].ID, out[j].ID)
	})
	return out
}

func shuffleOptions(in []groups.SnapshotOption, seed int64) []groups.SnapshotOption {
	out := append([]groups.SnapshotOption(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		return keyLess(seed, out[i].ID, out[j].ID)
	})
	return out
}

func keyLess(seed int64, a, b uuid.UUID) bool {
	ka := orderKey(seed, a)
	kb := orderKey(seed, b)
	return string(ka[:]) < string(kb[:])
}

func orderKey(seed int64, id uuid.UUID) [32]byte {
	var buf [24]byte
	binary.BigEndian.PutUint64(buf[:8], uint64(seed))
	copy(buf[8:], id[:])
	return sha256.Sum256(buf[:])
}
