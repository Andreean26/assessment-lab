package media

import (
	"context"
	"errors"
	"net/http"

	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// BucketEnsurer is the subset of Storage used by EnsureBucket. It is a narrow
// interface so the startup decision can be unit tested without S3.
type BucketEnsurer interface {
	HeadBucket(ctx context.Context) error
	CreateBucket(ctx context.Context) error
}

// EnsureBucket makes the configured media bucket exist. The bool reports
// whether CreateBucket ran successfully (the bucket was absent).
func EnsureBucket(ctx context.Context, st BucketEnsurer) (created bool, err error) {
	if err := st.HeadBucket(ctx); err == nil {
		return false, nil
	} else if !IsBucketNotFound(err) {
		return false, err
	}
	if err := st.CreateBucket(ctx); err != nil {
		if IsBucketAlreadyExists(err) {
			return true, nil
		}
		return false, err
	}
	return true, nil
}

// IsBucketNotFound recognises HeadBucket 404 responses across S3 and
// S3-compatible providers.
func IsBucketNotFound(err error) bool {
	if err == nil {
		return false
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NotFound", "NoSuchBucket", "404", "NotFoundError":
			return true
		}
	}
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound {
		return true
	}
	return false
}

// IsBucketAlreadyExists treats both documented create races as success.
func IsBucketAlreadyExists(err error) bool {
	if err == nil {
		return false
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "BucketAlreadyOwnedByYou", "BucketAlreadyExists":
			return true
		}
	}
	return false
}
