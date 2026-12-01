package divisions

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/platform/problem"
)

type Service struct {
	repo  *Repository
	pool  *pgxpool.Pool
	audit *audit.Service
}

func NewService(repo *Repository, pool *pgxpool.Pool, auditSvc *audit.Service) *Service {
	return &Service{repo: repo, pool: pool, audit: auditSvc}
}

// Create adds an ACTIVE division; the code is unique.
func (s *Service) Create(ctx context.Context, code, name string, actor uuid.UUID, meta Meta) (Division, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Division{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	d, err := s.repo.Insert(ctx, tx, code, name, actor)
	if err != nil {
		if isUnique(err, "uq_divisions_code") {
			return Division{}, problem.New(problem.CodeDivisionCodeAlreadyExists, "Division code already exists")
		}
		return Division{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "DIVISION_CREATED", EntityType: "divisions", EntityID: d.ID.String(),
		Changes:   map[string]any{"code": d.Code, "name": d.Name, "status": d.Status},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return Division{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Division{}, problem.AsError(err)
	}
	return d, nil
}

// Update changes the display name and/or status.
func (s *Service) Update(ctx context.Context, id uuid.UUID, name, status *string, actor uuid.UUID, meta Meta) (Division, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Division{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, err := s.repo.GetForUpdate(ctx, tx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Division{}, problem.New(problem.CodeNotFound, "division not found")
	}
	if err != nil {
		return Division{}, problem.AsError(err)
	}
	newName, newStatus := current.Name, current.Status
	if name != nil {
		newName = *name
	}
	if status != nil {
		newStatus = *status
	}
	updated, err := s.repo.Update(ctx, tx, id, newName, newStatus, actor)
	if err != nil {
		return Division{}, problem.AsError(err)
	}
	changes := map[string]any{}
	if name != nil && *name != current.Name {
		changes["name"] = *name
	}
	if status != nil && *status != current.Status {
		changes["status"] = *status
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "DIVISION_UPDATED", EntityType: "divisions", EntityID: id.String(),
		Changes: changes, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return Division{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Division{}, problem.AsError(err)
	}
	return updated, nil
}

func (s *Service) List(ctx context.Context, status string) ([]Division, error) {
	return s.repo.List(ctx, status)
}

// Status returns a division's status for group validation.
func (s *Service) Status(ctx context.Context, id uuid.UUID) (string, *problem.Error) {
	d, err := s.repo.Get(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", problem.New(problem.CodeNotFound, "division not found")
	}
	if err != nil {
		return "", problem.AsError(err)
	}
	return d.Status, nil
}

// Exists reports whether the division exists, returning its status.
func (s *Service) Exists(ctx context.Context, id uuid.UUID) (bool, string, error) {
	d, err := s.repo.Get(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	return true, d.Status, nil
}
