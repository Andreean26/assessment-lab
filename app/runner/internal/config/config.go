// Package config loads and validates the runner configuration from the
// environment. Only CAP_RUNNER_* variables and CAP_DATABASE_URL are used.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultDockerHost is the dind sidecar endpoint inside the sandbox pod.
	DefaultDockerHost = "tcp://dind:2376"
	// DefaultDockerCertPath is where the dind TLS material is mounted.
	DefaultDockerCertPath = "/certs"
	// DefaultConcurrency is the number of submissions processed in parallel.
	DefaultConcurrency = 2
	// MaxConcurrency caps parallelism per replica.
	MaxConcurrency = 32
	// DefaultLeaseSeconds matches the code_submissions lease of two minutes.
	DefaultLeaseSeconds = 120
	// DefaultPollInterval is how long an idle worker waits before polling.
	DefaultPollInterval = time.Second
	// MaxAttempts is the maximum number of claims before a submission errors.
	MaxAttempts = 3
	// TestTimeout is the wall-clock limit for one test case container.
	TestTimeout = 5 * time.Second
	// BuildTimeout is the wall-clock limit for the compile-only container.
	BuildTimeout = 10 * time.Second
	// PreviewLimit is the per-preview cap stored in results, in bytes.
	PreviewLimit = 4 * 1024
)

// Config is the validated runner configuration.
type Config struct {
	DatabaseURL     string
	Driver          string
	DockerHost      string
	DockerTLSVerify bool
	DockerCertPath  string
	Concurrency     int
	Lease           time.Duration
	PollInterval    time.Duration
}

// Load reads the configuration from the process environment.
func Load() (Config, error) {
	return load(os.Getenv)
}

func load(getenv func(string) string) (Config, error) {
	cfg := Config{
		DatabaseURL:     strings.TrimSpace(getenv("CAP_DATABASE_URL")),
		Driver:          valueOr(getenv("CAP_RUNNER_DRIVER"), "docker"),
		DockerHost:      valueOr(getenv("CAP_RUNNER_DOCKER_HOST"), DefaultDockerHost),
		DockerCertPath:  valueOr(getenv("CAP_RUNNER_DOCKER_CERT_PATH"), DefaultDockerCertPath),
		DockerTLSVerify: true,
		Concurrency:     DefaultConcurrency,
		Lease:           DefaultLeaseSeconds * time.Second,
		PollInterval:    DefaultPollInterval,
	}

	if raw := strings.TrimSpace(getenv("CAP_RUNNER_DOCKER_TLS_VERIFY")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("CAP_RUNNER_DOCKER_TLS_VERIFY: %w", err)
		}
		cfg.DockerTLSVerify = parsed
	}

	if raw := strings.TrimSpace(getenv("CAP_RUNNER_CONCURRENCY")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return Config{}, fmt.Errorf("CAP_RUNNER_CONCURRENCY: %w", err)
		}
		cfg.Concurrency = parsed
	}

	if raw := strings.TrimSpace(getenv("CAP_RUNNER_LEASE_SECONDS")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return Config{}, fmt.Errorf("CAP_RUNNER_LEASE_SECONDS: %w", err)
		}
		cfg.Lease = time.Duration(parsed) * time.Second
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate rejects configurations that cannot run safely.
func (c Config) Validate() error {
	if c.DatabaseURL == "" {
		return errors.New("CAP_DATABASE_URL is required")
	}

	switch c.Driver {
	case "docker":
	case "kubernetes":
		return errors.New("CAP_RUNNER_DRIVER=kubernetes is not implemented; only docker is supported")
	default:
		return fmt.Errorf("CAP_RUNNER_DRIVER must be docker, got %q", c.Driver)
	}

	if c.DockerHost == "" {
		return errors.New("CAP_RUNNER_DOCKER_HOST is required")
	}
	// The host Docker socket must never be mounted into the sandbox. Only a
	// remote TCP endpoint (dind over TLS) is accepted.
	if !strings.HasPrefix(c.DockerHost, "tcp://") &&
		!strings.HasPrefix(c.DockerHost, "http://") &&
		!strings.HasPrefix(c.DockerHost, "https://") {
		return fmt.Errorf("CAP_RUNNER_DOCKER_HOST must be a tcp:// or http(s):// endpoint, got %q", c.DockerHost)
	}

	if c.DockerTLSVerify && strings.TrimSpace(c.DockerCertPath) == "" {
		return errors.New("CAP_RUNNER_DOCKER_CERT_PATH is required when TLS verification is enabled")
	}

	if c.Concurrency < 1 || c.Concurrency > MaxConcurrency {
		return fmt.Errorf("CAP_RUNNER_CONCURRENCY must be between 1 and %d, got %d", MaxConcurrency, c.Concurrency)
	}

	if c.Lease < 30*time.Second {
		return fmt.Errorf("CAP_RUNNER_LEASE_SECONDS must be at least 30, got %s", c.Lease)
	}

	if c.PollInterval <= 0 {
		return errors.New("poll interval must be positive")
	}

	return nil
}

func valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}
