package groups

import (
	"testing"
	"time"

	"assessmentlab/internal/platform/problem"
)

func TestPhaseFor(t *testing.T) {
	start := time.Date(2026, 11, 2, 2, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	if p := PhaseFor("DRAFT", &start, &end, start); p != nil {
		t.Fatal("draft must not have a phase")
	}
	if p := PhaseFor("PUBLISHED", &start, &end, start.Add(-time.Minute)); p == nil || *p != "UPCOMING" {
		t.Fatal("expected UPCOMING")
	}
	if p := PhaseFor("PUBLISHED", &start, &end, start); p == nil || *p != "ONGOING" {
		t.Fatal("expected ONGOING")
	}
	if p := PhaseFor("PUBLISHED", &start, &end, end); p == nil || *p != "ENDED" {
		t.Fatal("expected ENDED")
	}
	if p := PhaseFor("ARCHIVED", &start, &end, end.Add(time.Hour)); p != nil {
		t.Fatal("archived must not have a phase")
	}
}

func TestOperationMatrix(t *testing.T) {
	type cell struct {
		op    Operation
		state string // DRAFT, UPCOMING, ONGOING, ENDED, ARCHIVED
		want  problem.Code
	}
	const (
		draft      = "DRAFT"
		upcoming   = "UPCOMING"
		ongoing    = "ONGOING"
		ended      = "ENDED"
		archived   = "ARCHIVED"
		allowed    = problem.Code("")
		notAllowed = problem.CodeGroupOperationNotAllowed
		badState   = problem.CodeGroupInvalidTransition
	)
	cells := []cell{
		{OpEditName, draft, allowed}, {OpEditName, upcoming, allowed}, {OpEditName, ongoing, notAllowed}, {OpEditName, ended, notAllowed}, {OpEditName, archived, notAllowed},
		{OpEditDescription, draft, allowed}, {OpEditDescription, upcoming, allowed}, {OpEditDescription, ongoing, allowed}, {OpEditDescription, ended, notAllowed}, {OpEditDescription, archived, notAllowed},
		{OpChangeDivision, draft, allowed}, {OpChangeDivision, upcoming, notAllowed}, {OpChangeDivision, ongoing, notAllowed}, {OpChangeDivision, ended, notAllowed}, {OpChangeDivision, archived, notAllowed},
		{OpAddCandidate, draft, allowed}, {OpAddCandidate, upcoming, allowed}, {OpAddCandidate, ongoing, allowed}, {OpAddCandidate, ended, notAllowed}, {OpAddCandidate, archived, notAllowed},
		{OpRemoveCandidate, draft, allowed}, {OpRemoveCandidate, upcoming, allowed}, {OpRemoveCandidate, ongoing, notAllowed}, {OpRemoveCandidate, ended, notAllowed}, {OpRemoveCandidate, archived, notAllowed},
		{OpAddQuestion, draft, allowed}, {OpAddQuestion, upcoming, notAllowed}, {OpAddQuestion, ongoing, notAllowed}, {OpAddQuestion, ended, notAllowed}, {OpAddQuestion, archived, notAllowed},
		{OpRemoveQuestion, draft, allowed}, {OpRemoveQuestion, upcoming, notAllowed}, {OpRemoveQuestion, ongoing, notAllowed}, {OpRemoveQuestion, ended, notAllowed}, {OpRemoveQuestion, archived, notAllowed},
		{OpReorderQuestions, draft, allowed}, {OpReorderQuestions, upcoming, notAllowed}, {OpReorderQuestions, ongoing, notAllowed}, {OpReorderQuestions, ended, notAllowed}, {OpReorderQuestions, archived, notAllowed},
		{OpPublish, draft, allowed}, {OpPublish, upcoming, badState}, {OpPublish, ongoing, badState}, {OpPublish, ended, badState}, {OpPublish, archived, badState},
		{OpUnpublish, draft, badState}, {OpUnpublish, upcoming, allowed}, {OpUnpublish, ongoing, badState}, {OpUnpublish, ended, badState}, {OpUnpublish, archived, badState},
		{OpClose, draft, badState}, {OpClose, upcoming, badState}, {OpClose, ongoing, allowed}, {OpClose, ended, badState}, {OpClose, archived, badState},
		{OpArchive, draft, badState}, {OpArchive, upcoming, allowed}, {OpArchive, ongoing, badState}, {OpArchive, ended, allowed}, {OpArchive, archived, badState},
		{OpSoftDelete, draft, allowed}, {OpSoftDelete, upcoming, notAllowed}, {OpSoftDelete, ongoing, notAllowed}, {OpSoftDelete, ended, notAllowed}, {OpSoftDelete, archived, notAllowed},
	}
	for _, c := range cells {
		status := "PUBLISHED"
		var phase *string
		switch c.state {
		case "DRAFT":
			status = "DRAFT"
		case "ARCHIVED":
			status = "ARCHIVED"
		default:
			phase = &c.state
		}
		perr := CheckOperation(c.op, status, phase)
		if c.want == allowed {
			if perr != nil {
				t.Errorf("op=%d state=%s: expected allowed, got %s", c.op, c.state, perr.Code)
			}
			continue
		}
		if perr == nil {
			t.Errorf("op=%d state=%s: expected %s, got allowed", c.op, c.state, c.want)
			continue
		}
		if perr.Code != c.want {
			t.Errorf("op=%d state=%s: got %s, want %s", c.op, c.state, perr.Code, c.want)
		}
	}
}
