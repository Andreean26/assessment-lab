package candidates

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/platform/pii"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/reqctx"
)

type Service struct {
	repo    *Repository
	pool    *pgxpool.Pool
	audit   *audit.Service
	history GroupHistoryPort
}

func NewService(repo *Repository, pool *pgxpool.Pool, auditSvc *audit.Service) *Service {
	return &Service{repo: repo, pool: pool, audit: auditSvc}
}

// SetGroupHistory is wired after the groups module is built.
func (s *Service) SetGroupHistory(h GroupHistoryPort) { s.history = h }

// DTO applies the role-based PII mask at the serialization boundary.
func ToDTO(c Candidate, canReadPII bool) DTO {
	d := DTO{
		ID: c.ID, FullName: c.FullName, Email: c.Email, Phone: c.Phone, Notes: c.Notes,
		Status: c.Status, Version: c.Version, AnonymizedAt: c.AnonymizedAt, PIIMasked: !canReadPII,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
	if !canReadPII {
		d.Email = pii.MaskEmail(c.Email)
		if c.Phone != nil {
			masked := pii.MaskPhone(*c.Phone)
			d.Phone = &masked
		}
		d.Notes = nil
	}
	return d
}

// CreateInput is a validated registration request.
type CreateInput struct {
	FullName string
	Email    string
	Phone    *string
	Notes    *string
}

func (s *Service) Create(ctx context.Context, in CreateInput, actor uuid.UUID, meta Meta) (Candidate, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Candidate{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	c, err := s.repo.Insert(ctx, tx, Candidate{
		FullName: in.FullName, Email: in.Email, Phone: in.Phone, Notes: in.Notes, CreatedBy: actor,
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return Candidate{}, problem.New(problem.CodeCandidateEmailExists, "Candidate with this email already exists")
		}
		return Candidate{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "CANDIDATE_CREATED", EntityType: "candidates", EntityID: c.ID.String(),
		Changes: maskedChanges(c), RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return Candidate{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Candidate{}, problem.AsError(err)
	}
	return c, nil
}

// UpdateInput carries only the fields present in PATCH.
type UpdateInput struct {
	Version  int
	FullName *string
	Email    *string
	Phone    *string
	Notes    *string
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, in UpdateInput, actor uuid.UUID, meta Meta) (Candidate, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Candidate{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return Candidate{}, perr
	}
	if current.AnonymizedAt != nil {
		return Candidate{}, problem.New(problem.CodeCandidateAnonymized, "Candidate is already anonymized")
	}
	if current.Version != in.Version {
		return Candidate{}, problem.New(problem.CodeConcurrencyConflict, "Version conflict; please reload latest data")
	}
	next := current
	if in.FullName != nil {
		next.FullName = *in.FullName
	}
	if in.Email != nil {
		next.Email = *in.Email
	}
	if in.Phone != nil {
		next.Phone = in.Phone
	}
	if in.Notes != nil {
		next.Notes = in.Notes
	}
	updated, err := s.repo.Update(ctx, tx, next, actor)
	if err != nil {
		if IsUniqueViolation(err) {
			return Candidate{}, problem.New(problem.CodeCandidateEmailExists, "Candidate with this email already exists")
		}
		return Candidate{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "CANDIDATE_UPDATED", EntityType: "candidates", EntityID: id.String(),
		Changes: maskedChanges(updated), RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return Candidate{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Candidate{}, problem.AsError(err)
	}
	return updated, nil
}

// SetStatus deactivates or reactivates a candidate without touching memberships.
func (s *Service) SetStatus(ctx context.Context, id uuid.UUID, status string, actor uuid.UUID, meta Meta) (Candidate, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Candidate{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return Candidate{}, perr
	}
	if current.AnonymizedAt != nil {
		return Candidate{}, problem.New(problem.CodeCandidateAnonymized, "Candidate is already anonymized")
	}
	updated, err := s.repo.SetStatus(ctx, tx, id, status, actor)
	if err != nil {
		return Candidate{}, problem.AsError(err)
	}
	action := "CANDIDATE_DEACTIVATED"
	if status == "ACTIVE" {
		action = "CANDIDATE_ACTIVATED"
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: action, EntityType: "candidates", EntityID: id.String(),
		Changes:   map[string]any{"status": status, "version": updated.Version},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return Candidate{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Candidate{}, problem.AsError(err)
	}
	return updated, nil
}

// Anonymize irreversibly scrubs PII and keeps the row and memberships.
func (s *Service) Anonymize(ctx context.Context, id, actor uuid.UUID, meta Meta) (Candidate, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Candidate{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, perr := s.locked(ctx, tx, id)
	if perr != nil {
		return Candidate{}, perr
	}
	if current.AnonymizedAt != nil {
		return Candidate{}, problem.New(problem.CodeCandidateAnonymized, "Candidate is already anonymized")
	}
	updated, err := s.repo.Anonymize(ctx, tx, id, actor)
	if err != nil {
		return Candidate{}, problem.AsError(err)
	}
	if err := scrubCandidateContent(ctx, tx, id); err != nil {
		return Candidate{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "CANDIDATE_ANONYMIZED", EntityType: "candidates", EntityID: id.String(),
		Changes:   map[string]any{"status": updated.Status, "anonymized_at": updated.AnonymizedAt, "version": updated.Version},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return Candidate{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Candidate{}, problem.AsError(err)
	}
	return updated, nil
}

// Get returns a candidate with group history.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Candidate, []GroupSummary, *problem.Error) {
	c, err := s.repo.Get(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Candidate{}, nil, problem.New(problem.CodeNotFound, "candidate not found")
	}
	if err != nil {
		return Candidate{}, nil, problem.AsError(err)
	}
	if s.history == nil {
		return c, []GroupSummary{}, nil
	}
	groups, err := s.history.CandidateGroups(ctx, id)
	if err != nil {
		return Candidate{}, nil, problem.AsError(err)
	}
	return c, groups, nil
}

// LockMembers locks the requested candidates for group bulk-add and reports
// which ids are missing or inactive/anonymized.
func (s *Service) LockMembers(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (found []Candidate, missing []uuid.UUID, inactive []uuid.UUID, err error) {
	rows, err := s.repo.LockForGroup(ctx, tx, ids)
	if err != nil {
		return nil, nil, nil, err
	}
	byID := make(map[uuid.UUID]Candidate, len(rows))
	for _, c := range rows {
		byID[c.ID] = c
	}
	for _, id := range ids {
		c, ok := byID[id]
		if !ok {
			missing = append(missing, id)
			continue
		}
		if c.Status != "ACTIVE" || c.AnonymizedAt != nil {
			inactive = append(inactive, id)
		}
	}
	return rows, missing, inactive, nil
}

// List returns a page of candidates.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Candidate, int64, error) {
	return s.repo.List(ctx, f)
}

// scrubCandidateContent erases written content while keeping scores and
// group memberships, per UU PDP. The answer immutability trigger explicitly
// allows clearing answer_text/source_code for anonymization.
func scrubCandidateContent(ctx context.Context, tx pgx.Tx, candidateID uuid.UUID) error {
	stmts := []string{
		`UPDATE exam_agreements SET ip_address = NULL, user_agent = NULL WHERE candidate_id = $1`,
		`UPDATE candidate_answers ca SET answer_text = NULL, source_code = NULL
		 FROM candidate_attempts a WHERE a.id = ca.attempt_id AND a.candidate_id = $1`,
		`UPDATE code_submissions cs SET source_code = '-- erased',
		 results = COALESCE((SELECT jsonb_agg(r || '{"stdout_preview": "", "stderr_preview": ""}'::jsonb)
		                     FROM jsonb_array_elements(cs.results) r), '[]'::jsonb)
		 FROM candidate_attempts a
		 WHERE a.id = cs.attempt_id AND a.candidate_id = $1 AND cs.status IN ('COMPLETED', 'ERROR')`,
		`UPDATE proctoring_events pe SET details = '{}'::jsonb
		 FROM candidate_attempts a WHERE a.id = pe.attempt_id AND a.candidate_id = $1`,
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(ctx, stmt, candidateID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) locked(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Candidate, *problem.Error) {
	c, err := s.repo.GetForUpdate(ctx, tx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Candidate{}, problem.New(problem.CodeNotFound, "candidate not found")
	}
	if err != nil {
		return Candidate{}, problem.AsError(err)
	}
	return c, nil
}

func maskedChanges(c Candidate) map[string]any {
	changes := map[string]any{
		"full_name": pii.MaskName(c.FullName),
		"email":     pii.MaskEmail(c.Email),
		"phone":     nil,
		"notes":     nil,
		"status":    c.Status,
		"version":   c.Version,
	}
	if c.Phone != nil {
		changes["phone"] = pii.MaskPhone(*c.Phone)
	}
	if c.Notes != nil {
		changes["notes"] = nil
		changes["notes_len"] = len(*c.Notes)
	}
	return changes
}

type Meta struct {
	RequestID string
	IP        string
	UserAgent string
}

func MetaFrom(ctx context.Context) Meta {
	return Meta{RequestID: reqctx.RequestID(ctx), IP: reqctx.ClientIP(ctx), UserAgent: reqctx.UserAgent(ctx)}
}
