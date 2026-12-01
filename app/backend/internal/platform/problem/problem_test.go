package problem

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"assessmentlab/internal/platform/reqctx"
)

func TestCatalogHas61Codes(t *testing.T) {
	codes := AllCodes()
	if len(codes) != 61 {
		t.Fatalf("catalog has %d codes, want 61", len(codes))
	}
	seen := map[Code]bool{}
	for _, c := range codes {
		if seen[c] {
			t.Fatalf("duplicate code %s", c)
		}
		seen[c] = true
		if !c.Valid() {
			t.Fatalf("code %s has no HTTP status", c)
		}
	}
}

func TestWriteIncludesRequestIDAndOptionalFields(t *testing.T) {
	req := httptest.NewRequest("GET", "/api/v1/candidates/1", nil)
	req = req.WithContext(reqctx.WithRequestID(req.Context(), "req-123"))
	rec := httptest.NewRecorder()

	Write(rec, req, New(CodeValidationFailed, "Validation failed").
		WithErrors(FieldError{Field: "email", Code: "INVALID_EMAIL", Message: "bad"}).
		WithOffendingIDs("id-1"))

	if rec.Code != 422 {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("content type = %q", got)
	}
	var body Details
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Type != "about:blank" || body.Code != CodeValidationFailed {
		t.Fatalf("unexpected body: %+v", body)
	}
	if body.RequestID != "req-123" {
		t.Fatalf("request_id = %q", body.RequestID)
	}
	if len(body.Errors) != 1 || len(body.OffendingIDs) != 1 {
		t.Fatalf("optional members missing: %+v", body)
	}
}

func TestOptionalFieldsOmitted(t *testing.T) {
	req := httptest.NewRequest("GET", "/api/v1/x", nil)
	rec := httptest.NewRecorder()
	Write(rec, req, New(CodeNotFound, "missing"))

	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["errors"]; ok {
		t.Fatal("errors must be omitted when empty")
	}
	if _, ok := raw["offending_ids"]; ok {
		t.Fatal("offending_ids must be omitted when empty")
	}
	if raw["request_id"] == nil || raw["request_id"] == "" {
		t.Fatal("request_id is required even without middleware")
	}
}

func TestInternalErrorHidesDetail(t *testing.T) {
	req := httptest.NewRequest("GET", "/api/v1/x", nil)
	rec := httptest.NewRecorder()
	Write(rec, req, New(CodeInternal, "database password leaked here"))

	if rec.Code != 500 {
		t.Fatalf("status = %d", rec.Code)
	}
	var body Details
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Detail == "database password leaked here" {
		t.Fatal("internal detail leaked to client")
	}
}

func TestStatusMapping(t *testing.T) {
	if HTTPStatus(CodeMethodNotAllowed) != 405 || HTTPStatus(CodeRateLimited) != 429 || HTTPStatus(CodeMediaTooLarge) != 413 {
		t.Fatal("status mapping is wrong")
	}
}
