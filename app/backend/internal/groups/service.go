package groups

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/candidates"
	"assessmentlab/internal/divisions"
	"assessmentlab/internal/platform/clock"
	"assessmentlab/internal/platform/pii"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/reqctx"
	"assessmentlab/internal/questions"
)

type Service struct {
	repo       *Repository
	pool       *pgxpool.Pool
	audit      *audit.Service
	divisions  *divisions.Service
	candidates *candidates.Service
	questions  *questions.Service
	clock      clock.Clock
}

func NewService(repo *Repository, pool *pgxpool.Pool, auditSvc *audit.Service, divisionsSvc *divisions.Service, candidatesSvc *candidates.Service, questionsSvc *questions.Service, clk clock.Clock) *Service {
	if clk == nil {
		clk = clock.System{}
	}
	return &Service{repo: repo, pool: pool, audit: auditSvc, divisions: divisionsSvc, candidates: candidatesSvc, questions: questionsSvc, clock: clk}
}

func (s *Service) dto(g Group) DTO {
	return DTO{
		ID: g.ID, DivisionID: g.DivisionID, DivisionCode: g.DivisionCode, DivisionName: g.DivisionName,
		Name: g.Name, Description: g.Description, Status: g.Status,
		Phase:   PhaseFor(g.Status, g.StartAt, g.EndAt, s.clock.Now()),
		StartAt: g.StartAt, EndAt: g.EndAt, PublishedAt: g.PublishedAt, PublishedBy: g.PublishedBy,
		ClosedReason: g.ClosedReason, ArchivedAt: g.ArchivedAt, Version: g.Version,
		DurationMinutes: g.DurationMinutes, PassThresholdPercent: g.PassThresholdPercent,
		ScoreVisibility: g.ScoreVisibility, LatestStartAt: g.LatestStartAt,
		ProctoringLevel: g.ProctoringLevel, ViolationThreshold: g.ViolationThreshold,
		ViolationAction: g.ViolationAction,
		CandidatesCount: g.CandidatesCount, QuestionsCount: g.QuestionsCount, TotalPoints: g.TotalPoints,
		CreatedBy: g.CreatedBy, UpdatedBy: g.UpdatedBy, CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}
}

type CreateInput struct {
	DivisionID  uuid.UUID
	Name        string
	Description *string
	StartAt     *time.Time
	EndAt       *time.Time
}

func (s *Service) Create(ctx context.Context, in CreateInput, actor uuid.UUID, meta Meta) (DTO, *problem.Error) {
	exists, status, err := s.divisions.Exists(ctx, in.DivisionID)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	if !exists {
		return DTO{}, problem.New(problem.CodeNotFound, "division not found")
	}
	if status != "ACTIVE" {
		return DTO{}, problem.New(problem.CodeDivisionInactive, "division is inactive")
	}
	if in.StartAt != nil && in.EndAt != nil && !in.EndAt.After(*in.StartAt) {
		return DTO{}, problem.New(problem.CodeGroupInvalidDateRange, "end_at must be after start_at")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := s.repo.Insert(ctx, tx, Group{
		DivisionID: in.DivisionID, Name: in.Name, Description: in.Description,
		StartAt: in.StartAt, EndAt: in.EndAt, CreatedBy: actor,
	})
	if err != nil {
		if isGroupUniqueViolation(err) {
			return DTO{}, problem.New(problem.CodeGroupNameAlreadyExists, "Group name already exists in division")
		}
		return DTO{}, problem.AsError(err)
	}
	if err := s.repo.EnsureDefaultSection(ctx, tx, id); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "GROUP_CREATED", EntityType: "assessment_groups", EntityID: id.String(),
		Changes:   map[string]any{"division_id": in.DivisionID, "name": in.Name, "status": "DRAFT"},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.Get(ctx, id)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (DTO, *problem.Error) {
	g, err := s.repo.Get(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return DTO{}, problem.New(problem.CodeNotFound, "assessment group not found")
	}
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.dto(g), nil
}

func (s *Service) List(ctx context.Context, f ListFilter) ([]DTO, int64, error) {
	rows, total, err := s.repo.List(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	out := make([]DTO, 0, len(rows))
	for _, g := range rows {
		out = append(out, s.dto(g))
	}
	return out, total, nil
}

type UpdateInput struct {
	Version     int
	Name        *string
	Description *string
	DivisionID  *uuid.UUID
	StartAt     *time.Time
	EndAt       *time.Time

	DurationMinutes      Optional[int]
	PassThresholdPercent Optional[int]
	ScoreVisibility      Optional[string]
	LatestStartAt        Optional[time.Time]
	ProctoringLevel      Optional[string]
	ViolationThreshold   Optional[int]
	ViolationAction      Optional[string]
}

func (in UpdateInput) hasPhase2() bool {
	return in.DurationMinutes.Set || in.PassThresholdPercent.Set || in.ScoreVisibility.Set ||
		in.LatestStartAt.Set || in.ProctoringLevel.Set || in.ViolationThreshold.Set || in.ViolationAction.Set
}

func (in UpdateInput) hasTimingOrProctoring() bool {
	return in.DurationMinutes.Set || in.LatestStartAt.Set || in.ProctoringLevel.Set ||
		in.ViolationThreshold.Set || in.ViolationAction.Set
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, in UpdateInput, actor uuid.UUID, meta Meta) (DTO, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return DTO{}, perr
	}
	if current.Version != in.Version {
		return DTO{}, problem.New(problem.CodeConcurrencyConflict, "Version conflict; please reload latest data")
	}
	now := s.clock.Now()
	phase := PhaseFor(current.Status, current.StartAt, current.EndAt, now)

	newName := current.Name
	if in.Name != nil && *in.Name != current.Name {
		if perr := CheckOperation(OpEditName, current.Status, phase); perr != nil {
			return DTO{}, perr
		}
		newName = *in.Name
	}
	newDescription := current.Description
	if in.Description != nil {
		if perr := CheckOperation(OpEditDescription, current.Status, phase); perr != nil {
			return DTO{}, perr
		}
		newDescription = in.Description
	}
	newDivision := current.DivisionID
	if in.DivisionID != nil && *in.DivisionID != current.DivisionID {
		if perr := CheckOperation(OpChangeDivision, current.Status, phase); perr != nil {
			return DTO{}, perr
		}
		exists, status, err := s.divisions.Exists(ctx, *in.DivisionID)
		if err != nil {
			return DTO{}, problem.AsError(err)
		}
		if !exists {
			return DTO{}, problem.New(problem.CodeNotFound, "division not found")
		}
		if status != "ACTIVE" {
			return DTO{}, problem.New(problem.CodeDivisionInactive, "division is inactive")
		}
		newDivision = *in.DivisionID
	}

	newStart, newEnd := current.StartAt, current.EndAt
	if in.StartAt != nil {
		newStart = in.StartAt
	}
	if in.EndAt != nil {
		newEnd = in.EndAt
	}
	datesChanged := !equalTime(current.StartAt, newStart) || !equalTime(current.EndAt, newEnd)
	if datesChanged {
		if newStart != nil && newEnd != nil && !newEnd.After(*newStart) {
			return DTO{}, problem.New(problem.CodeGroupInvalidDateRange, "end_at must be after start_at")
		}
		switch current.Status {
		case "DRAFT":
		case "PUBLISHED":
			switch ptrValue(phase) {
			case "UPCOMING":
				if newStart != nil && !newStart.After(now) {
					return DTO{}, problem.New(problem.CodeGroupInvalidDateRange, "start_at must be in the future while UPCOMING")
				}
			case "ONGOING":
				if !equalTime(current.StartAt, newStart) {
					return DTO{}, problem.New(problem.CodeGroupOperationNotAllowed, "start_at cannot change while ONGOING")
				}
				if current.EndAt != nil && (newEnd == nil || !newEnd.After(*current.EndAt)) {
					return DTO{}, problem.New(problem.CodeGroupOperationNotAllowed, "end_at can only be extended while ONGOING")
				}
			default:
				return DTO{}, problem.New(problem.CodeGroupOperationNotAllowed, "schedule is frozen for this group phase")
			}
		default:
			return DTO{}, problem.New(problem.CodeGroupOperationNotAllowed, "schedule is frozen for archived groups")
		}
	}

	if perr := validatePhase2(current, phase, newStart, newEnd, in); perr != nil {
		return DTO{}, perr
	}
	durationMinutes, passThreshold, scoreVisibility, latestStart, proctoringLevel, violationThreshold, violationAction :=
		applyPhase2(current, in)
	if err := s.repo.UpdateMetadata(ctx, tx, id, newDivision, newName, newDescription, newStart, newEnd,
		durationMinutes, passThreshold, scoreVisibility, latestStart, proctoringLevel, violationThreshold, violationAction, actor); err != nil {
		if isGroupUniqueViolation(err) {
			return DTO{}, problem.New(problem.CodeGroupNameAlreadyExists, "Group name already exists in division")
		}
		return DTO{}, problem.AsError(err)
	}
	changes := map[string]any{"version": current.Version + 1}
	if in.Name != nil && *in.Name != current.Name {
		changes["name"] = *in.Name
	}
	if in.Description != nil {
		changes["description"] = in.Description
	}
	if in.DivisionID != nil && *in.DivisionID != current.DivisionID {
		changes["division_id"] = *in.DivisionID
	}
	if datesChanged {
		changes["start_at"] = newStart
		changes["end_at"] = newEnd
	}
	if in.hasPhase2() {
		changes["duration_minutes"] = durationMinutes
		changes["pass_threshold_percent"] = passThreshold
		changes["score_visibility"] = scoreVisibility
		changes["latest_start_at"] = latestStart
		changes["proctoring_level"] = proctoringLevel
		changes["violation_threshold"] = violationThreshold
		changes["violation_action"] = violationAction
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "GROUP_UPDATED", EntityType: "assessment_groups", EntityID: id.String(),
		Changes: changes, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.Get(ctx, id)
}

func (s *Service) Publish(ctx context.Context, id uuid.UUID, version int, actor uuid.UUID, meta Meta) (DTO, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return DTO{}, perr
	}
	if current.Status != "DRAFT" {
		return DTO{}, problem.New(problem.CodeGroupInvalidTransition, "only a DRAFT group can be published")
	}
	if current.Version != version {
		return DTO{}, problem.New(problem.CodeConcurrencyConflict, "Version conflict; please reload latest data")
	}
	if current.StartAt == nil || current.EndAt == nil || !current.EndAt.After(*current.StartAt) {
		return DTO{}, problem.New(problem.CodeGroupPublishPrecondition, "group must have a valid schedule before publishing").WithErrors(
			problem.FieldError{Field: "start_at/end_at", Code: "INVALID_SCHEDULE", Message: "start_at and end_at are required and end_at must be after start_at"})
	}
	divisionStatus, err := s.repo.LockDivision(ctx, tx, current.DivisionID)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	if divisionStatus != "ACTIVE" {
		return DTO{}, problem.New(problem.CodeGroupPublishPrecondition, "division is inactive").WithErrors(
			problem.FieldError{Field: "division_id", Code: "DIVISION_INACTIVE", Message: "division is inactive"})
	}

	members, err := s.repo.LockPublishMembers(ctx, tx, id)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	var inactiveMembers []string
	activeCount := 0
	for _, m := range members {
		if m.Status != "ACTIVE" || m.AnonymizedAt != nil {
			inactiveMembers = append(inactiveMembers, m.ID.String())
			continue
		}
		activeCount++
	}
	if len(inactiveMembers) > 0 {
		return DTO{}, problem.New(problem.CodeGroupPublishPrecondition, "one or more members are inactive or anonymized").WithOffendingIDs(inactiveMembers...)
	}
	if activeCount == 0 {
		return DTO{}, problem.New(problem.CodeGroupPublishPrecondition, "group must have at least one active candidate").WithErrors(
			problem.FieldError{Field: "candidates", Code: "REQUIRED", Message: "at least one active candidate is required"})
	}

	lockedQuestions, err := s.repo.LockPublishQuestions(ctx, tx, id)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	var inactiveQuestions []string
	for _, q := range lockedQuestions {
		if q.Status != "ACTIVE" || q.AnonymizedAt != nil {
			inactiveQuestions = append(inactiveQuestions, q.ID.String())
		}
	}
	if len(inactiveQuestions) > 0 {
		return DTO{}, problem.New(problem.CodeGroupPublishPrecondition, "one or more questions are inactive or deleted").WithOffendingIDs(inactiveQuestions...)
	}
	if len(lockedQuestions) == 0 {
		return DTO{}, problem.New(problem.CodeGroupPublishPrecondition, "group must have at least one active question").WithErrors(
			problem.FieldError{Field: "questions", Code: "REQUIRED", Message: "at least one active question is required"})
	}

	sections, err := s.repo.ListSections(ctx, id)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	if len(sections) == 0 {
		return DTO{}, problem.New(problem.CodeGroupPublishPrecondition, "group must have at least one section").WithErrors(
			problem.FieldError{Field: "sections", Code: "REQUIRED", Message: "at least one section is required"})
	}
	sectionByID := make(map[uuid.UUID]Section, len(sections))
	for _, sec := range sections {
		if len(sec.QuestionIDs) == 0 {
			return DTO{}, problem.New(problem.CodeGroupPublishPrecondition, "every section must contain at least one question").WithErrors(
				problem.FieldError{Field: "sections", Code: "EMPTY_SECTION", Message: "section " + sec.Title + " has no questions"})
		}
		sectionByID[sec.ID] = sec
	}
	rows, err := s.repo.ListQuestionRowsTx(ctx, tx, id)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.QuestionID)
	}
	data, err := s.questions.LoadForGroup(ctx, ids, true)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	now := s.clock.Now()
	for _, row := range rows {
		d, ok := data[row.QuestionID]
		if !ok {
			return DTO{}, problem.New(problem.CodeGroupPublishPrecondition, "question data is unavailable").WithOffendingIDs(row.QuestionID.String())
		}
		sec, ok := sectionByID[row.SectionID]
		if !ok {
			return DTO{}, problem.New(problem.CodeGroupPublishPrecondition, "every question must belong to exactly one section").WithOffendingIDs(row.QuestionID.String())
		}
		if perr := codingPublishCheck(d); perr != nil {
			return DTO{}, perr
		}
		snap := Snapshot{
			ID: d.ID, Position: row.Position, Version: d.Version, Type: d.Type, Body: d.Body, Difficulty: d.Difficulty, Tags: d.Tags,
			AnswerGuideline: d.AnswerGuideline, Points: row.Points, CapturedAt: now,
			SectionID: sec.ID, SectionPosition: sec.Position, SectionTitle: sec.Title,
			SectionCategoryID: sec.CategoryID, SectionDurationMinutes: sec.DurationMinutes,
			SectionIsShuffled: sec.IsShuffled,
			CodeLanguage:      d.CodeLanguage, StarterCode: d.StarterCode,
		}
		for _, tc := range d.TestCases {
			snap.TestCases = append(snap.TestCases, SnapshotTestCase{
				Position: tc.Position, Input: tc.Input, ExpectedOutput: tc.ExpectedOutput, IsHidden: tc.IsHidden,
			})
		}
		for _, o := range d.Options {
			correct := o.IsCorrect != nil && *o.IsCorrect
			snap.Options = append(snap.Options, SnapshotOption{ID: o.ID, Position: o.Position, Body: o.Body, IsCorrect: correct, Weight: o.Weight})
		}
		for _, a := range d.Attachments {
			snap.Attachments = append(snap.Attachments, SnapshotAttach{
				MediaID: a.MediaID, Position: a.Position, ContentType: a.ContentType,
				SizeBytes: a.SizeBytes, OriginalFilename: a.OriginalFilename,
			})
		}
		raw, err := json.Marshal(snap)
		if err != nil {
			return DTO{}, problem.AsError(err)
		}
		if err := s.repo.SetSnapshot(ctx, tx, id, row.QuestionID, d.Version, raw); err != nil {
			return DTO{}, problem.AsError(err)
		}
	}

	if err := s.repo.Transition(ctx, tx, id, "PUBLISHED", actor); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "GROUP_PUBLISHED", EntityType: "assessment_groups", EntityID: id.String(),
		Changes:   map[string]any{"questions_count": len(rows), "candidates_count": activeCount},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.Get(ctx, id)
}

func (s *Service) Unpublish(ctx context.Context, id uuid.UUID, version int, actor uuid.UUID, meta Meta) (DTO, *problem.Error) {
	return s.transition(ctx, id, version, actor, meta, OpUnpublish, "GROUP_UNPUBLISHED", func(tx pgx.Tx) error {
		if err := s.repo.Unpublish(ctx, tx, id, actor); err != nil {
			return err
		}
		return s.repo.ClearSnapshots(ctx, tx, id)
	})
}

func (s *Service) Archive(ctx context.Context, id uuid.UUID, version int, actor uuid.UUID, meta Meta) (DTO, *problem.Error) {
	return s.transition(ctx, id, version, actor, meta, OpArchive, "GROUP_ARCHIVED", func(tx pgx.Tx) error {
		return s.repo.Archive(ctx, tx, id, actor)
	})
}

func (s *Service) Close(ctx context.Context, id uuid.UUID, version int, reason string, actor uuid.UUID, meta Meta) (DTO, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return DTO{}, perr
	}
	now := s.clock.Now()
	phase := PhaseFor(current.Status, current.StartAt, current.EndAt, now)
	if perr := CheckOperation(OpClose, current.Status, phase); perr != nil {
		return DTO{}, perr
	}
	if current.StartAt != nil && !now.After(*current.StartAt) {
		return DTO{}, problem.New(problem.CodeGroupInvalidTransition, "cannot close a group exactly at start_at")
	}
	if current.Version != version {
		return DTO{}, problem.New(problem.CodeConcurrencyConflict, "Version conflict; please reload latest data")
	}
	if err := s.repo.Close(ctx, tx, id, reason, actor); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "GROUP_CLOSED", EntityType: "assessment_groups", EntityID: id.String(),
		Changes: map[string]any{"reason": reason}, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.Get(ctx, id)
}

func (s *Service) transition(ctx context.Context, id uuid.UUID, version int, actor uuid.UUID, meta Meta, op Operation, action string, apply func(pgx.Tx) error) (DTO, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return DTO{}, perr
	}
	phase := PhaseFor(current.Status, current.StartAt, current.EndAt, s.clock.Now())
	if perr := CheckOperation(op, current.Status, phase); perr != nil {
		return DTO{}, perr
	}
	if current.Version != version {
		return DTO{}, problem.New(problem.CodeConcurrencyConflict, "Version conflict; please reload latest data")
	}
	if err := apply(tx); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: action, EntityType: "assessment_groups", EntityID: id.String(),
		Changes: map[string]any{"version": current.Version + 1}, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.Get(ctx, id)
}

func (s *Service) SoftDelete(ctx context.Context, id, actor uuid.UUID, meta Meta) *problem.Error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return perr
	}
	if perr := CheckOperation(OpSoftDelete, current.Status, nil); perr != nil {
		return perr
	}
	if err := s.repo.SoftDelete(ctx, tx, id, actor); err != nil {
		return problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "GROUP_DELETED", EntityType: "assessment_groups", EntityID: id.String(),
		Changes: map[string]any{"deleted": true}, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return problem.AsError(err)
	}
	return problem.AsError(tx.Commit(ctx))
}

func (s *Service) ListCandidates(ctx context.Context, id uuid.UUID, canReadPII bool) ([]CandidateItem, *problem.Error) {
	if _, perr := s.Get(ctx, id); perr != nil {
		return nil, perr
	}
	rows, err := s.repo.ListCandidates(ctx, id)
	if err != nil {
		return nil, problem.AsError(err)
	}
	out := make([]CandidateItem, 0, len(rows))
	for _, r := range rows {
		item := CandidateItem{
			CandidateID: r.ID, FullName: r.FullName, Email: r.Email, Phone: r.Phone, Status: r.Status,
			AddedAt: r.AddedAt, PIIMasked: !canReadPII,
		}
		if !canReadPII {
			item.Email = pii.MaskEmail(r.Email)
			if r.Phone != nil {
				masked := pii.MaskPhone(*r.Phone)
				item.Phone = &masked
			}
		}
		out = append(out, item)
	}
	return out, nil
}

type BulkResult struct {
	AddedIDs         []uuid.UUID `json:"added_ids"`
	AlreadyMemberIDs []uuid.UUID `json:"already_member_ids"`
}

func (s *Service) AddCandidates(ctx context.Context, id uuid.UUID, ids []uuid.UUID, actor uuid.UUID, meta Meta) (BulkResult, *problem.Error) {
	if len(ids) < 1 || len(ids) > 100 {
		return BulkResult{}, problem.New(problem.CodeGroupBulkLimitExceeded, "candidate_ids must contain between 1 and 100 identifiers")
	}
	ids = uniqueIDs(ids)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BulkResult{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return BulkResult{}, perr
	}
	phase := PhaseFor(current.Status, current.StartAt, current.EndAt, s.clock.Now())
	if perr := CheckOperation(OpAddCandidate, current.Status, phase); perr != nil {
		return BulkResult{}, perr
	}
	_, missing, inactive, err := s.candidates.LockMembers(ctx, tx, ids)
	if err != nil {
		return BulkResult{}, problem.AsError(err)
	}
	if len(missing) > 0 {
		return BulkResult{}, problem.New(problem.CodeNotFound, "one or more candidates were not found").WithOffendingIDs(uuidStrings(missing)...)
	}
	if len(inactive) > 0 {
		return BulkResult{}, problem.New(problem.CodeGroupMemberInactive, "one or more members are inactive or deleted").WithOffendingIDs(uuidStrings(inactive)...)
	}
	already, err := s.repo.MemberIDs(ctx, tx, id, ids)
	if err != nil {
		return BulkResult{}, problem.AsError(err)
	}
	added, err := s.repo.AddCandidates(ctx, tx, id, actor, ids)
	if err != nil {
		return BulkResult{}, problem.AsError(err)
	}
	if len(added) > 0 {
		if err := s.audit.Record(ctx, tx, audit.Entry{
			ActorUserID: &actor, Action: "GROUP_CANDIDATES_ADDED", EntityType: "assessment_groups", EntityID: id.String(),
			Changes: map[string]any{"added_ids": added}, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
		}); err != nil {
			return BulkResult{}, problem.AsError(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return BulkResult{}, problem.AsError(err)
	}
	return BulkResult{AddedIDs: nonNilIDs(added), AlreadyMemberIDs: nonNilIDs(already)}, nil
}

func (s *Service) RemoveCandidate(ctx context.Context, id, candidateID, actor uuid.UUID, meta Meta) *problem.Error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return perr
	}
	phase := PhaseFor(current.Status, current.StartAt, current.EndAt, s.clock.Now())
	if perr := CheckOperation(OpRemoveCandidate, current.Status, phase); perr != nil {
		return perr
	}
	if err := s.repo.RemoveCandidate(ctx, tx, id, candidateID); errors.Is(err, pgx.ErrNoRows) {
		return problem.New(problem.CodeNotFound, "candidate is not a member of this group")
	} else if err != nil {
		return problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "GROUP_CANDIDATE_REMOVED", EntityType: "assessment_groups", EntityID: id.String(),
		Changes: map[string]any{"candidate_id": candidateID}, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return problem.AsError(err)
	}
	return problem.AsError(tx.Commit(ctx))
}

// ListQuestions reads live questions for DRAFT and frozen snapshots otherwise.
func (s *Service) ListQuestions(ctx context.Context, id uuid.UUID, canReadAnswerKey bool) ([]QuestionItem, *problem.Error) {
	g, perr := s.Get(ctx, id)
	if perr != nil {
		return nil, perr
	}
	rows, err := s.repo.ListQuestionRows(ctx, g.ID)
	if err != nil {
		return nil, problem.AsError(err)
	}
	if g.Status == "DRAFT" {
		ids := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.QuestionID)
		}
		data, err := s.questions.LoadForGroup(ctx, ids, canReadAnswerKey)
		if err != nil {
			return nil, problem.AsError(err)
		}
		out := make([]QuestionItem, 0, len(rows))
		for _, r := range rows {
			d, ok := data[r.QuestionID]
			if !ok {
				continue
			}
			out = append(out, QuestionItem{
				QuestionID: r.QuestionID, Position: r.Position, Points: r.Points,
				Type: d.Type, Body: d.Body, Difficulty: d.Difficulty, Tags: d.Tags,
				AnswerGuideline: d.AnswerGuideline, Options: d.Options, Attachments: d.Attachments,
				IsSnapshot: false, QuestionVersion: nil, CapturedAt: nil,
			})
		}
		return out, nil
	}
	out := make([]QuestionItem, 0, len(rows))
	for _, r := range rows {
		if len(r.Snapshot) == 0 {
			continue
		}
		var snap Snapshot
		if err := json.Unmarshal(r.Snapshot, &snap); err != nil {
			continue
		}
		item := QuestionItem{
			QuestionID: r.QuestionID, Position: r.Position, Points: r.Points,
			Type: snap.Type, Body: snap.Body, Difficulty: snap.Difficulty, Tags: snap.Tags,
			AnswerGuideline: snap.AnswerGuideline, IsSnapshot: true, QuestionVersion: r.QuestionVersion,
			CapturedAt: &snap.CapturedAt, Options: []questions.OptionDTO{}, Attachments: []questions.AttachmentDTO{},
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		for _, o := range snap.Options {
			od := questions.OptionDTO{ID: o.ID, Position: o.Position, Body: o.Body}
			if canReadAnswerKey {
				correct := o.IsCorrect
				od.IsCorrect = &correct
			}
			item.Options = append(item.Options, od)
		}
		for _, a := range snap.Attachments {
			ad := questions.AttachmentDTO{
				MediaID: a.MediaID, Position: a.Position, ContentType: a.ContentType,
				SizeBytes: a.SizeBytes, OriginalFilename: a.OriginalFilename,
			}
			if url, err := s.questions.PresignAttachment(ctx, a.MediaID); err == nil {
				ad.URL = url
			}
			item.Attachments = append(item.Attachments, ad)
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) AddQuestions(ctx context.Context, id uuid.UUID, ids []uuid.UUID, points int, actor uuid.UUID, meta Meta) (BulkResult, *problem.Error) {
	if len(ids) < 1 || len(ids) > 100 {
		return BulkResult{}, problem.New(problem.CodeGroupBulkLimitExceeded, "question_ids must contain between 1 and 100 identifiers")
	}
	if points < 1 || points > 100 {
		return BulkResult{}, problem.New(problem.CodeValidationFailed, "points must be between 1 and 100")
	}
	ids = uniqueIDs(ids)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BulkResult{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return BulkResult{}, perr
	}
	if perr := CheckOperation(OpAddQuestion, current.Status, nil); perr != nil {
		return BulkResult{}, perr
	}
	if _, perr := s.questions.LockForGroup(ctx, tx, ids, false); perr != nil {
		return BulkResult{}, perr
	}
	added, err := s.repo.AddQuestions(ctx, tx, id, actor, ids, points)
	if err != nil {
		return BulkResult{}, problem.AsError(err)
	}
	already := difference(ids, added)
	if len(added) > 0 {
		if err := s.audit.Record(ctx, tx, audit.Entry{
			ActorUserID: &actor, Action: "GROUP_QUESTIONS_ADDED", EntityType: "assessment_groups", EntityID: id.String(),
			Changes: map[string]any{"added_ids": added, "points": points}, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
		}); err != nil {
			return BulkResult{}, problem.AsError(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return BulkResult{}, problem.AsError(err)
	}
	return BulkResult{AddedIDs: nonNilIDs(added), AlreadyMemberIDs: nonNilIDs(already)}, nil
}

func (s *Service) ReorderQuestions(ctx context.Context, id uuid.UUID, ids []uuid.UUID, actor uuid.UUID, meta Meta) *problem.Error {
	if len(ids) < 1 || len(ids) > 100 {
		return problem.New(problem.CodeGroupBulkLimitExceeded, "question_ids must contain between 1 and 100 identifiers")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return perr
	}
	if perr := CheckOperation(OpReorderQuestions, current.Status, nil); perr != nil {
		return perr
	}
	existing, err := s.repo.ListQuestionRowsTx(ctx, tx, id)
	if err != nil {
		return problem.AsError(err)
	}
	if len(existing) != len(ids) || !sameSet(ids, existing) {
		return problem.New(problem.CodeValidationFailed, "question_ids must list every question in the group exactly once")
	}
	if err := s.repo.ReorderQuestions(ctx, tx, id, ids); err != nil {
		return problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "GROUP_QUESTIONS_REORDERED", EntityType: "assessment_groups", EntityID: id.String(),
		Changes: map[string]any{"question_ids": ids}, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return problem.AsError(err)
	}
	return problem.AsError(tx.Commit(ctx))
}

func (s *Service) RemoveQuestion(ctx context.Context, id, questionID, actor uuid.UUID, meta Meta) *problem.Error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return perr
	}
	if perr := CheckOperation(OpRemoveQuestion, current.Status, nil); perr != nil {
		return perr
	}
	if _, err := s.repo.RemoveQuestion(ctx, tx, id, questionID); errors.Is(err, pgx.ErrNoRows) {
		return problem.New(problem.CodeNotFound, "question is not in this group")
	} else if err != nil {
		return problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "GROUP_QUESTION_REMOVED", EntityType: "assessment_groups", EntityID: id.String(),
		Changes: map[string]any{"question_id": questionID}, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return problem.AsError(err)
	}
	return problem.AsError(tx.Commit(ctx))
}

// CandidateGroups implements candidates.GroupHistoryPort.
func (s *Service) CandidateGroups(ctx context.Context, candidateID uuid.UUID) ([]candidates.GroupSummary, error) {
	rows, err := s.repo.CandidateGroups(ctx, candidateID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	out := make([]candidates.GroupSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, candidates.GroupSummary{
			GroupID: r.ID, GroupName: r.Name, DivisionCode: r.DivisionCode, DivisionName: r.DivisionName,
			Status: r.Status, Phase: PhaseFor(r.Status, r.StartAt, r.EndAt, now),
			StartAt: r.StartAt, EndAt: r.EndAt, AddedAt: r.AddedAt,
		})
	}
	return out, nil
}

func (s *Service) locked(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Group, *problem.Error) {
	g, err := s.repo.GetForUpdate(ctx, tx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Group{}, problem.New(problem.CodeNotFound, "assessment group not found")
	}
	if err != nil {
		return Group{}, problem.AsError(err)
	}
	return g, nil
}

func isGroupUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == "23505" && pgErr.ConstraintName == "uq_assessment_groups_division_name"
}

func equalTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func ptrValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

func nonNilIDs(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

func difference(all, remove []uuid.UUID) []uuid.UUID {
	rm := make(map[uuid.UUID]struct{}, len(remove))
	for _, id := range remove {
		rm[id] = struct{}{}
	}
	out := make([]uuid.UUID, 0, len(all))
	for _, id := range all {
		if _, ok := rm[id]; !ok {
			out = append(out, id)
		}
	}
	return out
}

func sameSet(ids []uuid.UUID, rows []QuestionRow) bool {
	if len(ids) != len(rows) {
		return false
	}
	seen := make(map[uuid.UUID]struct{}, len(rows))
	for _, r := range rows {
		seen[r.QuestionID] = struct{}{}
	}
	for _, id := range ids {
		if _, ok := seen[id]; !ok {
			return false
		}
	}
	return true
}

type Meta struct {
	RequestID string
	IP        string
	UserAgent string
}

func MetaFrom(ctx context.Context) Meta {
	return Meta{RequestID: reqctx.RequestID(ctx), IP: reqctx.ClientIP(ctx), UserAgent: reqctx.UserAgent(ctx)}
}

func validatePhase2(current Group, phase *string, newStart, newEnd *time.Time, in UpdateInput) *problem.Error {
	timingChanged := (in.DurationMinutes.Set && !eqIntPtr(in.DurationMinutes.Value, current.DurationMinutes)) ||
		(in.LatestStartAt.Set && !eqTimePtr(in.LatestStartAt.Value, current.LatestStartAt)) ||
		(in.ProctoringLevel.Set && !eqStringPtr(in.ProctoringLevel.Value, &current.ProctoringLevel)) ||
		(in.ViolationThreshold.Set && !eqIntPtr(in.ViolationThreshold.Value, intPtrFrom16(current.ViolationThreshold))) ||
		(in.ViolationAction.Set && !eqStringPtr(in.ViolationAction.Value, &current.ViolationAction))
	if timingChanged {
		allowed := current.Status == "DRAFT" || (current.Status == "PUBLISHED" && phase != nil && *phase == "UPCOMING")
		if !allowed {
			return problem.New(problem.CodeGroupOperationNotAllowed, "timing and proctoring can only change in DRAFT or PUBLISHED UPCOMING")
		}
	}
	if in.DurationMinutes.Set && in.DurationMinutes.Value != nil && (*in.DurationMinutes.Value < 5 || *in.DurationMinutes.Value > 600) {
		return problem.New(problem.CodeValidationFailed, "duration_minutes must be between 5 and 600 or null")
	}
	if in.PassThresholdPercent.Set && in.PassThresholdPercent.Value != nil && (*in.PassThresholdPercent.Value < 1 || *in.PassThresholdPercent.Value > 100) {
		return problem.New(problem.CodeValidationFailed, "pass_threshold_percent must be between 1 and 100 or null")
	}
	if in.ScoreVisibility.Set {
		if in.ScoreVisibility.Value == nil || !oneOfString(*in.ScoreVisibility.Value, "NEVER", "AFTER_SUBMIT", "AFTER_GRADED") {
			return problem.New(problem.CodeValidationFailed, "score_visibility must be NEVER, AFTER_SUBMIT, or AFTER_GRADED")
		}
	}
	if in.LatestStartAt.Set && in.LatestStartAt.Value != nil {
		latest := *in.LatestStartAt.Value
		if newStart == nil || newEnd == nil || !latest.After(*newStart) || !latest.Before(*newEnd) {
			return problem.New(problem.CodeGroupInvalidDateRange, "latest_start_at must be strictly inside the start/end window")
		}
	}
	if in.ProctoringLevel.Set {
		if in.ProctoringLevel.Value == nil || !oneOfString(*in.ProctoringLevel.Value, "BASIC", "STANDARD", "STRICT") {
			return problem.New(problem.CodeValidationFailed, "proctoring_level must be BASIC, STANDARD, or STRICT")
		}
	}
	if in.ViolationThreshold.Set && in.ViolationThreshold.Value != nil && (*in.ViolationThreshold.Value < 1 || *in.ViolationThreshold.Value > 50) {
		return problem.New(problem.CodeValidationFailed, "violation_threshold must be between 1 and 50 or null")
	}
	if in.ViolationAction.Set {
		if in.ViolationAction.Value == nil || !oneOfString(*in.ViolationAction.Value, "FLAG_ONLY", "AUTO_SUBMIT") {
			return problem.New(problem.CodeValidationFailed, "violation_action must be FLAG_ONLY or AUTO_SUBMIT")
		}
	}
	_, _, _, _, _, threshold, action := applyPhase2(current, in)
	if action == "AUTO_SUBMIT" && threshold == nil {
		return problem.New(problem.CodeValidationFailed, "AUTO_SUBMIT requires a violation_threshold")
	}
	return nil
}

func applyPhase2(current Group, in UpdateInput) (*int, *int16, string, *time.Time, string, *int16, string) {
	duration := current.DurationMinutes
	pass := current.PassThresholdPercent
	visibility := current.ScoreVisibility
	latest := current.LatestStartAt
	level := current.ProctoringLevel
	threshold := current.ViolationThreshold
	action := current.ViolationAction
	if in.DurationMinutes.Set {
		duration = in.DurationMinutes.Value
	}
	if in.PassThresholdPercent.Set {
		if in.PassThresholdPercent.Value != nil {
			v := int16(*in.PassThresholdPercent.Value)
			pass = &v
		} else {
			pass = nil
		}
	}
	if in.ScoreVisibility.Set {
		visibility = *in.ScoreVisibility.Value
	}
	if in.LatestStartAt.Set {
		latest = in.LatestStartAt.Value
	}
	if in.ProctoringLevel.Set {
		level = *in.ProctoringLevel.Value
	}
	if in.ViolationThreshold.Set {
		if in.ViolationThreshold.Value != nil {
			v := int16(*in.ViolationThreshold.Value)
			threshold = &v
		} else {
			threshold = nil
		}
	}
	if in.ViolationAction.Set {
		action = *in.ViolationAction.Value
	}
	return duration, pass, visibility, latest, level, threshold, action
}

func intPtrFrom16(v *int16) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

func eqIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func eqTimePtr(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func eqStringPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func oneOfString(value string, allowed ...string) bool {
	for _, a := range allowed {
		if value == a {
			return true
		}
	}
	return false
}

func codingPublishCheck(d questions.DTO) *problem.Error {
	if d.Type == questions.TypeCoding {
		if d.CodeLanguage == nil || !oneOfString(*d.CodeLanguage, questions.CodeLanguages...) {
			return problem.New(problem.CodeGroupPublishPrecondition, "coding question is missing a language").WithOffendingIDs(d.ID.String())
		}
		visible, hidden := 0, 0
		for _, tc := range d.TestCases {
			if tc.IsHidden {
				hidden++
			} else {
				visible++
			}
		}
		if len(d.TestCases) < 1 || len(d.TestCases) > 20 || visible == 0 || hidden == 0 {
			return problem.New(problem.CodeGroupPublishPrecondition, "coding question needs 1-20 test cases with at least one visible and one hidden").WithOffendingIDs(d.ID.String())
		}
	}
	if d.Type == questions.TypeWeightedChoice {
		has100 := false
		for _, o := range d.Options {
			if o.Weight != nil && *o.Weight == 100 {
				has100 = true
			}
		}
		if len(d.Options) < 2 || len(d.Options) > 6 || !has100 {
			return problem.New(problem.CodeGroupPublishPrecondition, "weighted choice question has invalid options").WithOffendingIDs(d.ID.String())
		}
	}
	return nil
}

// GetSections returns ordered sections with their question ids.
func (s *Service) GetSections(ctx context.Context, id uuid.UUID) ([]SectionDTO, *problem.Error) {
	if _, perr := s.Get(ctx, id); perr != nil {
		return nil, perr
	}
	rows, err := s.repo.ListSections(ctx, id)
	if err != nil {
		return nil, problem.AsError(err)
	}
	out := make([]SectionDTO, 0, len(rows))
	for _, sec := range rows {
		ids := sec.QuestionIDs
		if ids == nil {
			ids = []uuid.UUID{}
		}
		out = append(out, SectionDTO{
			ID: sec.ID, Position: sec.Position, Title: sec.Title,
			CategoryID: sec.CategoryID, CategoryCode: sec.CategoryCode,
			DurationMinutes: sec.DurationMinutes, IsShuffled: sec.IsShuffled, QuestionIDs: ids,
		})
	}
	return out, nil
}

// ReplaceSections replaces all sections in one transaction (DRAFT only).
func (s *Service) ReplaceSections(ctx context.Context, id uuid.UUID, version int, inputs []SectionInput, actor uuid.UUID, meta Meta) ([]SectionDTO, *problem.Error) {
	if len(inputs) < 1 || len(inputs) > 10 {
		return nil, problem.New(problem.CodeGroupSectionsInvalid, "a group needs between 1 and 10 sections")
	}
	for _, in := range inputs {
		if n := len([]rune(strings.TrimSpace(in.Title))); n < 1 || n > 100 {
			return nil, problem.New(problem.CodeGroupSectionsInvalid, "section titles must be between 1 and 100 characters")
		}
		if in.DurationMinutes != nil && (*in.DurationMinutes < 5 || *in.DurationMinutes > 600) {
			return nil, problem.New(problem.CodeGroupSectionsInvalid, "section duration must be between 5 and 600 minutes or null")
		}
		if len(in.QuestionIDs) == 0 {
			return nil, problem.New(problem.CodeGroupSectionsInvalid, "every section needs at least one question")
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return nil, perr
	}
	if current.Status != "DRAFT" {
		return nil, problem.New(problem.CodeGroupOperationNotAllowed, "sections can only be replaced in DRAFT")
	}
	if current.Version != version {
		return nil, problem.New(problem.CodeConcurrencyConflict, "Version conflict; please reload latest data")
	}
	allQuestions, err := s.repo.QuestionIDsInGroup(ctx, tx, id)
	if err != nil {
		return nil, problem.AsError(err)
	}
	seen := make(map[uuid.UUID]struct{}, len(allQuestions))
	for _, in := range inputs {
		if in.CategoryID != nil {
			var status string
			if err := tx.QueryRow(ctx, `SELECT status FROM categories WHERE id = $1`, *in.CategoryID).Scan(&status); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return nil, problem.New(problem.CodeNotFound, "category not found")
				}
				return nil, problem.AsError(err)
			}
			if status != "ACTIVE" {
				return nil, problem.New(problem.CodeCategoryInactive, "category is inactive")
			}
		}
		for _, qid := range in.QuestionIDs {
			if _, ok := allQuestions[qid]; !ok {
				return nil, problem.New(problem.CodeGroupSectionsInvalid, "every section question must belong to the group").WithOffendingIDs(qid.String())
			}
			if _, dup := seen[qid]; dup {
				return nil, problem.New(problem.CodeGroupSectionsInvalid, "a question must appear in exactly one section").WithOffendingIDs(qid.String())
			}
			seen[qid] = struct{}{}
		}
	}
	if len(seen) != len(allQuestions) {
		return nil, problem.New(problem.CodeGroupSectionsInvalid, "every group question must appear in exactly one section")
	}
	if _, err := s.repo.ReplaceSections(ctx, tx, id, actor, inputs); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, problem.New(problem.CodeGroupSectionsInvalid, "one or more sections were not found in this group")
		}
		return nil, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "GROUP_SECTIONS_UPDATED", EntityType: "assessment_groups", EntityID: id.String(),
		Changes:   map[string]any{"sections": len(inputs), "version": current.Version + 1},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return nil, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, problem.AsError(err)
	}
	return s.GetSections(ctx, id)
}
