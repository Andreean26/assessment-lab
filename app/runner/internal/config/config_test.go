package config

import (
	"strings"
	"testing"
	"time"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := load(env(map[string]string{
		"CAP_DATABASE_URL":             "postgres://cap_runner@db/assessmentlab",
		"CAP_RUNNER_DOCKER_HOST":       "tcp://dind:2376",
		"CAP_RUNNER_CONCURRENCY":       "4",
		"CAP_RUNNER_DOCKER_TLS_VERIFY": "true",
	}))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Driver != "docker" {
		t.Fatalf("driver = %q", cfg.Driver)
	}
	if cfg.DockerCertPath != DefaultDockerCertPath {
		t.Fatalf("cert path = %q", cfg.DockerCertPath)
	}
	if cfg.Concurrency != 4 {
		t.Fatalf("concurrency = %d", cfg.Concurrency)
	}
	if cfg.Lease != 120*time.Second {
		t.Fatalf("lease = %s", cfg.Lease)
	}
}

func TestLoadRejectsMissingDatabaseURL(t *testing.T) {
	if _, err := load(env(map[string]string{})); err == nil {
		t.Fatal("expected an error")
	}
}

func TestLoadRejectsKubernetesDriver(t *testing.T) {
	_, err := load(env(map[string]string{
		"CAP_DATABASE_URL":  "postgres://x",
		"CAP_RUNNER_DRIVER": "kubernetes",
	}))
	if err == nil || !strings.Contains(err.Error(), "not implemented") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadRejectsHostSocket(t *testing.T) {
	_, err := load(env(map[string]string{
		"CAP_DATABASE_URL":       "postgres://x",
		"CAP_RUNNER_DOCKER_HOST": "unix:///var/run/docker.sock",
	}))
	if err == nil || !strings.Contains(err.Error(), "tcp://") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadRejectsBadConcurrency(t *testing.T) {
	for _, value := range []string{"0", "33", "-1"} {
		_, err := load(env(map[string]string{
			"CAP_DATABASE_URL":       "postgres://x",
			"CAP_RUNNER_CONCURRENCY": value,
		}))
		if err == nil {
			t.Fatalf("concurrency %q accepted", value)
		}
	}
}

func TestLoadRejectsBadTLSFlag(t *testing.T) {
	_, err := load(env(map[string]string{
		"CAP_DATABASE_URL":             "postgres://x",
		"CAP_RUNNER_DOCKER_TLS_VERIFY": "sometimes",
	}))
	if err == nil {
		t.Fatal("bad boolean accepted")
	}
}

func TestValidateRequiresCertPathWhenVerifying(t *testing.T) {
	cfg := Config{
		DatabaseURL:     "postgres://x",
		Driver:          "docker",
		DockerHost:      "tcp://dind:2376",
		DockerTLSVerify: true,
		Concurrency:     1,
		Lease:           120 * time.Second,
		PollInterval:    time.Second,
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "CERT_PATH") {
		t.Fatalf("unexpected error: %v", err)
	}
}
