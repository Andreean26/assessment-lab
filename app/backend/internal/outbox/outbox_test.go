package outbox

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

func TestSignature(t *testing.T) {
	got := Signature("secret", 1700000000, []byte(`{"a":1}`))
	if len(got) != 64 {
		t.Fatalf("signature length = %d", len(got))
	}
	if got != Signature("secret", 1700000000, []byte(`{"a":1}`)) {
		t.Fatal("signature is not deterministic")
	}
	if got == Signature("other", 1700000000, []byte(`{"a":1}`)) {
		t.Fatal("secret must change the signature")
	}
	if got == Signature("secret", 1700000001, []byte(`{"a":1}`)) {
		t.Fatal("timestamp must change the signature")
	}
}

func TestBackoff(t *testing.T) {
	cases := map[int]time.Duration{
		1: 30 * time.Second,
		2: 60 * time.Second,
		3: 120 * time.Second,
		9: time.Hour,
	}
	for attempt, want := range cases {
		if got := Backoff(attempt); got != want {
			t.Fatalf("Backoff(%d) = %s, want %s", attempt, got, want)
		}
	}
}

func TestSendHRISSignatureHeaderAndNoRedirect(t *testing.T) {
	var followed int
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		followed++
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	var gotSignature, gotMessageID string
	var gotBody []byte
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSignature = r.Header.Get("X-CAP-Signature")
		gotMessageID = r.Header.Get("X-CAP-Message-Id")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer hook.Close()

	svc := NewService(NewRepository(nil), Config{HRISURL: hook.URL, HRISSecret: "s3cret"}, zap.NewNop(), nil)
	msg := Message{ID: uuid.MustParse("01929b10-0000-7000-8000-00000000c001"), Payload: []byte(`{"group_id":"01929b10-0000-7000-8000-00000000c002","results":[]}`)}
	if err := svc.sendHRIS(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if gotMessageID != msg.ID.String() {
		t.Fatalf("message id header = %q", gotMessageID)
	}
	if !strings.HasPrefix(gotSignature, "t=") || !strings.Contains(gotSignature, ",v1=") {
		t.Fatalf("signature header = %q, want t=<unix>,v1=<hex>", gotSignature)
	}
	parts := strings.SplitN(strings.TrimPrefix(gotSignature, "t="), ",v1=", 2)
	ts, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		t.Fatalf("timestamp in signature = %q: %v", parts[0], err)
	}
	if want := Signature("s3cret", ts, gotBody); parts[1] != want {
		t.Fatalf("signature = %q, want %q", parts[1], want)
	}

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redirector.Close()
	svc = NewService(NewRepository(nil), Config{HRISURL: redirector.URL, HRISSecret: "s3cret"}, zap.NewNop(), nil)
	if err := svc.sendHRIS(context.Background(), msg); err == nil {
		t.Fatal("expected redirect delivery to fail")
	}
	if followed != 0 {
		t.Fatalf("redirect was followed %d times", followed)
	}
}
