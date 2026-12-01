package categories

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/reqctx"
)

var codePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,29}$`)

type Service struct {
	repo  *Repository
	pool  *pgxpool.Pool
	audit *audit.Service
}

func NewService(repo *Repository, pool *pgxpool.Pool, auditSvc *audit.Service) *Service {
	return &Service{repo: repo, pool: pool, audit: auditSvc}
}

func (s *Service) dto(c Category) DTO {
	return DTO{ID: c.ID, Code: c.Code, Name: c.Name, Status: c.Status, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

func (s *Service) List(ctx context.Context, status string) ([]DTO, *problem.Error) {
	rows, err := s.repo.List(ctx, status)
	if err != nil {
		return nil, problem.AsError(err)
	}
	out := make([]DTO, 0, len(rows))
	for _, c := range rows {
		out = append(out, s.dto(c))
	}
	return out, nil
}

// ValidateCode normalises and validates a category code.
func ValidateCode(raw string) (string, *problem.Error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if !codePattern.MatchString(code) {
		return code, problem.New(problem.CodeValidationFailed, "category code is invalid").WithErrors(
			problem.FieldError{Field: "code", Code: "INVALID_CODE", Message: "code must match ^[A-Z][A-Z0-9_]{1,29}$"})
	}
	return code, nil
}

func ValidateName(raw string) (string, *problem.Error) {
	name := strings.TrimSpace(raw)
	if n := len([]rune(name)); n < 2 || n > 100 {
		return name, problem.New(problem.CodeValidationFailed, "category name is invalid").WithErrors(
			problem.FieldError{Field: "name", Code: "INVALID_LENGTH", Message: "name must be between 2 and 100 characters"})
	}
	return name, nil
}

func (s *Service) Create(ctx context.Context, rawCode, rawName string, actor uuid.UUID, meta Meta) (DTO, *problem.Error) {
	code, perr := ValidateCode(rawCode)
	if perr != nil {
		return DTO{}, perr
	}
	name, perr := ValidateName(rawName)
	if perr != nil {
		return DTO{}, perr
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	c, err := s.repo.Insert(ctx, tx, code, name, actor)
	if err != nil {
		if isDuplicate(err) {
			return DTO{}, problem.New(problem.CodeCategoryCodeAlreadyExists, "category code already exists")
		}
		return DTO{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "CATEGORY_CREATED", EntityType: "categories", EntityID: c.ID.String(),
		Changes:   map[string]any{"code": code, "name": name},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.dto(c), nil
}

type UpdateInput struct {
	Name   *string
	Status *string
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, in UpdateInput, actor uuid.UUID, meta Meta) (DTO, *problem.Error) {
	if in.Name == nil && in.Status == nil {
		return DTO{}, problem.New(problem.CodeValidationFailed, "at least one field must be provided")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	current, err := s.repo.GetForUpdate(ctx, tx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return DTO{}, problem.New(problem.CodeNotFound, "category not found")
	}
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	name := current.Name
	var perr *problem.Error
	if in.Name != nil {
		name, perr = ValidateName(*in.Name)
		if perr != nil {
			return DTO{}, perr
		}
	}
	status := current.Status
	if in.Status != nil {
		if *in.Status != "ACTIVE" && *in.Status != "INACTIVE" {
			return DTO{}, problem.New(problem.CodeValidationFailed, "status must be ACTIVE or INACTIVE").WithErrors(
				problem.FieldError{Field: "status", Code: "INVALID_VALUE", Message: "status must be ACTIVE or INACTIVE"})
		}
		status = *in.Status
	}
	c, err := s.repo.Update(ctx, tx, id, name, status, actor)
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	changes := map[string]any{"name": name, "status": status}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "CATEGORY_UPDATED", EntityType: "categories", EntityID: id.String(),
		Changes: changes, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return DTO{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.dto(c), nil
}

func isDuplicate(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "uq_categories_code"
}

type Meta struct {
	RequestID string
	IP        string
	UserAgent string
}

func MetaFrom(ctx context.Context) Meta {
	return Meta{RequestID: reqctx.RequestID(ctx), IP: reqctx.ClientIP(ctx), UserAgent: reqctx.UserAgent(ctx)}
}
