package storage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
)

func TestS3Presigner_PresignGetObject_PathStyle(t *testing.T) {
	cfg := &config.Config{
		S3Endpoint:        "https://minio.example.com:9000",
		S3Region:          "us-east-1",
		S3Bucket:          "koda-api-releases",
		S3AccessKeyID:     "AKIAIOSFODNN7EXAMPLE",
		S3SecretAccessKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		S3UsePathStyle:    true,
		S3PresignExpiry:   15 * time.Minute,
	}

	p := NewS3Presigner(cfg).(*S3Presigner)
	p.nowFunc = func() time.Time {
		return time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	}

	signed, err := p.PresignGetObject(context.Background(), "releases/v1.1.10/Koda-API-Setup-1.1.10.exe", 15*time.Minute)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	u, err := url.Parse(signed)
	if err != nil {
		t.Fatalf("failed to parse presigned url: %v", err)
	}

	if u.Host != "minio.example.com:9000" {
		t.Errorf("unexpected host: %s", u.Host)
	}
	if u.Path != "/koda-api-releases/releases/v1.1.10/Koda-API-Setup-1.1.10.exe" {
		t.Errorf("unexpected path: %s", u.Path)
	}

	q := u.Query()
	if q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" {
		t.Errorf("unexpected algorithm: %s", q.Get("X-Amz-Algorithm"))
	}
	if q.Get("X-Amz-Credential") != "AKIAIOSFODNN7EXAMPLE/20261202/us-east-1/s3/aws4_request" {
		t.Errorf("unexpected credential: %s", q.Get("X-Amz-Credential"))
	}
	if q.Get("X-Amz-Expires") != "900" {
		t.Errorf("unexpected expires: %s", q.Get("X-Amz-Expires"))
	}
	if q.Get("X-Amz-Signature") == "" {
		t.Errorf("expected non-empty signature")
	}
}

func TestS3Presigner_ResolveDownloadURL(t *testing.T) {
	cfg := &config.Config{
		S3Endpoint:        "https://r2.example.com",
		S3Region:          "auto",
		S3Bucket:          "koda-api-releases",
		S3AccessKeyID:     "test-key",
		S3SecretAccessKey: "test-secret",
		S3UsePathStyle:    true,
		S3PresignExpiry:   10 * time.Minute,
	}

	p := NewS3Presigner(cfg)

	// 1. Relative S3 key -> presigned
	res, err := p.ResolveDownloadURL(context.Background(), "releases/1.1.10/koda-api.deb", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "X-Amz-Signature=") || !strings.Contains(res, "/koda-api-releases/releases/1.1.10/koda-api.deb") {
		t.Errorf("expected presigned url for relative key, got %s", res)
	}

	// 2. s3:// URI -> presigned
	res, err = p.ResolveDownloadURL(context.Background(), "s3://custom-bucket/v1.1.10/app.dmg", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "X-Amz-Signature=") || !strings.Contains(res, "/custom-bucket/v1.1.10/app.dmg") {
		t.Errorf("expected presigned url for s3:// URI, got %s", res)
	}

	// 3. External URL -> passed through unchanged
	ext := "https://github.com/kodahq-cloud/api/releases/download/v1.1.10/Koda API.exe"
	res, err = p.ResolveDownloadURL(context.Background(), ext, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res != ext {
		t.Errorf("expected external url unchanged, got %s", res)
	}
}

func TestS3Presigner_DeleteObject(t *testing.T) {
	var gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	p := NewS3Presigner(&config.Config{
		S3Endpoint:        srv.URL,
		S3Region:          "auto",
		S3Bucket:          "koda-releases",
		S3AccessKeyID:     "AKIA_TEST",
		S3SecretAccessKey: "SECRET_TEST",
		S3UsePathStyle:    true,
	})

	if err := p.DeleteObject(context.Background(), "releases/0.1.1/koda-api.exe"); err != nil {
		t.Fatalf("DeleteObject failed: %v", err)
	}
	if gotMethod != http.MethodDelete {
		t.Errorf("expected DELETE method, got %s", gotMethod)
	}
	if gotPath != "/koda-releases/releases/0.1.1/koda-api.exe" {
		t.Errorf("expected path /koda-releases/releases/0.1.1/koda-api.exe, got %s", gotPath)
	}
}
