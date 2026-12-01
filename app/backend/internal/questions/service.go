package questions

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/reqctx"
)

type Service struct {
	repo  *Repository
	pool  *pgxpool.Pool
	audit *audit.Service
	media MediaPort
}

func NewService(repo *Repository, pool *pgxpool.Pool, auditSvc *audit.Service) *Service {
	return &Service{repo: repo, pool: pool, audit: auditSvc}
}

// SetMedia is wired after the media module is constructed.
func (s *Service) SetMedia(m MediaPort) { s.media = m }

// ValidateOptions enforces BR-11, BR-12, WEIGHTED_CHOICE, and CODING rules.
func ValidateOptions(qType string, opts []OptionInput) *problem.Error {
	switch qType {
	case TypeEssay:
		if len(opts) > 0 {
			return problem.New(problem.CodeQuestionEssayOptions, "Essay questions must not have options")
		}
		return nil
	case TypeCoding:
		if len(opts) > 0 {
			return problem.New(problem.CodeQuestionInvalidOptions, "Coding questions must not have options")
		}
		return nil
	case TypeMultipleChoice, TypeWeightedChoice:
		if len(opts) < 2 || len(opts) > 6 {
			return problem.New(problem.CodeQuestionInvalidOptions, "choice questions must have between 2 and 6 options")
		}
		positions := make(map[int]struct{}, len(opts))
		correct := 0
		weight100 := false
		for _, o := range opts {
			if o.Position < 1 || o.Position > 6 {
				return problem.New(problem.CodeQuestionInvalidOptions, "option positions must be between 1 and 6")
			}
			if _, dup := positions[o.Position]; dup {
				return problem.New(problem.CodeQuestionInvalidOptions, "option positions must be unique")
			}
			positions[o.Position] = struct{}{}
			if o.IsCorrect {
				correct++
			}
			if qType == TypeWeightedChoice {
				if o.Weight == nil || *o.Weight < 0 || *o.Weight > 100 {
					return problem.New(problem.CodeQuestionWeightsInvalid, "weighted options need a weight between 0 and 100")
				}
				if *o.Weight == 100 {
					weight100 = true
				}
			} else if o.Weight != nil {
				return problem.New(problem.CodeQuestionWeightsInvalid, "weights are only allowed for weighted choice questions")
			}
		}
		if qType == TypeMultipleChoice {
			if correct != 1 {
				return problem.New(problem.CodeQuestionCorrectAnswer, "Multiple choice questions must have exactly one correct option")
			}
			return nil
		}
		if correct != 0 {
			return problem.New(problem.CodeQuestionWeightsInvalid, "weighted choice options must not be marked correct")
		}
		if !weight100 {
			return problem.New(problem.CodeQuestionWeightsInvalid, "at least one weighted option must have weight 100")
		}
		return nil
	default:
		return problem.New(problem.CodeValidationFailed, "type must be MULTIPLE_CHOICE, ESSAY, WEIGHTED_CHOICE, or CODING")
	}
}

// ValidateQuestion enforces the type-specific language/starter-code rules.
func ValidateQuestion(qType string, codeLanguage, starterCode *string, opts []OptionInput) *problem.Error {
	if perr := ValidateOptions(qType, opts); perr != nil {
		return perr
	}
	if qType == TypeCoding {
		if codeLanguage == nil || !oneOf(*codeLanguage, CodeLanguages) {
			return problem.New(problem.CodeQuestionCodeLanguageRequired, "coding questions require a supported code language").WithErrors(
				problem.FieldError{Field: "code_language", Code: "INVALID_VALUE", Message: "code_language must be PYTHON, JAVASCRIPT, GO, or JAVA"})
		}
		if starterCode != nil && len(*starterCode) > 65536 {
			return problem.New(problem.CodeValidationFailed, "starter_code must be at most 64 KiB").WithErrors(
				problem.FieldError{Field: "starter_code", Code: "INVALID_LENGTH", Message: "starter_code must be at most 65536 bytes"})
		}
		return nil
	}
	if codeLanguage != nil || starterCode != nil {
		return problem.New(problem.CodeQuestionCodeLanguageRequired, "code_language/starter_code are only allowed for CODING questions")
	}
	return nil
}

func oneOf(value string, allowed []string) bool {
	for _, a := range allowed {
		if value == a {
			return true
		}
	}
	return false
}

func (s *Service) Create(ctx context.Context, in CreateInput, actor uuid.UUID, meta Meta) (DTO, *problem.Error) {
	if perr := ValidateQuestion(in.Type, in.CodeLanguage, in.StarterCode, in.Options); perr != nil {
		return DTO{}, perr
	}
	if len(in.AttachmentMediaIDs) > 3 {
		return DTO{}, problem.New(problem.CodeMediaLimitExceeded, "at most 3 attachments are allowed")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if perr := s.checkMedia(ctx, in.AttachmentMediaIDs); perr != nil {
		return DTO{}, perr
	}
	q, err := s.repo.Insert(ctx, tx, Question{
		Type: in.Type, Body: in.Body, Difficulty: in.Difficulty, Tags: in.Tags,
		AnswerGuideline: in.AnswerGuideline, CodeLanguage: in.CodeLanguage, StarterCode: in.StarterCode, CreatedBy: actor,
	})
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := s.replaceOptions(ctx, tx, q.ID, in.Options); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := s.repo.InsertAttachments(ctx, tx, q.ID, in.AttachmentMediaIDs); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if perr := s.markAttached(ctx, tx, in.AttachmentMediaIDs); perr != nil {
		return DTO{}, perr
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "QUESTION_CREATED", EntityType: "questions", EntityID: q.ID.String(),
		Changes: questionChanges(q, in.Options), RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.Get(ctx, q.ID, true)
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
	if in.Type != current.Type {
		return DTO{}, problem.New(problem.CodeQuestionTypeImmutable, "question type cannot be changed")
	}
	if current.Version != in.Version {
		return DTO{}, problem.New(problem.CodeConcurrencyConflict, "Version conflict; please reload latest data")
	}
	if perr := ValidateQuestion(in.Type, in.CodeLanguage, in.StarterCode, in.Options); perr != nil {
		return DTO{}, perr
	}
	if len(in.AttachmentMediaIDs) > 3 {
		return DTO{}, problem.New(problem.CodeMediaLimitExceeded, "at most 3 attachments are allowed")
	}
	if perr := s.checkMedia(ctx, in.AttachmentMediaIDs); perr != nil {
		return DTO{}, perr
	}
	q, err := s.repo.Update(ctx, tx, Question{
		ID: id, Version: current.Version, Type: in.Type, Body: in.Body, Difficulty: in.Difficulty,
		Tags: in.Tags, AnswerGuideline: in.AnswerGuideline, CodeLanguage: in.CodeLanguage, StarterCode: in.StarterCode,
	}, actor)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := s.replaceOptions(ctx, tx, id, in.Options); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := s.repo.DeleteAttachments(ctx, tx, id); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := s.repo.InsertAttachments(ctx, tx, id, in.AttachmentMediaIDs); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if perr := s.markAttached(ctx, tx, in.AttachmentMediaIDs); perr != nil {
		return DTO{}, perr
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "QUESTION_UPDATED", EntityType: "questions", EntityID: id.String(),
		Changes: questionChanges(q, in.Options), RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.Get(ctx, id, true)
}

func (s *Service) SetStatus(ctx context.Context, id uuid.UUID, status string, actor uuid.UUID, meta Meta) (DTO, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, perr := s.locked(ctx, tx, id); perr != nil {
		return DTO{}, perr
	}
	q, err := s.repo.SetStatus(ctx, tx, id, status, actor)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	action := "QUESTION_DEACTIVATED"
	if status == "ACTIVE" {
		action = "QUESTION_ACTIVATED"
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: action, EntityType: "questions", EntityID: id.String(),
		Changes:   map[string]any{"status": status, "version": q.Version},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.Get(ctx, id, true)
}

func (s *Service) SoftDelete(ctx context.Context, id, actor uuid.UUID, meta Meta) *problem.Error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, perr := s.locked(ctx, tx, id); perr != nil {
		return perr
	}
	if err := s.repo.SoftDelete(ctx, tx, id, actor); errors.Is(err, pgx.ErrNoRows) {
		return problem.New(problem.CodeNotFound, "question not found")
	} else if err != nil {
		return problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "QUESTION_DELETED", EntityType: "questions", EntityID: id.String(),
		Changes: map[string]any{"deleted": true}, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return problem.AsError(err)
	}
	return problem.AsError(tx.Commit(ctx))
}

// Get returns one question. canReadAnswerKey controls field-level masking.
func (s *Service) Get(ctx context.Context, id uuid.UUID, canReadAnswerKey bool) (DTO, *problem.Error) {
	q, err := s.repo.Get(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && q.DeletedAt != nil) {
		return DTO{}, problem.New(problem.CodeNotFound, "question not found")
	}
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	used, err := s.repo.UsageCount(ctx, id)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	opts, err := s.repo.LoadOptions(ctx, []uuid.UUID{id})
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	atts, err := s.repo.LoadAttachments(ctx, []uuid.UUID{id})
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	cases, err := s.repo.LoadTestCasesFor(ctx, id)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.dto(ctx, q, opts[id], atts[id], cases, used, canReadAnswerKey), nil
}

// List returns a page of active (non-deleted) questions.
func (s *Service) List(ctx context.Context, f ListFilter, canReadAnswerKey bool) ([]DTO, int64, error) {
	rows, total, err := s.repo.List(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	opts, err := s.repo.LoadOptions(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	atts, err := s.repo.LoadAttachments(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	cases, err := s.repo.LoadTestCases(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	out := make([]DTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.dto(ctx, r.Question, opts[r.ID], atts[r.ID], cases[r.ID], r.UsedInGroups, canReadAnswerKey))
	}
	return out, total, nil
}

// LoadForGroup returns live data for the given question ids.
func (s *Service) LoadForGroup(ctx context.Context, ids []uuid.UUID, canReadAnswerKey bool) (map[uuid.UUID]DTO, error) {
	out := make(map[uuid.UUID]DTO, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	opts, err := s.repo.LoadOptions(ctx, ids)
	if err != nil {
		return nil, err
	}
	atts, err := s.repo.LoadAttachments(ctx, ids)
	if err != nil {
		return nil, err
	}
	cases, err := s.repo.LoadTestCases(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		q, err := s.repo.Get(ctx, id)
		if err != nil {
			continue
		}
		out[id] = s.dto(ctx, q, opts[id], atts[id], cases[id], 0, canReadAnswerKey)
	}
	return out, nil
}

// LockForGroup validates and locks questions for a bulk add inside the group
// transaction.
func (s *Service) LockForGroup(ctx context.Context, tx pgx.Tx, ids []uuid.UUID, canReadAnswerKey bool) (map[uuid.UUID]DTO, *problem.Error) {
	rows, err := s.repo.LockForGroup(ctx, tx, ids)
	if err != nil {
		return nil, problem.AsError(err)
	}
	found := make(map[uuid.UUID]Question, len(rows))
	for _, q := range rows {
		found[q.ID] = q
	}
	var missing, inactive []string
	for _, id := range ids {
		q, ok := found[id]
		if !ok {
			missing = append(missing, id.String())
			continue
		}
		if q.Status != "ACTIVE" || q.DeletedAt != nil {
			inactive = append(inactive, id.String())
		}
	}
	if len(missing) > 0 {
		return nil, problem.New(problem.CodeNotFound, "one or more questions were not found").WithOffendingIDs(missing...)
	}
	if len(inactive) > 0 {
		return nil, problem.New(problem.CodeGroupMemberInactive, "one or more questions are inactive or deleted").WithOffendingIDs(inactive...)
	}
	opts, err := s.repo.LoadOptions(ctx, ids)
	if err != nil {
		return nil, problem.AsError(err)
	}
	atts, err := s.repo.LoadAttachments(ctx, ids)
	if err != nil {
		return nil, problem.AsError(err)
	}
	cases, err := s.repo.LoadTestCases(ctx, ids)
	if err != nil {
		return nil, problem.AsError(err)
	}
	out := make(map[uuid.UUID]DTO, len(rows))
	for _, q := range rows {
		out[q.ID] = s.dto(ctx, q, opts[q.ID], atts[q.ID], cases[q.ID], 0, canReadAnswerKey)
	}
	return out, nil
}

// PresignAttachmentWithExpiry returns a presigned URL and its expiry for
// snapshot attachments.
func (s *Service) PresignAttachmentWithExpiry(ctx context.Context, mediaID uuid.UUID) (string, time.Time, error) {
	if s.media == nil {
		return "", time.Time{}, errors.New("media module is disabled")
	}
	return s.media.Presign(ctx, mediaID)
}

// PresignAttachment delegates to the media module for snapshot rows.
func (s *Service) PresignAttachment(ctx context.Context, mediaID uuid.UUID) (string, error) {
	if s.media == nil {
		return "", nil
	}
	url, _, err := s.media.Presign(ctx, mediaID)
	return url, err
}

// ValidateTestCases enforces the 1..20 / visible+hidden / 64 KiB rules.
func ValidateTestCases(cases []TestCaseInput) *problem.Error {
	if len(cases) < 1 || len(cases) > 20 {
		return problem.New(problem.CodeQuestionTestCasesInvalid, "a coding question needs between 1 and 20 test cases")
	}
	positions := make(map[int]struct{}, len(cases))
	visible, hidden := 0, 0
	for _, tc := range cases {
		if tc.Position < 1 || tc.Position > 20 {
			return problem.New(problem.CodeQuestionTestCasesInvalid, "test case positions must be between 1 and 20")
		}
		if _, dup := positions[tc.Position]; dup {
			return problem.New(problem.CodeQuestionTestCasesInvalid, "test case positions must be unique")
		}
		positions[tc.Position] = struct{}{}
		if len(tc.Input) > 65536 || len(tc.ExpectedOutput) > 65536 {
			return problem.New(problem.CodeQuestionTestCasesInvalid, "test case input and output must be at most 64 KiB")
		}
		if tc.IsHidden {
			hidden++
		} else {
			visible++
		}
	}
	if visible == 0 || hidden == 0 {
		return problem.New(problem.CodeQuestionTestCasesInvalid, "a coding question needs at least one visible and one hidden test case")
	}
	return nil
}

// GetTestCases returns the frozen test-case list for one question. Non-coding
// questions return an empty list, per the contract.
func (s *Service) GetTestCases(ctx context.Context, id uuid.UUID) (QuestionTestCases, *problem.Error) {
	q, err := s.repo.Get(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && q.DeletedAt != nil) {
		return QuestionTestCases{}, problem.New(problem.CodeNotFound, "question not found")
	}
	if err != nil {
		return QuestionTestCases{}, problem.AsError(err)
	}
	out := QuestionTestCases{Version: q.Version, TestCases: []TestCaseDTO{}}
	if q.Type != TypeCoding {
		return out, nil
	}
	cases, err := s.repo.LoadTestCasesFor(ctx, id)
	if err != nil {
		return QuestionTestCases{}, problem.AsError(err)
	}
	for _, tc := range cases {
		out.TestCases = append(out.TestCases, TestCaseDTO{Position: tc.Position, Input: tc.Input, ExpectedOutput: tc.ExpectedOutput, IsHidden: tc.IsHidden})
	}
	return out, nil
}

// ReplaceTestCases replaces every test case of a CODING question with
// optimistic locking on questions.version.
func (s *Service) ReplaceTestCases(ctx context.Context, id uuid.UUID, version int, cases []TestCaseInput, actor uuid.UUID, meta Meta) (QuestionTestCases, *problem.Error) {
	if version < 1 {
		return QuestionTestCases{}, problem.New(problem.CodeValidationFailed, "version must be at least 1")
	}
	if perr := ValidateTestCases(cases); perr != nil {
		return QuestionTestCases{}, perr
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return QuestionTestCases{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return QuestionTestCases{}, perr
	}
	if current.Version != version {
		return QuestionTestCases{}, problem.New(problem.CodeConcurrencyConflict, "Version conflict; please reload latest data")
	}
	if current.Type != TypeCoding {
		return QuestionTestCases{}, problem.New(problem.CodeQuestionTestCasesInvalid, "test cases are only allowed for CODING questions")
	}
	if err := s.repo.DeleteTestCases(ctx, tx, id); err != nil {
		return QuestionTestCases{}, problem.AsError(err)
	}
	if err := s.repo.InsertTestCases(ctx, tx, id, cases); err != nil {
		return QuestionTestCases{}, problem.AsError(err)
	}
	newVersion, err := s.repo.BumpVersion(ctx, tx, id, actor)
	if err != nil {
		return QuestionTestCases{}, problem.AsError(err)
	}
	changes := map[string]any{"test_cases": len(cases), "version": newVersion}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "QUESTION_TEST_CASES_UPDATED", EntityType: "questions", EntityID: id.String(),
		Changes: changes, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return QuestionTestCases{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return QuestionTestCases{}, problem.AsError(err)
	}
	out := QuestionTestCases{Version: newVersion, TestCases: make([]TestCaseDTO, 0, len(cases))}
	for _, tc := range cases {
		out.TestCases = append(out.TestCases, TestCaseDTO{Position: tc.Position, Input: tc.Input, ExpectedOutput: tc.ExpectedOutput, IsHidden: tc.IsHidden})
	}
	return out, nil
}

func (s *Service) dto(ctx context.Context, q Question, opts []Option, atts []Attachment, cases []TestCase, used int, canReadAnswerKey bool) DTO {
	d := DTO{
		ID: q.ID, Type: q.Type, Body: q.Body, Difficulty: q.Difficulty, Tags: q.Tags,
		Status: q.Status, Version: q.Version, UsedInGroupsCount: used,
		CodeLanguage: q.CodeLanguage, StarterCode: q.StarterCode,
		CreatedAt: q.CreatedAt, UpdatedAt: q.UpdatedAt, DeletedAt: q.DeletedAt,
		Options: make([]OptionDTO, 0, len(opts)), Attachments: make([]AttachmentDTO, 0, len(atts)),
	}
	if canReadAnswerKey {
		d.AnswerGuideline = q.AnswerGuideline
	}
	for _, o := range opts {
		od := OptionDTO{ID: o.ID, Position: o.Position, Body: o.Body}
		if canReadAnswerKey {
			correct := o.IsCorrect
			od.IsCorrect = &correct
			od.Weight = o.Weight
		}
		d.Options = append(d.Options, od)
	}
	if q.Type == TypeCoding && canReadAnswerKey {
		d.TestCases = make([]TestCaseDTO, 0, len(cases))
		for _, tc := range cases {
			d.TestCases = append(d.TestCases, TestCaseDTO{Position: tc.Position, Input: tc.Input, ExpectedOutput: tc.ExpectedOutput, IsHidden: tc.IsHidden})
		}
	}
	for _, a := range atts {
		ad := AttachmentDTO{MediaID: a.MediaID, Position: a.Position}
		if s.media != nil {
			if contentType, size, filename, _, err := s.media.Get(ctx, a.MediaID); err == nil {
				ad.ContentType = contentType
				ad.SizeBytes = size
				ad.OriginalFilename = filename
			}
			if url, expires, err := s.media.Presign(ctx, a.MediaID); err == nil {
				ad.URL = url
				ad.ExpiresAt = expires
			}
		}
		d.Attachments = append(d.Attachments, ad)
	}
	return d
}

func (s *Service) locked(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Question, *problem.Error) {
	q, err := s.repo.GetForUpdate(ctx, tx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Question{}, problem.New(problem.CodeNotFound, "question not found")
	}
	if err != nil {
		return Question{}, problem.AsError(err)
	}
	if q.DeletedAt != nil {
		return Question{}, problem.New(problem.CodeNotFound, "question not found")
	}
	return q, nil
}

func (s *Service) replaceOptions(ctx context.Context, tx pgx.Tx, questionID uuid.UUID, opts []OptionInput) error {
	if err := s.repo.DeleteOptions(ctx, tx, questionID); err != nil {
		return err
	}
	rows := make([]Option, 0, len(opts))
	for _, o := range opts {
		rows = append(rows, Option{QuestionID: questionID, Position: o.Position, Body: o.Body, IsCorrect: o.IsCorrect, Weight: o.Weight})
	}
	return s.repo.InsertOptions(ctx, tx, questionID, rows)
}

func (s *Service) checkMedia(ctx context.Context, ids []uuid.UUID) *problem.Error {
	if s.media == nil {
		if len(ids) > 0 {
			return problem.New(problem.CodeValidationFailed, "media module is not configured").WithErrors(
				problem.FieldError{Field: "attachment_media_ids", Code: "MEDIA_UNAVAILABLE", Message: "attachments are unavailable"})
		}
		return nil
	}
	for _, id := range ids {
		_, _, _, status, err := s.media.Get(ctx, id)
		if err != nil {
			return problem.New(problem.CodeValidationFailed, "attachment media was not found").WithErrors(
				problem.FieldError{Field: "attachment_media_ids", Code: "NOT_FOUND", Message: id.String() + " was not found"})
		}
		if status != "PENDING" && status != "ATTACHED" {
			return problem.New(problem.CodeValidationFailed, "attachment media is not attachable")
		}
	}
	return nil
}

func (s *Service) markAttached(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) *problem.Error {
	if len(ids) == 0 {
		return nil
	}
	if s.media == nil {
		return problem.New(problem.CodeValidationFailed, "media module is not configured")
	}
	if err := s.media.MarkAttached(ctx, tx, ids); err != nil {
		return problem.AsError(err)
	}
	return nil
}

func questionChanges(q Question, opts []OptionInput) map[string]any {
	changes := map[string]any{
		"type": q.Type, "difficulty": q.Difficulty, "status": q.Status,
		"tags": q.Tags, "version": q.Version,
	}
	for _, o := range opts {
		if o.IsCorrect {
			changes["correct_position"] = o.Position
			changes["answer_key"] = "Opsi " + itoa(o.Position) + ": " + o.Body
			break
		}
	}
	if q.AnswerGuideline != nil {
		changes["answer_guideline"] = *q.AnswerGuideline
	}
	return changes
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func actorFrom(ctx context.Context) (uuid.UUID, bool) {
	p, ok := reqctx.PrincipalFrom(ctx)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(p.UserID)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

type Meta struct {
	RequestID string
	IP        string
	UserAgent string
}

func MetaFrom(ctx context.Context) Meta {
	return Meta{RequestID: reqctx.RequestID(ctx), IP: reqctx.ClientIP(ctx), UserAgent: reqctx.UserAgent(ctx)}
}
