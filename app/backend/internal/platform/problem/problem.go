// Package problem implements RFC 9457 Problem Details responses.
package problem

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"assessmentlab/internal/platform/reqctx"
)

// FieldError is one invalid request field.
type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Details is the wire representation. Optional members are omitted when empty.
type Details struct {
	Type         string       `json:"type"`
	Title        string       `json:"title"`
	Status       int          `json:"status"`
	Detail       string       `json:"detail"`
	Instance     string       `json:"instance,omitempty"`
	Code         Code         `json:"code"`
	RequestID    string       `json:"request_id"`
	Errors       []FieldError `json:"errors,omitempty"`
	OffendingIDs []string     `json:"offending_ids,omitempty"`
}

// Error is a domain error that carries a catalog code and optional field /
// bulk-operation detail. Handlers return it; Write renders it.
type Error struct {
	Code         Code
	Detail       string
	Errors       []FieldError
	OffendingIDs []string
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return string(e.Code) + ": " + e.Detail
	}
	return string(e.Code)
}

// New builds an error from a catalog code and human-readable detail.
func New(code Code, detail string) *Error {
	return &Error{Code: code, Detail: detail}
}

// WithErrors attaches per-field validation errors.
func (e *Error) WithErrors(errs ...FieldError) *Error {
	e.Errors = append(e.Errors, errs...)
	return e
}

// WithOffendingIDs attaches identifiers responsible for a bulk failure.
func (e *Error) WithOffendingIDs(ids ...string) *Error {
	e.OffendingIDs = append(e.OffendingIDs, ids...)
	return e
}

// AsError normalises any error into a *Error, logging unexpected causes as
// INTERNAL_ERROR without leaking their text to the client.
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	var p *Error
	if errors.As(err, &p) {
		return p
	}
	slog.Error("unhandled error", "error", err.Error())
	return New(CodeInternal, "an unexpected error occurred")
}

// Write renders the problem JSON response. It never includes internal detail
// for INTERNAL_ERROR.
func Write(w http.ResponseWriter, r *http.Request, err *Error) {
	if err == nil {
		err = New(CodeInternal, "an unexpected error occurred")
	}
	status := HTTPStatus(err.Code)
	detail := err.Detail
	if err.Code == CodeInternal {
		detail = "an unexpected error occurred"
	}
	if detail == "" {
		detail = http.StatusText(status)
	}
	d := Details{
		Type:         "about:blank",
		Title:        Title(err.Code),
		Status:       status,
		Detail:       detail,
		Code:         err.Code,
		RequestID:    reqctx.RequestID(r.Context()),
		Errors:       err.Errors,
		OffendingIDs: err.OffendingIDs,
	}
	if d.RequestID == "" {
		d.RequestID = "unknown"
	}
	if r.URL != nil {
		d.Instance = r.URL.Path
	}

	body, marshalErr := json.Marshal(d)
	if marshalErr != nil {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"type":"about:blank","title":"Internal Error","status":500,"detail":"an unexpected error occurred","code":"INTERNAL_ERROR","request_id":"unknown"}`))
		return
	}
	body = append(body, '\n')
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// WriteStatus writes a problem for a bare HTTP error such as 404/405.
func WriteStatus(w http.ResponseWriter, r *http.Request, code Code) {
	Write(w, r, New(code, ""))
}

// IsValidation reports whether err is a validation-shaped problem.
func IsValidation(err *Error) bool {
	if err == nil {
		return false
	}
	return err.Code == CodeValidationFailed || len(err.Errors) > 0
}

// CollectErrors joins multiple problems' field errors into one, preserving order.
func CollectErrors(errs []*Error) []FieldError {
	var out []FieldError
	for _, e := range errs {
		if e == nil {
			continue
		}
		out = append(out, e.Errors...)
	}
	return out
}

// NormalizeField lower-cases and trims a field name for consistent output.
func NormalizeField(field string) string {
	return strings.TrimSpace(field)
}
