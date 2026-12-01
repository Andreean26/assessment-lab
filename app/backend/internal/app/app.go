// Package app wires the modular monolith: middleware, modules, routes, probes.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"assessmentlab/internal/analytics"
	"assessmentlab/internal/attempts"
	"assessmentlab/internal/audit"
	"assessmentlab/internal/auth"
	"assessmentlab/internal/candidates"
	"assessmentlab/internal/categories"
	"assessmentlab/internal/config"
	"assessmentlab/internal/divisions"
	"assessmentlab/internal/groups"
	"assessmentlab/internal/media"
	"assessmentlab/internal/outbox"
	"assessmentlab/internal/platform/db"
	"assessmentlab/internal/platform/httpapi"
	"assessmentlab/internal/platform/middleware"
	"assessmentlab/internal/platform/reqctx"
	"assessmentlab/internal/portal"
	"assessmentlab/internal/questions"
	"assessmentlab/internal/users"
	"assessmentlab/internal/workers"
	"assessmentlab/migrations"
)

// App owns the process-wide dependencies.
type App struct {
	cfg      *config.Config
	log      *zap.Logger
	db       *db.DB
	router   *mux.Router
	registry *httpapi.Registrar
	users    *users.Service
	media    *media.Service
	shutting atomic.Bool

	workerCancel  context.CancelFunc
	workerWG      sync.WaitGroup
	analyticsPool *pgxpool.Pool
	workers       []worker
}

// New constructs the database pool, modules, and router.
func New(ctx context.Context, cfg *config.Config, log *zap.Logger) (*App, error) {
	database, err := db.Open(ctx, cfg.DatabaseURL.Reveal())
	if err != nil {
		return nil, err
	}
	a := &App{cfg: cfg, log: log, db: database, router: mux.NewRouter()}

	auditRepo := audit.NewRepository(database.Pool)
	auditSvc := audit.NewService(auditRepo)

	usersRepo := users.NewRepository(database.Pool)
	usersSvc := users.NewService(usersRepo, database.Pool, auditSvc)

	candidatesRepo := candidates.NewRepository(database.Pool)
	candidatesSvc := candidates.NewService(candidatesRepo, database.Pool, auditSvc)

	questionsRepo := questions.NewRepository(database.Pool)
	questionsSvc := questions.NewService(questionsRepo, database.Pool, auditSvc)

	var storage media.Storage
	s3, err := media.NewS3Storage(ctx, cfg.S3Endpoint, cfg.S3Region, cfg.S3Bucket,
		cfg.S3AccessKey.Reveal(), cfg.S3SecretKey.Reveal(), cfg.S3ForcePathStyle)
	if err != nil {
		if cfg.MediaEnabled {
			return nil, fmt.Errorf("media is enabled but S3 is not configured: %w", err)
		}
		log.Warn("object storage unavailable; media routes stay disabled", zap.Error(err))
	} else {
		storage = s3
	}
	mediaRepo := media.NewRepository(database.Pool)
	mediaSvc := media.NewService(mediaRepo, database.Pool, auditSvc, storage, cfg.S3Bucket, cfg.MediaMaxBytes, nil)
	questionsSvc.SetMedia(mediaSvc)

	divisionsRepo := divisions.NewRepository(database.Pool)
	divisionsSvc := divisions.NewService(divisionsRepo, database.Pool, auditSvc)

	groupsRepo := groups.NewRepository(database.Pool)
	groupsSvc := groups.NewService(groupsRepo, database.Pool, auditSvc, divisionsSvc, candidatesSvc, questionsSvc, nil)
	candidatesSvc.SetGroupHistory(groupsSvc)

	refreshRepo := auth.NewRefreshRepository(database.Pool)
	var provider auth.Provider
	if cfg.GoogleClientID != "" {
		provider = auth.NewGoogleProvider(cfg.OIDCIssuer, cfg.GoogleClientID, cfg.GoogleClientSecret.Reveal(), cfg.GoogleRedirectURL)
	}
	authSvc := auth.NewService(auth.Options{
		JWTSecret:      cfg.JWTSecret.Reveal(),
		Issuer:         cfg.AppPublicOrigin,
		AppOrigin:      cfg.AppPublicOrigin,
		SecureCookies:  cfg.SecureCookies(),
		ReuseGrace:     cfg.RefreshReuseGrace(),
		GoogleClientID: cfg.GoogleClientID,
	}, refreshRepo, database.Pool, usersSvc, auditSvc, provider, nil)
	usersSvc.SetSessionRevoker(authSvc)
	usersSvc.SetCacheInvalidator(authSvc)
	a.users = usersSvc
	a.media = mediaSvc

	categoriesRepo := categories.NewRepository(database.Pool)
	categoriesSvc := categories.NewService(categoriesRepo, database.Pool, auditSvc)

	outboxSvc := outbox.NewService(outbox.NewRepository(database.Pool), outbox.Config{
		SMTP: outbox.SMTPConfig{
			EnabledFlag: cfg.SMTPEnabled, Host: cfg.SMTPHost, Port: cfg.SMTPPort, Mode: cfg.SMTPTLSMode,
			Username: cfg.SMTPUsername, Secret: cfg.SMTPAuthSecret.Reveal(), From: cfg.SMTPFrom,
		},
		HRISURL: cfg.HRISWebhookURL, HRISSecret: cfg.HRISWebhookSecret.Reveal(),
	}, log, auditSvc)

	var portalProvider auth.Provider
	if cfg.GoogleClientID != "" {
		portalProvider = auth.NewGoogleProvider(cfg.OIDCIssuer, cfg.GoogleClientID,
			cfg.GoogleClientSecret.Reveal(), cfg.PortalGoogleRedirectURL)
	}
	portalSvc := portal.NewService(portal.Options{
		JWTSecret: cfg.JWTSecret.Reveal(), Issuer: cfg.AppPublicOrigin, AppOrigin: cfg.AppPublicOrigin,
		SecureCookies: cfg.SecureCookies(), ClientID: cfg.GoogleClientID, MinuteSeconds: cfg.TestExamMinuteSeconds,
	}, portal.NewRepository(database.Pool), database.Pool, auditSvc, portalProvider, nil)

	attemptsSvc := attempts.NewService(attempts.NewRepository(database.Pool), database.Pool, auditSvc,
		attempts.Options{MinuteSeconds: cfg.TestExamMinuteSeconds})
	attemptsSvc.SetEmailQueue(outboxSvc)
	attemptsSvc.SetPresigner(questionsSvc)

	analyticsPool := database.Pool
	if cfg.AnalyticsDatabaseURL.Reveal() != "" {
		ap, err := pgxpool.New(ctx, cfg.AnalyticsDatabaseURL.Reveal())
		if err != nil {
			database.Close()
			return nil, errors.New("analytics database URL is invalid")
		}
		analyticsPool = ap
		a.analyticsPool = ap
	}
	analyticsSvc := analytics.NewService(analyticsPool, database.Pool, auditSvc, outboxSvc, cfg.HRISWebhookURL != "")

	authenticator := &middleware.Authenticator{Verify: authSvc.VerifyAccess}
	rateLimiter := middleware.NewRateLimiter(cfg.AuthRateLimitPerMin(), time.Minute)
	registrar := httpapi.New(a.router, httpapi.Middlewares{
		Authenticate: authenticator.Authenticate,
		Require:      authenticator.Require,
		RateLimit:    rateLimiter.Middleware,
		SameOrigin:   middleware.SameOrigin(cfg.AppPublicOrigin),
		Candidate:    portalSvc.Authenticate,
	})
	a.registry = registrar

	handlers := routeHandlers{
		auth:       auth.NewHandler(authSvc),
		users:      users.NewHandler(usersSvc),
		divisions:  divisions.NewHandler(divisionsSvc),
		candidates: candidates.NewHandler(candidatesSvc),
		questions:  questions.NewHandler(questionsSvc),
		groups:     groups.NewHandler(groupsSvc),
		audit:      audit.NewHandler(auditSvc),
		categories: categories.NewHandler(categoriesSvc),
		portal:     portal.NewHandler(portalSvc),
		attempts:   attempts.NewHandler(attemptsSvc),
		analytics:  analytics.NewHandler(analyticsSvc),
	}
	a.workers = []worker{workers.NewSweeper(database.Pool, attemptsSvc, auditSvc, log), workers.NewPartition(database.Pool, log), outboxSvc}
	if cfg.MediaEnabled {
		handlers.media = media.NewHandler(mediaSvc, cfg.MediaMaxBytes)
	}
	registerModuleRoutes(registrar, handlers)
	registerProbes(registrar, a.healthz, a.readyz)

	a.router.NotFoundHandler = http.HandlerFunc(registrar.NotFound)
	a.router.MethodNotAllowedHandler = http.HandlerFunc(registrar.MethodNotAllowed)
	a.router.StrictSlash(false)
	a.router.SkipClean(true)

	if err := registrar.Validate(); err != nil {
		database.Close()
		return nil, err
	}
	log.Info("routes registered", zap.Int("count", len(registrar.Routes())))
	return a, nil
}

type routeHandlers struct {
	auth       *auth.Handler
	users      *users.Handler
	divisions  *divisions.Handler
	candidates *candidates.Handler
	questions  *questions.Handler
	groups     *groups.Handler
	audit      *audit.Handler
	media      *media.Handler
	categories *categories.Handler
	portal     *portal.Handler
	attempts   *attempts.Handler
	analytics  *analytics.Handler
}

type worker interface {
	Run(ctx context.Context)
}

// registerModuleRoutes is the single registration point used by both the
// composition root and the route-inventory test.
func registerModuleRoutes(rg *httpapi.Registrar, h routeHandlers) {
	h.auth.Register(rg)
	h.users.Register(rg)
	h.divisions.Register(rg)
	h.candidates.Register(rg)
	h.questions.Register(rg)
	h.groups.Register(rg)
	h.audit.Register(rg)
	h.categories.Register(rg)
	h.portal.Register(rg)
	h.attempts.Register(rg)
	h.analytics.Register(rg)
	if h.media != nil {
		h.media.Register(rg)
	}
}

// Probes are registered through the same policy table so the startup audit
// covers them too.
func registerProbes(rg *httpapi.Registrar, health, ready http.HandlerFunc) {
	rg.Handle(http.MethodGet, "/healthz", health, httpapi.PublicAccess(), httpapi.Options{Name: "probes.healthz"})
	rg.Handle(http.MethodGet, "/readyz", ready, httpapi.PublicAccess(), httpapi.Options{Name: "probes.readyz"})
}

// Startup applies migrations when configured and bootstraps the first
// Super Admin idempotently.
func (a *App) Startup(ctx context.Context) error {
	if a.cfg.MigrateOnStart {
		if err := a.db.Migrate(ctx, migrations.FS); err != nil {
			return err
		}
	}
	if a.cfg.S3AutoCreate {
		created, err := a.media.EnsureBucket(ctx)
		if err != nil {
			return fmt.Errorf("ensure s3 bucket %q: %w", a.cfg.S3Bucket, err)
		}
		outcome := "already_exists"
		if created {
			outcome = "created"
		}
		a.log.Info("s3_bucket_ready", zap.String("bucket", a.cfg.S3Bucket), zap.String("outcome", outcome))
	}
	if err := a.users.BootstrapSuperAdmin(ctx, a.cfg.BootstrapSuperAdminEmail); err != nil {
		return fmt.Errorf("bootstrap super admin: %w", err)
	}
	workerCtx, cancel := context.WithCancel(context.Background())
	a.workerCancel = cancel
	for _, w := range a.workers {
		worker := w
		a.workerWG.Add(1)
		go func() {
			defer a.workerWG.Done()
			worker.Run(workerCtx)
		}()
	}
	return nil
}

// Handler returns the fully wrapped HTTP handler.
func (a *App) Handler() http.Handler {
	mediaLimit := a.cfg.MediaMaxBytes
	// Multipart framing consumes a little of the envelope; the handler still
	// enforces the documented per-file 2 MiB limit.
	mediaLimit += 1 << 20
	global := middleware.Chain(a.router,
		middleware.RequestID,
		middleware.RealIP(a.cfg.TrustedProxies),
		middleware.AccessLog(a.log),
		middleware.Recover(a.log),
		middleware.SecurityHeaders,
		middleware.BodyLimit(1<<20, mediaLimit),
	)
	return global
}

// Ready checks the DB and the media bucket with a 3-second budget.
func (a *App) Ready(ctx context.Context) error {
	if a.shutting.Load() {
		return errors.New("shutting down")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := a.db.Ping(ctx); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	if err := a.media.Ready(ctx); err != nil {
		return fmt.Errorf("object storage: %w", err)
	}
	return nil
}

// BeginShutdown flips readiness before the HTTP server stops accepting work.
func (a *App) BeginShutdown() { a.shutting.Store(true) }

// Close stops the workers before releasing database pools.
func (a *App) Close() {
	if a.workerCancel != nil {
		a.workerCancel()
	}
	a.workerWG.Wait()
	if a.analyticsPool != nil {
		a.analyticsPool.Close()
	}
	a.db.Close()
}

// Migrate runs embedded goose migrations.
func (a *App) Migrate(ctx context.Context) error { return a.db.Migrate(ctx, migrations.FS) }

func (a *App) healthz(w http.ResponseWriter, _ *http.Request) {
	writeProbe(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *App) readyz(w http.ResponseWriter, r *http.Request) {
	if err := a.Ready(r.Context()); err != nil {
		a.log.Warn("readiness_failed", zap.String("request_id", reqctx.RequestID(r.Context())), zap.Error(err))
		writeProbe(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeProbe(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeProbe(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
