package portal

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"assessmentlab/internal/auth"
)

func TestDenyRedirectShape(t *testing.T) {
	s := &Service{opts: Options{AppOrigin: "http://app.local", SecureCookies: false}}
	res, perr := s.deny(context.Background(), Meta{}, "candidate@example.com", "no_published_group", nil)
	if perr != nil {
		t.Fatalf("deny returned an error: %v", perr)
	}
	if res.Redirect != "http://app.local/portal/denied?error=EXAM_NOT_ELIGIBLE" {
		t.Fatalf("redirect = %q", res.Redirect)
	}
	if len(res.Cookies) != 1 || res.Cookies[0].Name != "cap_portal_oauth" {
		t.Fatalf("cookies = %+v", res.Cookies)
	}
}

func TestPortalAndBackOfficeTokensAreIsolated(t *testing.T) {
	portalMgr := NewTokenManager(strings.Repeat("s", 32), "http://app.local")
	backMgr := auth.NewTokenManager(strings.Repeat("s", 32), "http://app.local")
	raw, _, err := portalMgr.Sign(uuid.New(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if _, perr := backMgr.Parse(raw); perr == nil {
		t.Fatal("Back Office accepted a portal token")
	}
	backRaw, _, err := backMgr.Sign(uuid.New(), uuid.New(), "ADMIN")
	if err != nil {
		t.Fatal(err)
	}
	if _, perr := portalMgr.Parse(backRaw); perr == nil {
		t.Fatal("portal accepted a Back Office token")
	}
}
