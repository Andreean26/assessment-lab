// Command runner is the Phase 3 coding sandbox worker. It claims
// code_submissions rows, runs candidate code in disposable dind containers, and
// stores only verdicts and truncated previews. It never applies scores; the API
// sweeper does that after a SCORE run completes.
package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"

	"assessmentlab/runner/internal/config"
	"assessmentlab/runner/internal/sandbox"
	"assessmentlab/runner/internal/store"
	"assessmentlab/runner/internal/worker"
)

func main() {
	logger, err := zap.NewProduction()
	if err != nil {
		panic(err)
	}
	defer func() { _ = logger.Sync() }()

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal("invalid configuration", zap.String("error", err.Error()))
	}

	logger.Info("runner starting",
		zap.String("driver", cfg.Driver),
		zap.String("docker_host", cfg.DockerHost),
		zap.Bool("docker_tls_verify", cfg.DockerTLSVerify),
		zap.Int("concurrency", cfg.Concurrency),
		zap.Duration("lease", cfg.Lease),
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	signals := make(chan os.Signal, 2)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-signals
		logger.Info("shutdown requested; draining in-flight executions")
		cancel()
		<-signals
		logger.Warn("second signal received; exiting immediately")
		os.Exit(1)
	}()

	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatal("database pool failed", zap.String("error", err.Error()))
	}
	defer st.Close()

	if err := st.Ping(ctx); err != nil {
		logger.Fatal("database unreachable", zap.String("error", err.Error()))
	}

	docker := sandbox.NewDocker("docker", cfg.DockerHost, cfg.DockerTLSVerify, cfg.DockerCertPath)
	if res := docker.Exec(docker.VersionArgs(), nil, 15*time.Second); res.ExitCode != 0 {
		logger.Warn("docker daemon is not reachable yet; workers will keep retrying")
	}

	w := worker.New(cfg, st, docker, logger)
	w.ReclaimExpired(ctx)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.ReclaimExpired(ctx)
			}
		}
	}()
	for range cfg.Concurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.Run(ctx)
		}()
	}

	wg.Wait()
	logger.Info("runner stopped")
}
