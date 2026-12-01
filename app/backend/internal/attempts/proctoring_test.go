package attempts

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"assessmentlab/internal/platform/problem"
)

func validProctoringWindow() (time.Time, time.Time) {
	now := time.Now().UTC()
	return now.Add(-time.Minute), now.Add(time.Minute)
}

func v7Event(t *testing.T) ProctoringEventInput {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	return ProctoringEventInput{
		ID: id, EventType: "TAB_HIDDEN", OccurredAt: time.Now().UTC(),
		Details: []byte(`{"duration_ms":4200}`),
	}
}

func TestProctoringEventNilIDIsRejected(t *testing.T) {
	ev := v7Event(t)
	ev.ID = uuid.Nil
	low, high := validProctoringWindow()
	_, perr := validateProctoringEvents([]ProctoringEventInput{ev}, low, high)
	if perr == nil || perr.Code != problem.CodeValidationFailed {
		t.Fatalf("problem = %v, want VALIDATION_FAILED", perr)
	}
}

func TestProctoringEventV4IDIsRejected(t *testing.T) {
	ev := v7Event(t)
	ev.ID = uuid.New() // version 4
	if got := ev.ID.Version(); got != 4 {
		t.Fatalf("fixture version = %d, want 4", got)
	}
	low, high := validProctoringWindow()
	_, perr := validateProctoringEvents([]ProctoringEventInput{ev}, low, high)
	if perr == nil || perr.Code != problem.CodeValidationFailed {
		t.Fatalf("problem = %v, want VALIDATION_FAILED", perr)
	}
}

func TestProctoringEventV7IDIsAccepted(t *testing.T) {
	ev := v7Event(t)
	if got := ev.ID.Version(); got != 7 {
		t.Fatalf("fixture version = %d, want 7", got)
	}
	low, high := validProctoringWindow()
	unique, perr := validateProctoringEvents([]ProctoringEventInput{ev}, low, high)
	if perr != nil {
		t.Fatalf("validation error: %v", perr)
	}
	if len(unique) != 1 || unique[0].ID != ev.ID {
		t.Fatalf("unique = %+v", unique)
	}
	if string(unique[0].Details) != `{"duration_ms":4200}` {
		t.Fatalf("details = %s", unique[0].Details)
	}
}

func TestProctoringDuplicateIDWithinBatchIsDeduped(t *testing.T) {
	first := v7Event(t)
	second := first
	second.Details = []byte(`{"duration_ms":9999}`)
	low, high := validProctoringWindow()
	unique, perr := validateProctoringEvents([]ProctoringEventInput{first, second}, low, high)
	if perr != nil {
		t.Fatalf("validation error: %v", perr)
	}
	if len(unique) != 1 {
		t.Fatalf("unique length = %d, want 1", len(unique))
	}
	if unique[0].ID != first.ID || string(unique[0].Details) != `{"duration_ms":4200}` {
		t.Fatalf("dedupe kept %+v, want the first occurrence", unique[0])
	}
}
