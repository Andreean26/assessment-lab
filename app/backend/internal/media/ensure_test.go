package media

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

type fakeBucket struct {
	headErr     error
	createErr   error
	headCalls   int
	createCalls int
}

func (f *fakeBucket) HeadBucket(context.Context) error {
	f.headCalls++
	return f.headErr
}

func (f *fakeBucket) CreateBucket(context.Context) error {
	f.createCalls++
	return f.createErr
}

func apiError(code string) error { return &smithy.GenericAPIError{Code: code} }

func TestEnsureBucket(t *testing.T) {
	cases := []struct {
		name        string
		headErr     error
		createErr   error
		wantCreated bool
		wantErr     bool
		wantCreate  bool
	}{
		{"exists", nil, nil, false, false, false},
		{"missing then created", apiError("NotFound"), nil, true, false, true},
		{"missing then raced", apiError("NoSuchBucket"), apiError("BucketAlreadyOwnedByYou"), true, false, true},
		{"missing then banned", apiError("NotFound"), apiError("BucketAlreadyExists"), true, false, true},
		{"head forbidden", apiError("Forbidden"), nil, false, true, false},
		{"create failed", apiError("NotFound"), apiError("AccessDenied"), false, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeBucket{headErr: tc.headErr, createErr: tc.createErr}
			created, err := EnsureBucket(context.Background(), f)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if created != tc.wantCreated {
				t.Fatalf("created = %v, want %v", created, tc.wantCreated)
			}
			if (f.createCalls > 0) != tc.wantCreate {
				t.Fatalf("createCalls = %d, wantCreate %v", f.createCalls, tc.wantCreate)
			}
		})
	}
}

func TestIsBucketNotFound(t *testing.T) {
	if !IsBucketNotFound(apiError("NotFound")) || !IsBucketNotFound(apiError("NoSuchBucket")) {
		t.Fatal("expected API codes to map to not found")
	}
	httpErr := &smithyhttp.ResponseError{
		Response: &smithyhttp.Response{Response: &http.Response{StatusCode: http.StatusNotFound}},
		Err:      errors.New("not found"),
	}
	if !IsBucketNotFound(httpErr) {
		t.Fatal("expected HTTP 404 to map to not found")
	}
	if IsBucketNotFound(apiError("Forbidden")) || IsBucketNotFound(nil) {
		t.Fatal("non-404 errors must not map to not found")
	}
}

func TestIsBucketAlreadyExists(t *testing.T) {
	if !IsBucketAlreadyExists(apiError("BucketAlreadyOwnedByYou")) || !IsBucketAlreadyExists(apiError("BucketAlreadyExists")) {
		t.Fatal("expected create races to be treated as success")
	}
	if IsBucketAlreadyExists(apiError("AccessDenied")) || IsBucketAlreadyExists(nil) {
		t.Fatal("unrelated errors must not be swallowed")
	}
}
