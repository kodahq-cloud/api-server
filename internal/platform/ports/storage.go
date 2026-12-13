package ports

import (
	"context"
	"time"
)

// ObjectStorage provides presigned URL generation for S3-compatible object storage.
type ObjectStorage interface {
	IsConfigured() bool
	PresignGetObject(ctx context.Context, objectKey string, expiry time.Duration) (string, error)
	ResolveDownloadURL(ctx context.Context, rawURL string, expiry time.Duration) (string, error)
	DeleteObject(ctx context.Context, rawURL string) error
}
