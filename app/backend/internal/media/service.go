package media

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/platform/clock"
	"assessmentlab/internal/platform/ids"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/reqctx"
)

type Service struct {
	repo    *Repository
	pool    *pgxpool.Pool
	audit   *audit.Service
	storage Storage
	bucket  string
	max     int64
	clock   clock.Clock
}

func NewService(repo *Repository, pool *pgxpool.Pool, auditSvc *audit.Service, storage Storage, bucket string, maxBytes int64, clk clock.Clock) *Service {
	if clk == nil {
		clk = clock.System{}
	}
	if maxBytes <= 0 {
		maxBytes = MaxFileBytes
	}
	return &Service{repo: repo, pool: pool, audit: auditSvc, storage: storage, bucket: bucket, max: maxBytes, clock: clk}
}

func (s *Service) Create(ctx context.Context, up Upload, actor uuid.UUID, meta Meta) (DTO, *problem.Error) {
	if int64(len(up.Data)) == 0 {
		return DTO{}, problem.New(problem.CodeMalformedRequest, "file is required")
	}
	if int64(len(up.Data)) > s.max {
		return DTO{}, problem.New(problem.CodeMediaTooLarge, "file exceeds the maximum size")
	}
	detected, ok := DetectContentType(up.Data)
	if !ok {
		return DTO{}, problem.New(problem.CodeMediaUnsupported, "only PNG, JPEG, and WEBP images are accepted")
	}
	if s.storage == nil {
		return DTO{}, problem.New(problem.CodeInternal, "object storage is not configured")
	}
	now := s.clock.Now()
	id := ids.New()
	key := ObjectKey(now, id, detected)
	if err := s.storage.Put(ctx, key, detected, up.Data); err != nil {
		return DTO{}, problem.New(problem.CodeInternal, "could not store the file")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		_ = s.storage.Delete(ctx, key)
		return DTO{}, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	m, err := s.repo.Insert(ctx, tx, Media{
		Bucket: s.bucket, ObjectKey: key, ContentType: detected, SizeBytes: int64(len(up.Data)),
		ChecksumSHA256: Checksum(up.Data), OriginalFilename: sanitizeFilename(up.OriginalFilename), UploadedBy: actor,
	})
	if err != nil {
		_ = s.storage.Delete(ctx, key)
		return DTO{}, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		ActorUserID: &actor, Action: "MEDIA_UPLOADED", EntityType: "media_objects", EntityID: m.ID.String(),
		Changes:   map[string]any{"content_type": m.ContentType, "size_bytes": m.SizeBytes},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		_ = s.storage.Delete(ctx, key)
		return DTO{}, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		_ = s.storage.Delete(ctx, key)
		return DTO{}, problem.AsError(err)
	}
	return s.dto(ctx, m), nil
}

func (s *Service) GetDTO(ctx context.Context, id uuid.UUID) (DTO, *problem.Error) {
	m, err := s.repo.Get(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return DTO{}, problem.New(problem.CodeNotFound, "media not found")
	}
	if err != nil {
		return DTO{}, problem.AsError(err)
	}
	return s.dto(ctx, m), nil
}

// Get implements the questions.MediaPort with primitive values.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (contentType string, sizeBytes int64, originalFilename, status string, err error) {
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return "", 0, "", "", err
	}
	return m.ContentType, m.SizeBytes, m.OriginalFilename, m.Status, nil
}

// Presign returns a fresh 10-minute GET URL.
func (s *Service) Presign(ctx context.Context, id uuid.UUID) (string, time.Time, error) {
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return "", time.Time{}, err
	}
	return s.presign(ctx, m.ObjectKey)
}

// MarkAttached flips PENDING media to ATTACHED in the caller's transaction.
func (s *Service) MarkAttached(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) error {
	return s.repo.MarkAttached(ctx, tx, ids)
}

// EnsureBucket creates the media bucket when CAP_S3_AUTO_CREATE_BUCKET=true.
// It is called once at startup before readiness can return 200.
func (s *Service) EnsureBucket(ctx context.Context) (bool, error) {
	if s.storage == nil {
		return false, errors.New("object storage is not configured")
	}
	return EnsureBucket(ctx, s.storage)
}

// Ready checks the bucket for /readyz.
func (s *Service) Ready(ctx context.Context) error {
	if s.storage == nil {
		return errors.New("object storage is not configured")
	}
	return s.storage.HeadBucket(ctx)
}

func (s *Service) dto(ctx context.Context, m Media) DTO {
	url, expires, err := s.presign(ctx, m.ObjectKey)
	if err != nil {
		url, expires = "", time.Time{}
	}
	return DTO{
		ID: m.ID, ContentType: m.ContentType, SizeBytes: m.SizeBytes, ChecksumSHA256: m.ChecksumSHA256,
		OriginalFilename: m.OriginalFilename, Status: m.Status, URL: url, ExpiresAt: expires, CreatedAt: m.CreatedAt,
	}
}

func (s *Service) presign(ctx context.Context, key string) (string, time.Time, error) {
	if s.storage == nil {
		return "", time.Time{}, errors.New("object storage is not configured")
	}
	return s.storage.PresignGet(ctx, key, PresignTTL)
}

func sanitizeFilename(name string) string {
	if name == "" {
		return "image"
	}
	if len(name) > 255 {
		name = name[:255]
	}
	out := make([]rune, 0, len(name))
	for _, r := range name {
		if r == '/' || r == '\\' || r < 0x20 {
			out = append(out, '_')
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

type Meta struct {
	RequestID string
	IP        string
	UserAgent string
}

func MetaFrom(ctx context.Context) Meta {
	return Meta{RequestID: reqctx.RequestID(ctx), IP: reqctx.ClientIP(ctx), UserAgent: reqctx.UserAgent(ctx)}
}
