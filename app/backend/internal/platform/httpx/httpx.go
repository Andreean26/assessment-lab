// Package httpx contains shared HTTP encoding and decoding helpers.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/gorilla/mux"

	"assessmentlab/internal/platform/problem"
)

// DecodeJSON strictly decodes one JSON object: unknown fields, trailing data,
// and oversized bodies are MALFORMED_REQUEST.
func DecodeJSON(r *http.Request, dst any) *problem.Error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return problem.New(problem.CodeMalformedRequest, "request body is too large")
		}
		if errors.Is(err, io.EOF) {
			return problem.New(problem.CodeMalformedRequest, "request body is required")
		}
		return problem.New(problem.CodeMalformedRequest, "request body must be one valid JSON object")
	}
	if dec.More() {
		return problem.New(problem.CodeMalformedRequest, "request body must contain exactly one JSON object")
	}
	return nil
}

// WriteJSON renders a JSON response.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

// NoContent writes 204.
func NoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// PathUUID reads a mux path variable as a UUID.
func PathUUID(r *http.Request, name string) (uuid.UUID, *problem.Error) {
	raw := strings.TrimSpace(mux.Vars(r)[name])
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, problem.New(problem.CodeMalformedRequest, name+" must be a valid UUID")
	}
	return id, nil
}

// ValidationError builds the 422 VALIDATION_FAILED problem.
func ValidationError(errs ...problem.FieldError) *problem.Error {
	return problem.New(problem.CodeValidationFailed, "Validation failed").WithErrors(errs...)
}

// PageMeta is the standard pagination envelope member.
type PageMeta struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	TotalItems int64 `json:"total_items"`
	TotalPages int   `json:"total_pages"`
}

// Meta computes total pages from a total row count.
func Meta(page, pageSize int, total int64) PageMeta {
	pages := 0
	if pageSize > 0 && total > 0 {
		pages = int((total + int64(pageSize) - 1) / int64(pageSize))
	}
	return PageMeta{Page: page, PageSize: pageSize, TotalItems: total, TotalPages: pages}
}

// List is the standard {"data": [...], "meta": {...}} envelope.
type List[T any] struct {
	Data []T      `json:"data"`
	Meta PageMeta `json:"meta"`
}
