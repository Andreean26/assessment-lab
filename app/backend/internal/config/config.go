// Package config loads and validates every CAP_* environment variable.
// Environment variables are the only configuration source; .env files are not
// read at runtime (app/backend/.env.example documents the values).
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Secret is a string that never renders its value in logs, JSON, or %v.
type Secret string

const redacted = "[REDACTED]"

func (s Secret) String() string   { return redacted }
func (s Secret) GoString() string { return redacted }

// MarshalJSON prevents accidental secret serialisation.
func (s Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }

// MarshalText implements encoding.TextMarshaler.
func (s Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// Reveal returns the raw secret for the narrow places that need it.
func (s Secret) Reveal() string { return string(s) }

// LogValue implements slog.LogValuer.
func (s Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// Config is the fully validated runtime configuration.
type Config struct {
	Env      string
	HTTPPort int
	LogLevel string

	DatabaseURL Secret
	// MigrationDatabaseURL is the owner DSN used only by `api migrate`. It is
	// optional and falls back to DatabaseURL when empty.
	MigrationDatabaseURL Secret

	S3Endpoint       string
	S3Region         string
	S3Bucket         string
	S3AccessKey      Secret
	S3SecretKey      Secret
	S3ForcePathStyle bool
	S3PublicOrigin   string
	S3AutoCreate     bool

	JWTSecret Secret

	GoogleClientID     string
	GoogleClientSecret Secret
	GoogleRedirectURL  string
	OIDCIssuer         string

	PortalGoogleRedirectURL string

	MediaMaxBytes int64
	MediaEnabled  bool

	BootstrapSuperAdminEmail string
	MigrateOnStart           bool

	TrustedProxyCIDRs []string
	TrustedProxies    []*net.IPNet
	AppPublicOrigin   string

	TestRefreshReuseGrace   time.Duration
	TestAuthRateLimitPerMin int

	SMTPHost       string
	SMTPPort       int
	SMTPTLSMode    string
	SMTPUsername   string
	SMTPAuthSecret Secret
	SMTPFrom       string
	SMTPEnabled    bool

	AnalyticsDatabaseURL Secret
	HRISWebhookURL       string
	HRISWebhookSecret    Secret

	RunnerDriver      string
	RunnerDockerHost  string
	RunnerConcurrency int

	TestExamMinuteSeconds int

	present map[string]bool
}

// IsProduction reports whether production-only requirements apply.
func (c *Config) IsProduction() bool { return c.Env == "production" }

// AuthRateLimitPerMin returns the auth limiter ceiling (20 by default).
func (c *Config) AuthRateLimitPerMin() int {
	if c.TestAuthRateLimitPerMin > 0 {
		return c.TestAuthRateLimitPerMin
	}
	return 20
}

// MigrationDSN selects the DSN for the migrate subcommand: the explicit owner
// URL when configured, otherwise the application URL.
func (c *Config) MigrationDSN() string {
	if v := strings.TrimSpace(c.MigrationDatabaseURL.Reveal()); v != "" {
		return v
	}
	return c.DatabaseURL.Reveal()
}

// RefreshReuseGrace returns the documented 10s rotation grace window.
func (c *Config) RefreshReuseGrace() time.Duration {
	if c.TestRefreshReuseGrace > 0 {
		return c.TestRefreshReuseGrace
	}
	return 10 * time.Second
}

// SecureCookies reports whether cookies need the __Secure- prefix and Secure.
func (c *Config) SecureCookies() bool { return c.Env != "local" }

// Load reads the process environment.
func Load() (*Config, error) { return LoadFrom(os.LookupEnv) }

type lookupFunc func(string) (string, bool)

// LoadFrom reads configuration through an injectable lookup function.
func LoadFrom(get lookupFunc) (*Config, error) {
	r := &reader{get: get}
	c := &Config{
		Env:      r.str("CAP_ENV", "local"),
		HTTPPort: r.intVal("CAP_HTTP_PORT", 8080),
		LogLevel: r.str("CAP_LOG_LEVEL", "info"),

		DatabaseURL:          Secret(r.str("CAP_DATABASE_URL", "postgres://cap_user:cap_password@localhost:5432/assessmentlab?sslmode=disable")),
		MigrationDatabaseURL: Secret(r.str("CAP_MIGRATION_DATABASE_URL", "")),

		S3Endpoint:       r.str("CAP_S3_ENDPOINT", "http://localhost:8333"),
		S3Region:         r.str("CAP_S3_REGION", "us-east-1"),
		S3Bucket:         r.str("CAP_S3_BUCKET", "cap-media"),
		S3AccessKey:      Secret(r.str("CAP_S3_ACCESS_KEY", "")),
		S3SecretKey:      Secret(r.str("CAP_S3_SECRET_KEY", "")),
		S3ForcePathStyle: r.boolVal("CAP_S3_FORCE_PATH_STYLE", true),
		S3PublicOrigin:   r.str("CAP_S3_PUBLIC_ORIGIN", "http://localhost:8333"),
		S3AutoCreate:     r.boolVal("CAP_S3_AUTO_CREATE_BUCKET", false),

		JWTSecret: Secret(r.str("CAP_JWT_SECRET", "local-development-only-insecure-jwt-secret-change-me")),

		GoogleClientID:     r.str("CAP_GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: Secret(r.str("CAP_GOOGLE_CLIENT_SECRET", "")),
		GoogleRedirectURL:  r.str("CAP_GOOGLE_REDIRECT_URL", "http://localhost:8080/api/v1/auth/google/callback"),
		OIDCIssuer:         r.str("CAP_OIDC_ISSUER", "https://accounts.google.com"),

		PortalGoogleRedirectURL: r.str("CAP_PORTAL_GOOGLE_REDIRECT_URL", "http://localhost:8080/api/v1/portal/auth/google/callback"),

		MediaMaxBytes: r.int64Val("CAP_MEDIA_MAX_BYTES", 2097152),
		MediaEnabled:  r.boolVal("CAP_MEDIA_ENABLED", false),

		BootstrapSuperAdminEmail: r.str("CAP_BOOTSTRAP_SUPER_ADMIN_EMAIL", ""),
		MigrateOnStart:           r.boolVal("CAP_MIGRATE_ON_START", false),

		TrustedProxyCIDRs: r.csv("CAP_TRUSTED_PROXY_CIDRS", "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"),
		AppPublicOrigin:   r.str("CAP_APP_PUBLIC_ORIGIN", "http://localhost"),

		TestRefreshReuseGrace:   r.durationSec("CAP_TEST_REFRESH_REUSE_GRACE", 0),
		TestAuthRateLimitPerMin: r.intVal("CAP_TEST_AUTH_RATE_LIMIT_PER_MIN", 0),

		SMTPHost:       r.str("CAP_SMTP_HOST", "mailpit"),
		SMTPPort:       r.intVal("CAP_SMTP_PORT", 1025),
		SMTPTLSMode:    r.str("CAP_SMTP_TLS_MODE", "none"),
		SMTPUsername:   r.str("CAP_SMTP_USERNAME", ""),
		SMTPAuthSecret: Secret(r.str("CAP_SMTP_AUTH_SECRET", "")),
		SMTPFrom:       r.str("CAP_SMTP_FROM", ""),

		AnalyticsDatabaseURL: Secret(r.str("CAP_ANALYTICS_DATABASE_URL", "")),
		HRISWebhookURL:       r.str("CAP_HRIS_WEBHOOK_URL", ""),
		HRISWebhookSecret:    Secret(r.str("CAP_HRIS_WEBHOOK_SECRET", "")),

		RunnerDriver:      r.str("CAP_RUNNER_DRIVER", "docker"),
		RunnerDockerHost:  r.str("CAP_RUNNER_DOCKER_HOST", "tcp://dind:2376"),
		RunnerConcurrency: r.intVal("CAP_RUNNER_CONCURRENCY", 2),

		TestExamMinuteSeconds: r.intVal("CAP_TEST_EXAM_MINUTE_SECONDS", 60),
	}
	c.present = r.present
	c.SMTPEnabled = r.present["CAP_SMTP_HOST"] && strings.TrimSpace(c.SMTPHost) != ""
	if errs := r.errs; len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) validate() error {
	var errs []error
	add := func(v, env string) {
		errs = append(errs, fmt.Errorf("%s %s", env, v))
	}
	required := func(env, value string) {
		if c.IsProduction() && (strings.TrimSpace(value) == "" || !c.present[env]) {
			add("is required in production", env)
		}
	}

	switch c.Env {
	case "local", "test", "development", "production":
	default:
		add(`must be one of local, test, development, production`, "CAP_ENV")
	}
	if c.HTTPPort < 1 || c.HTTPPort > 65535 {
		add("must be between 1 and 65535", "CAP_HTTP_PORT")
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		add("must be one of debug, info, warn, error", "CAP_LOG_LEVEL")
	}

	required("CAP_DATABASE_URL", c.DatabaseURL.Reveal())
	required("CAP_S3_ENDPOINT", c.S3Endpoint)
	required("CAP_S3_ACCESS_KEY", c.S3AccessKey.Reveal())
	required("CAP_S3_SECRET_KEY", c.S3SecretKey.Reveal())
	required("CAP_JWT_SECRET", c.JWTSecret.Reveal())
	required("CAP_GOOGLE_CLIENT_ID", c.GoogleClientID)
	required("CAP_GOOGLE_CLIENT_SECRET", c.GoogleClientSecret.Reveal())

	if len(c.JWTSecret.Reveal()) < 32 {
		add("must be at least 32 bytes", "CAP_JWT_SECRET")
	}
	if c.MediaMaxBytes < 1 || c.MediaMaxBytes > 10*1024*1024 {
		add("must be between 1 and 10485760 bytes", "CAP_MEDIA_MAX_BYTES")
	}
	if c.MediaEnabled && c.MediaMaxBytes > 2097152 {
		// The documented media limit is 2 MiB; allowing more would rewrite the contract.
		add("must be 2097152 or less when CAP_MEDIA_ENABLED=true", "CAP_MEDIA_MAX_BYTES")
	}

	for _, item := range []struct{ env, value string }{
		{"CAP_S3_ENDPOINT", c.S3Endpoint},
		{"CAP_S3_PUBLIC_ORIGIN", c.S3PublicOrigin},
		{"CAP_APP_PUBLIC_ORIGIN", c.AppPublicOrigin},
		{"CAP_GOOGLE_REDIRECT_URL", c.GoogleRedirectURL},
		{"CAP_PORTAL_GOOGLE_REDIRECT_URL", c.PortalGoogleRedirectURL},
		{"CAP_OIDC_ISSUER", c.OIDCIssuer},
	} {
		if item.value == "" {
			continue
		}
		u, err := url.Parse(item.value)
		if err != nil || u.Scheme == "" || u.Host == "" {
			add("must be an absolute URL", item.env)
		}
	}

	c.AppPublicOrigin = strings.TrimRight(c.AppPublicOrigin, "/")
	c.S3PublicOrigin = strings.TrimRight(c.S3PublicOrigin, "/")
	if c.IsProduction() {
		if u, err := url.Parse(c.AppPublicOrigin); err != nil || u.Scheme != "https" {
			add("must use https in production", "CAP_APP_PUBLIC_ORIGIN")
		}
		if u, err := url.Parse(c.GoogleRedirectURL); err != nil || u.Scheme != "https" {
			add("must use https in production", "CAP_GOOGLE_REDIRECT_URL")
		}
		if u, err := url.Parse(c.PortalGoogleRedirectURL); err != nil || u.Scheme != "https" {
			add("must use https in production", "CAP_PORTAL_GOOGLE_REDIRECT_URL")
		}
	}

	for _, raw := range c.TrustedProxyCIDRs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		_, ipnet, err := net.ParseCIDR(raw)
		if err != nil {
			// Accept bare IPs by widening them to a single-host mask.
			ip := net.ParseIP(raw)
			if ip == nil {
				add("contains an invalid CIDR: "+raw, "CAP_TRUSTED_PROXY_CIDRS")
				continue
			}
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			ipnet = &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}
		}
		c.TrustedProxies = append(c.TrustedProxies, ipnet)
	}
	if len(c.TrustedProxies) == 0 {
		add("must contain at least one CIDR", "CAP_TRUSTED_PROXY_CIDRS")
	}

	if c.BootstrapSuperAdminEmail != "" {
		email := strings.ToLower(strings.TrimSpace(c.BootstrapSuperAdminEmail))
		if _, err := mail.ParseAddress(email); err != nil {
			add("must be a valid email", "CAP_BOOTSTRAP_SUPER_ADMIN_EMAIL")
		}
		c.BootstrapSuperAdminEmail = email
	}

	if c.Env != "test" {
		if c.TestRefreshReuseGrace > 0 {
			add("is only allowed when CAP_ENV=test", "CAP_TEST_REFRESH_REUSE_GRACE")
		}
		if c.TestAuthRateLimitPerMin > 0 {
			add("is only allowed when CAP_ENV=test", "CAP_TEST_AUTH_RATE_LIMIT_PER_MIN")
		}
	}
	if c.TestExamMinuteSeconds != 60 && c.Env != "test" {
		add("may differ from 60 only when CAP_ENV=test", "CAP_TEST_EXAM_MINUTE_SECONDS")
	}

	switch c.SMTPTLSMode {
	case "none", "starttls", "tls":
	default:
		add("must be one of none, starttls, tls", "CAP_SMTP_TLS_MODE")
	}
	if c.IsProduction() && c.SMTPTLSMode != "starttls" && c.SMTPTLSMode != "tls" {
		add("must be starttls or tls in production", "CAP_SMTP_TLS_MODE")
	}
	if c.SMTPPort < 1 || c.SMTPPort > 65535 {
		add("must be between 1 and 65535", "CAP_SMTP_PORT")
	}
	if (c.SMTPUsername == "") != (c.SMTPAuthSecret.Reveal() == "") {
		add("CAP_SMTP_USERNAME and CAP_SMTP_AUTH_SECRET must be set together", "CAP_SMTP_USERNAME")
	}

	if c.HRISWebhookURL != "" {
		u, err := url.Parse(c.HRISWebhookURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			add("must be an absolute URL", "CAP_HRIS_WEBHOOK_URL")
		} else if c.IsProduction() && u.Scheme != "https" {
			add("must use https in production", "CAP_HRIS_WEBHOOK_URL")
		}
		if c.HRISWebhookSecret.Reveal() == "" {
			add("is required when CAP_HRIS_WEBHOOK_URL is set", "CAP_HRIS_WEBHOOK_SECRET")
		}
	}

	if c.RunnerDriver != "docker" {
		add(`must be "docker"; the kubernetes driver is deferred`, "CAP_RUNNER_DRIVER")
	}
	if c.RunnerConcurrency < 1 || c.RunnerConcurrency > 16 {
		add("must be between 1 and 16", "CAP_RUNNER_CONCURRENCY")
	}

	if len(errs) > 0 {
		return fmt.Errorf("invalid configuration:\n  %w", errors.Join(errs...))
	}
	return nil
}

type reader struct {
	get     lookupFunc
	errs    []error
	present map[string]bool
}

func (r *reader) str(key, def string) string {
	if v, ok := r.get(key); ok {
		if r.present == nil {
			r.present = make(map[string]bool)
		}
		r.present[key] = true
		return strings.TrimSpace(v)
	}
	return def
}

func (r *reader) intVal(key string, def int) int {
	raw, ok := r.get(key)
	if !ok || strings.TrimSpace(raw) == "" {
		if ok {
			r.mark(key)
		}
		return def
	}
	r.mark(key)
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s must be an integer", key))
		return def
	}
	return n
}

func (r *reader) int64Val(key string, def int64) int64 {
	raw, ok := r.get(key)
	if !ok || strings.TrimSpace(raw) == "" {
		if ok {
			r.mark(key)
		}
		return def
	}
	r.mark(key)
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s must be an integer", key))
		return def
	}
	return n
}

func (r *reader) boolVal(key string, def bool) bool {
	raw, ok := r.get(key)
	if !ok || strings.TrimSpace(raw) == "" {
		if ok {
			r.mark(key)
		}
		return def
	}
	r.mark(key)
	b, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s must be a boolean", key))
		return def
	}
	return b
}

func (r *reader) durationSec(key string, def time.Duration) time.Duration {
	n := r.intVal(key, int(def/time.Second))
	return time.Duration(n) * time.Second
}

func (r *reader) mark(key string) {
	if r.present == nil {
		r.present = make(map[string]bool)
	}
	r.present[key] = true
}

func (r *reader) csv(key, def string) []string {
	raw := r.str(key, def)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}
