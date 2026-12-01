package config

import (
	"strings"
	"testing"
)

func lookup(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := values[key]
		return v, ok
	}
}

func TestLoadLocalDefaults(t *testing.T) {
	cfg, err := LoadFrom(lookup(nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Env != "local" || cfg.HTTPPort != 8080 {
		t.Fatalf("unexpected defaults: env=%s port=%d", cfg.Env, cfg.HTTPPort)
	}
	if cfg.AuthRateLimitPerMin() != 20 {
		t.Fatalf("auth rate limit = %d, want 20", cfg.AuthRateLimitPerMin())
	}
	if cfg.RefreshReuseGrace().Seconds() != 10 {
		t.Fatalf("grace = %v, want 10s", cfg.RefreshReuseGrace())
	}
	if len(cfg.TrustedProxies) == 0 {
		t.Fatal("expected default trusted proxies")
	}
}

func TestProductionRequiresSecrets(t *testing.T) {
	_, err := LoadFrom(lookup(map[string]string{
		"CAP_ENV": "production",
	}))
	if err == nil {
		t.Fatal("expected production validation error")
	}
	msg := err.Error()
	for _, want := range []string{
		"CAP_DATABASE_URL is required in production",
		"CAP_JWT_SECRET is required in production",
		"CAP_GOOGLE_CLIENT_ID is required in production",
		"CAP_GOOGLE_CLIENT_SECRET is required in production",
		"CAP_S3_ACCESS_KEY is required in production",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error missing %q: %v", want, err)
		}
	}
}

func TestProductionValid(t *testing.T) {
	values := map[string]string{
		"CAP_ENV":                        "production",
		"CAP_DATABASE_URL":               "postgres://user:pass@db:5432/app?sslmode=require",
		"CAP_S3_ENDPOINT":                "https://storage.googleapis.com",
		"CAP_S3_ACCESS_KEY":              "access",
		"CAP_S3_SECRET_KEY":              "secret",
		"CAP_JWT_SECRET":                 strings.Repeat("k", 32),
		"CAP_GOOGLE_CLIENT_ID":           "client.apps.googleusercontent.com",
		"CAP_GOOGLE_CLIENT_SECRET":       "client-secret",
		"CAP_GOOGLE_REDIRECT_URL":        "https://assessment.example.co.id/api/v1/auth/google/callback",
		"CAP_PORTAL_GOOGLE_REDIRECT_URL": "https://assessment.example.co.id/api/v1/portal/auth/google/callback",
		"CAP_APP_PUBLIC_ORIGIN":          "https://assessment.example.co.id",
		"CAP_SMTP_TLS_MODE":              "starttls",
	}
	if _, err := LoadFrom(lookup(values)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSecretRedaction(t *testing.T) {
	s := Secret("super-secret-value")
	if s.String() != "[REDACTED]" || s.GoString() != "[REDACTED]" {
		t.Fatal("secret string forms must be redacted")
	}
	raw, err := s.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "super-secret-value") {
		t.Fatal("secret leaked through JSON")
	}
	if s.Reveal() != "super-secret-value" {
		t.Fatal("Reveal must return the raw value")
	}
}

func TestRejectsWeakJWTSecret(t *testing.T) {
	_, err := LoadFrom(lookup(map[string]string{"CAP_JWT_SECRET": "short"}))
	if err == nil || !strings.Contains(err.Error(), "at least 32 bytes") {
		t.Fatalf("expected weak secret error, got %v", err)
	}
}

func TestRejectsTestOnlyOverridesOutsideTest(t *testing.T) {
	_, err := LoadFrom(lookup(map[string]string{
		"CAP_TEST_REFRESH_REUSE_GRACE":     "1",
		"CAP_TEST_AUTH_RATE_LIMIT_PER_MIN": "1",
		"CAP_TEST_EXAM_MINUTE_SECONDS":     "1",
	}))
	if err == nil {
		t.Fatal("expected test-only override error")
	}
	if !strings.Contains(err.Error(), "only allowed when CAP_ENV=test") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRejectsInvalidCIDR(t *testing.T) {
	_, err := LoadFrom(lookup(map[string]string{"CAP_TRUSTED_PROXY_CIDRS": "not-a-cidr"}))
	if err == nil || !strings.Contains(err.Error(), "invalid CIDR") {
		t.Fatalf("expected CIDR error, got %v", err)
	}
}

func TestMediaLimitValidation(t *testing.T) {
	_, err := LoadFrom(lookup(map[string]string{
		"CAP_MEDIA_ENABLED":   "true",
		"CAP_MEDIA_MAX_BYTES": "4000000",
	}))
	if err == nil || !strings.Contains(err.Error(), "CAP_MEDIA_MAX_BYTES") {
		t.Fatalf("expected media limit error, got %v", err)
	}
}

func TestHRISSecretRequired(t *testing.T) {
	_, err := LoadFrom(lookup(map[string]string{
		"CAP_HRIS_WEBHOOK_URL": "https://hris.example.co.id/hook",
	}))
	if err == nil || !strings.Contains(err.Error(), "CAP_HRIS_WEBHOOK_SECRET") {
		t.Fatalf("expected HRIS secret error, got %v", err)
	}
}

func TestMigrationDSNSelection(t *testing.T) {
	cfg := &Config{
		DatabaseURL:          Secret("postgres://app@db/app"),
		MigrationDatabaseURL: Secret("postgres://owner@db/app"),
	}
	if got := cfg.MigrationDSN(); got != "postgres://owner@db/app" {
		t.Fatalf("MigrationDSN = %q, want owner URL", got)
	}

	cfg.MigrationDatabaseURL = ""
	if got := cfg.MigrationDSN(); got != "postgres://app@db/app" {
		t.Fatalf("MigrationDSN fallback = %q, want app URL", got)
	}

	cfg.MigrationDatabaseURL = Secret("postgres://owner@db/app")
	if got := cfg.MigrationDatabaseURL.String(); got != "[REDACTED]" {
		t.Fatalf("migration URL String = %q, want redacted", got)
	}
	raw, err := cfg.MigrationDatabaseURL.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `"[REDACTED]"` {
		t.Fatalf("migration URL JSON = %s, want redacted", raw)
	}
}

func TestMigrationDSNFromEnvironment(t *testing.T) {
	cfg, err := LoadFrom(lookup(map[string]string{
		"CAP_DATABASE_URL":           "postgres://app@db/app",
		"CAP_MIGRATION_DATABASE_URL": "postgres://owner@db/app",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.MigrationDSN(); got != "postgres://owner@db/app" {
		t.Fatalf("MigrationDSN = %q, want owner URL", got)
	}
	if got := cfg.DatabaseURL.Reveal(); got != "postgres://app@db/app" {
		t.Fatalf("runtime DatabaseURL = %q, want app URL", got)
	}

	cfg, err = LoadFrom(lookup(map[string]string{"CAP_DATABASE_URL": "postgres://app@db/app"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.MigrationDSN(); got != "postgres://app@db/app" {
		t.Fatalf("MigrationDSN fallback = %q, want app URL", got)
	}
}
