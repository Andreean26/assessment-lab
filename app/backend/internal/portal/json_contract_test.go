package portal

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestMeJSONCarriesSessionCookieExpiry(t *testing.T) {
	mgr := NewTokenManager("0123456789abcdef0123456789abcdef", "http://app.local")
	candidateID := uuid.MustParse("01929b10-0000-7000-8000-000000000401")
	sessionID := uuid.MustParse("01929b10-0000-7000-8000-000000000901")
	token, expires, err := mgr.Sign(candidateID, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	session, perr := mgr.Parse(token)
	if perr != nil {
		t.Fatalf("parse token: %v", perr)
	}
	if session.ExpiresAt.IsZero() || session.ExpiresAt.Unix() != expires.Unix() {
		t.Fatalf("session expiry = %v, token expiry = %v", session.ExpiresAt, expires)
	}
	me := Me{
		CandidateID: candidateID, FullName: "Budi Santoso",
		Email: "budi.santoso@example.com", SessionExpiresAt: session.ExpiresAt,
	}
	raw, err := json.Marshal(me)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	want := []string{"candidate_id", "full_name", "email", "session_expires_at"}
	if len(obj) != len(want) {
		t.Fatalf("keys = %v", obj)
	}
	for _, key := range want {
		if _, ok := obj[key]; !ok {
			t.Fatalf("missing key %q in %v", key, obj)
		}
	}
	var got time.Time
	if err := json.Unmarshal(raw, &struct {
		SessionExpiresAt *time.Time `json:"session_expires_at"`
	}{SessionExpiresAt: &got}); err != nil {
		t.Fatal(err)
	}
	if got.IsZero() || got.Unix() != expires.Unix() {
		t.Fatalf("session_expires_at = %v, want %v", got, expires)
	}
}

func TestExamsJSONContract(t *testing.T) {
	groupID := uuid.MustParse("01929b10-0000-7000-8000-000000000801")
	sectionID := uuid.MustParse("01929b10-0000-7000-8000-000000000c01")
	now := time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC)
	start := now.Add(-time.Hour)
	end := now.Add(time.Hour)
	reason := "EXAM_AGREEMENT_REQUIRED"
	out := ExamsResponse{
		ServerNow: now,
		Data: []PortalExam{{
			GroupID: groupID, Name: "Backend Engineer", DivisionName: "Backend Engineering",
			StartAt: &start, EndAt: &end, Phase: "ONGOING", ProctoringLevel: "STANDARD",
			Agreement: AgreementState{RulesVersionHash: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"},
			Sections: []PortalSection{{
				SectionID: sectionID, Position: 1, Title: "Bagian A",
				QuestionsCount: 2, DurationMinutes: nil, EffectiveDurationSeconds: nil,
				CanStart: false, BlockedReason: &reason,
			}},
		}},
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	if len(obj) != 2 {
		t.Fatalf("top-level keys = %v, want data and server_now", obj)
	}
	if _, ok := obj["server_now"]; !ok {
		t.Fatalf("missing server_now in %v", obj)
	}
	groups := obj["data"].([]any)
	if len(groups) != 1 {
		t.Fatalf("data length = %d", len(groups))
	}
	group := groups[0].(map[string]any)
	for _, key := range []string{"group_id", "phase", "sections"} {
		if _, ok := group[key]; !ok {
			t.Fatalf("missing group key %q in %v", key, group)
		}
	}
	if _, ok := group["server_now"]; ok {
		t.Fatalf("server_now must be top-level, not inside a group")
	}
	if group["group_id"] != groupID.String() || group["phase"] != "ONGOING" {
		t.Fatalf("group = %#v", group)
	}
	section := group["sections"].([]any)[0].(map[string]any)
	for _, key := range []string{"can_start", "blocked_reason"} {
		if _, ok := section[key]; !ok {
			t.Fatalf("missing section key %q in %v", key, section)
		}
	}
	if section["can_start"] != false || section["blocked_reason"] != "EXAM_AGREEMENT_REQUIRED" {
		t.Fatalf("section = %#v", section)
	}
}
