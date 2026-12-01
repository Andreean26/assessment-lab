package users

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/platform/ids"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/rbac"
	"assessmentlab/internal/platform/reqctx"
)

// SessionRevoker is implemented by the auth module. The port keeps the
// dependency direction users -> auth out of the package graph.
type SessionRevoker interface {
	RevokeAllForUser(ctx context.Context, tx pgx.Tx, userID uuid.UUID, reason string) error
}

// CacheInvalidator lets the service drop the 30s status cache after a change.
type CacheInvalidator interface{ Invalidate(userID string) }

// Service implements user management and the login whitelist lookup.
type Service struct {
	repo    *Repository
	pool    TxBeginner
	audit   *audit.Service
	revoker SessionRevoker
	cache   CacheInvalidator
	now     func() time.Time
}

// TxBeginner is the subset of pgxpool.Pool the service needs.
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func NewService(repo *Repository, pool TxBeginner, auditSvc *audit.Service) *Service {
	return &Service{repo: repo, pool: pool, audit: auditSvc, now: func() time.Time { return time.Now().UTC() }}
}

// SetSessionRevoker is wired after auth is constructed.
func (s *Service) SetSessionRevoker(r SessionRevoker) { s.revoker = r }

// SetCacheInvalidator is wired after auth is constructed.
func (s *Service) SetCacheInvalidator(c CacheInvalidator) { s.cache = c }

// BootstrapSuperAdmin is idempotent and only runs when no SUPER_ADMIN exists.
func (s *Service) BootstrapSuperAdmin(ctx context.Context, email string) error {
	if email == "" {
		return nil
	}
	exists, err := s.repo.HasAnySuperAdmin(ctx)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	return s.repo.Bootstrap(ctx, email)
}

// LoginUser is the whitelist lookup invoked inside the auth callback
// transaction. It locks the row and binds google_sub on first login.
func (s *Service) LoginUser(ctx context.Context, tx pgx.Tx, googleSub, email string, avatar *string) (LoginUser, *problem.Error) {
	u, err := s.repo.GetByGoogleSubForUpdate(ctx, tx, googleSub)
	switch {
	case err == nil:
		if u.Status == "DISABLED" {
			return LoginUser{}, problem.New(problem.CodeUserDisabled, "user is disabled")
		}
		if err := s.repo.TouchLogin(ctx, tx, u.ID); err != nil {
			return LoginUser{}, problem.AsError(err)
		}
		return LoginUser{User: u}, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return LoginUser{}, problem.AsError(err)
	}

	u, err = s.repo.GetByEmailForUpdate(ctx, tx, email)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return LoginUser{}, problem.New(problem.CodeNotWhitelisted, "account is not whitelisted")
	case err != nil:
		return LoginUser{}, problem.AsError(err)
	}
	if u.Status == "DISABLED" {
		return LoginUser{}, problem.New(problem.CodeUserDisabled, "user is disabled")
	}
	if u.GoogleSub != nil {
		if *u.GoogleSub != googleSub {
			return LoginUser{}, problem.New(problem.CodeNotWhitelisted, "account is bound to a different Google identity")
		}
		if err := s.repo.TouchLogin(ctx, tx, u.ID); err != nil {
			return LoginUser{}, problem.AsError(err)
		}
		return LoginUser{User: u}, nil
	}
	if u.Status != "INVITED" {
		return LoginUser{}, problem.New(problem.CodeNotWhitelisted, "account is not eligible for first login")
	}
	if err := s.repo.BindFirstLogin(ctx, tx, u.ID, googleSub, avatar); err != nil {
		return LoginUser{}, problem.AsError(err)
	}
	u.GoogleSub = &googleSub
	u.Status = "ACTIVE"
	now := s.now()
	u.LastLoginAt = &now
	if avatar != nil {
		u.AvatarURL = avatar
	}
	return LoginUser{User: u, FirstLogin: true}, nil
}

// CreateInput is a validated invitation.
type CreateInput struct {
	Email    string
	FullName string
	Role     string
}

// Invite creates an INVITED user and audits USER_INVITED.
func (s *Service) Invite(ctx context.Context, in CreateInput, actor uuid.UUID, meta Meta) (User, *problem.Error) {
	var created User
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	created, err = s.repo.Insert(ctx, tx, User{Email: in.Email, FullName: in.FullName, Role: in.Role, InvitedBy: &actor})
	if err != nil {
		if IsUniqueViolation(err, "uq_users_email") {
			return User{}, problem.New(problem.CodeUserAlreadyExists, "User with this email already exists")
		}
		return User{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "USER_INVITED", EntityType: "users", EntityID: created.ID.String(),
		Changes:   map[string]any{"email": created.Email, "full_name": created.FullName, "role": created.Role},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return User{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, problem.AsError(err)
	}
	return created, nil
}

// UpdateInput carries only the fields present in PATCH /users/{id}.
type UpdateInput struct {
	FullName *string
	Role     *string
	Status   *string
}

// Update applies role/name/status changes and revokes sessions on DISABLE.
func (s *Service) Update(ctx context.Context, target uuid.UUID, in UpdateInput, actor uuid.UUID, meta Meta) (User, *problem.Error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, err := s.repo.GetByIDForUpdate(ctx, tx, target)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, problem.New(problem.CodeNotFound, "user not found")
	}
	if err != nil {
		return User{}, problem.AsError(err)
	}

	newName := current.FullName
	if in.FullName != nil {
		newName = *in.FullName
	}
	newRole := current.Role
	if in.Role != nil {
		newRole = *in.Role
	}
	newStatus := current.Status
	if in.Status != nil {
		newStatus = *in.Status
	}
	if !rbac.ValidRole(newRole) {
		return User{}, problem.New(problem.CodeValidationFailed, "role is invalid")
	}
	if newStatus == "ACTIVE" && current.Status != "ACTIVE" && current.GoogleSub == nil {
		return User{}, problem.New(problem.CodeValidationFailed, "user must complete first login before activation").WithErrors(
			problem.FieldError{Field: "status", Code: "FIRST_LOGIN_REQUIRED", Message: "the user has not bound a Google account yet"})
	}

	removesActiveSuperAdmin := current.Role == string(rbac.RoleSuperAdmin) && current.Status == "ACTIVE" &&
		(newRole != string(rbac.RoleSuperAdmin) || newStatus == "DISABLED")
	if removesActiveSuperAdmin {
		admins, err := s.repo.LockActiveSuperAdmins(ctx, tx)
		if err != nil {
			return User{}, problem.AsError(err)
		}
		if len(admins) <= 1 {
			return User{}, problem.New(problem.CodeUserLastSuperAdmin, "cannot remove the last active Super Admin")
		}
	}

	updated, err := s.repo.Update(ctx, tx, target, newName, newRole, newStatus)
	if err != nil {
		return User{}, problem.AsError(err)
	}

	action := "USER_UPDATED"
	changes := map[string]any{}
	if in.FullName != nil && *in.FullName != current.FullName {
		changes["full_name"] = *in.FullName
	}
	if in.Role != nil && *in.Role != current.Role {
		changes["role"] = *in.Role
	}
	if in.Status != nil && *in.Status != current.Status {
		changes["status"] = *in.Status
	}
	if newStatus == "DISABLED" && current.Status != "DISABLED" {
		action = "USER_DISABLED"
		if s.revoker == nil {
			return User{}, problem.New(problem.CodeInternal, "session revoker is not configured")
		}
		if err := s.revoker.RevokeAllForUser(ctx, tx, target, "USER_DISABLED"); err != nil {
			return User{}, problem.AsError(err)
		}
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: action, EntityType: "users", EntityID: target.String(),
		Changes: changes, RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return User{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, problem.AsError(err)
	}
	if s.cache != nil {
		s.cache.Invalidate(target.String())
	}
	return updated, nil
}

// GetByID returns a user or NOT_FOUND.
func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (User, *problem.Error) {
	u, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, problem.New(problem.CodeNotFound, "user not found")
	}
	if err != nil {
		return User{}, problem.AsError(err)
	}
	return u, nil
}

// Status returns the cached-authoritative role and status for token checks.
func (s *Service) Status(ctx context.Context, id uuid.UUID) (role, status string, err error) {
	u, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return "", "", err
	}
	return u.Role, u.Status, nil
}

// StatusTx reads role/status inside a caller-owned transaction.
func (s *Service) StatusTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (role, status string, err error) {
	return s.repo.Status(ctx, tx, id)
}

// List returns a page of users.
func (s *Service) List(ctx context.Context, f ListFilter) ([]User, int64, error) {
	return s.repo.List(ctx, f)
}

// Meta carries request correlation for audit rows.
type Meta struct {
	RequestID string
	IP        string
	UserAgent string
}

// MetaFrom extracts audit metadata from the request context.
func MetaFrom(ctx context.Context) Meta {
	return Meta{RequestID: reqctx.RequestID(ctx), IP: reqctx.ClientIP(ctx), UserAgent: reqctx.UserAgent(ctx)}
}

// ActorFrom extracts the authenticated actor id.
func ActorFrom(ctx context.Context) (uuid.UUID, bool) {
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

// NewID exposes UUIDv7 generation to sibling modules that create user rows.
func NewID() uuid.UUID { return ids.New() }
