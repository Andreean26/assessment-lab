// Package logging builds the JSON zap logger with central redaction.
package logging

import (
	"os"
	"strings"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"assessmentlab/internal/platform/pii"
)

// New returns a JSON logger at the requested level. All fields pass through
// the redacting core before encoding.
func New(level string) (*zap.Logger, error) {
	lvl := zapcore.InfoLevel
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		return nil, err
	}
	encCfg := zapcore.EncoderConfig{
		TimeKey:        "ts",
		LevelKey:       "level",
		NameKey:        "logger",
		CallerKey:      "caller",
		MessageKey:     "msg",
		StacktraceKey:  "stack",
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.LowercaseLevelEncoder,
		EncodeTime:     zapcore.RFC3339NanoTimeEncoder,
		EncodeDuration: zapcore.MillisDurationEncoder,
		EncodeCaller:   zapcore.ShortCallerEncoder,
	}
	core := zapcore.NewCore(zapcore.NewJSONEncoder(encCfg), zapcore.Lock(zapcore.AddSync(os.Stderr)), lvl)
	return zap.New(&redactCore{Core: core}, zap.AddCaller()), nil
}

// redactCore masks sensitive field values before they reach the encoder.
type redactCore struct{ zapcore.Core }

func (c *redactCore) With(fields []zapcore.Field) zapcore.Core {
	return &redactCore{Core: c.Core.With(RedactFields(fields))}
}

func (c *redactCore) Check(ent zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(ent.Level) {
		return ce.AddCore(ent, c)
	}
	return ce
}

func (c *redactCore) Write(ent zapcore.Entry, fields []zapcore.Field) error {
	return c.Core.Write(ent, RedactFields(fields))
}

// RedactFields returns a copy with sensitive keys masked. It never mutates the
// caller's slice.
func RedactFields(fields []zapcore.Field) []zapcore.Field {
	if len(fields) == 0 {
		return fields
	}
	out := make([]zapcore.Field, len(fields))
	copy(out, fields)
	for i := range out {
		key := strings.ToLower(out[i].Key)
		switch {
		case isCredentialKey(key):
			out[i] = zap.String(out[i].Key, "[REDACTED]")
		case key == "email" || key == "actor_email" || key == "candidate_email":
			if out[i].Type == zapcore.StringType {
				out[i] = zap.String(out[i].Key, pii.MaskEmail(out[i].String))
			}
		case key == "phone" || key == "candidate_phone":
			if out[i].Type == zapcore.StringType {
				out[i] = zap.String(out[i].Key, pii.MaskPhone(out[i].String))
			}
		case key == "full_name" || key == "candidate_name":
			if out[i].Type == zapcore.StringType {
				out[i] = zap.String(out[i].Key, pii.MaskName(out[i].String))
			}
		case key == "notes":
			out[i] = zap.String(out[i].Key, "[REDACTED]")
		}
	}
	return out
}

func isCredentialKey(key string) bool {
	switch key {
	case "authorization", "cookie", "set-cookie", "token", "access_token", "refresh_token",
		"cap_rt", "cap_oauth", "password", "secret", "jwt", "jwt_secret", "code_verifier",
		"id_token", "state", "nonce", "client_secret", "s3_secret_key", "api_key":
		return true
	}
	return false
}
