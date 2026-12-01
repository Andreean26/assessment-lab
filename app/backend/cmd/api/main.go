// Command api runs the AssessmentLab HTTP server and the migrate/seed
// subcommands. With no argument it starts the server.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"

	"assessmentlab/internal/app"
	"assessmentlab/internal/config"
	"assessmentlab/internal/platform/db"
	"assessmentlab/internal/platform/logging"
	"assessmentlab/internal/platform/seed"
	"assessmentlab/migrations"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log, err := logging.New(cfg.LogLevel)
	if err != nil {
		return fmt.Errorf("configure logger: %w", err)
	}
	defer func() { _ = log.Sync() }()

	command := ""
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	switch command {
	case "migrate":
		return runMigrate(cfg, log)
	case "seed":
		return runSeed(cfg, log)
	case "", "serve":
		return runServer(cfg, log)
	default:
		return fmt.Errorf("unknown subcommand %q: expected migrate, seed, or no argument", command)
	}
}

func runMigrate(cfg *config.Config, log *zap.Logger) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	database, err := db.Open(ctx, cfg.MigrationDSN())
	if err != nil {
		return err
	}
	defer database.Close()
	if err := database.Migrate(ctx, migrations.FS); err != nil {
		return err
	}
	log.Info("migrations_applied")
	return nil
}

func runSeed(cfg *config.Config, log *zap.Logger) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	database, err := db.Open(ctx, cfg.DatabaseURL.Reveal())
	if err != nil {
		return err
	}
	defer database.Close()
	if err := seed.Run(ctx, database.Pool); err != nil {
		return err
	}
	log.Info("seed_completed")
	return nil
}

func runServer(cfg *config.Config, log *zap.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	application, err := app.New(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer application.Close()
	if err := application.Startup(ctx); err != nil {
		return err
	}

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.HTTPPort),
		Handler:           application.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("server_started", zap.String("env", cfg.Env), zap.Int("port", cfg.HTTPPort))
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	application.BeginShutdown()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	log.Info("server_shutting_down")
	return server.Shutdown(shutdownCtx)
}
