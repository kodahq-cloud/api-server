package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/service"
)

type mockReleaseRepo struct {
	latestRelease   *domain.AppRelease
	releaseByVer    *domain.AppRelease
	releases        []*domain.AppRelease
	incrementCalled bool
}

func (m *mockReleaseRepo) GetLatestRelease(ctx context.Context) (*domain.AppRelease, error) {
	return m.latestRelease, nil
}

func (m *mockReleaseRepo) GetReleaseByVersion(ctx context.Context, version string) (*domain.AppRelease, error) {
	return m.releaseByVer, nil
}

func (m *mockReleaseRepo) ListReleases(ctx context.Context, platform *domain.ReleasePlatform) ([]*domain.AppRelease, error) {
	return m.releases, nil
}

func (m *mockReleaseRepo) GetDownloadsByReleaseID(ctx context.Context, releaseID string) ([]domain.AppReleaseDownload, error) {
	return m.latestRelease.Downloads, nil
}

func (m *mockReleaseRepo) IncrementDownloadCount(ctx context.Context, downloadID string) error {
	m.incrementCalled = true
	return nil
}

func (m *mockReleaseRepo) PublishRelease(ctx context.Context, rel *domain.AppRelease, downloads []domain.AppReleaseDownload) (*domain.AppRelease, error) {
	rel.ID = "rel-published"
	rel.Downloads = downloads
	return rel, nil
}

func TestReleaseService_GetLatestRelease(t *testing.T) {
	mockRel := &domain.AppRelease{
		ID:         "rel-1",
		Version:    "1.1.10",
		Title:      "Koda API v1.1.10",
		Changelog:  "Test changelog",
		IsLatest:   true,
		Status:     "published",
		ReleasedAt: time.Now(),
		Downloads: []domain.AppReleaseDownload{
			{
				ID:            "dl-1",
				Platform:      domain.PlatformWindows,
				Arch:          domain.ArchX64,
				PackageType:   domain.PackageTypeExe,
				FileName:      "Koda-API-Setup-1.1.10.exe",
				DownloadURL:   "https://example.com/dl.exe",
				FileSizeBytes: 68000000,
			},
		},
	}

	repo := &mockReleaseRepo{latestRelease: mockRel}
	svc := service.NewReleaseService(repo, nil)

	resp, err := svc.GetLatestRelease(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if resp.Version != "1.1.10" {
		t.Errorf("expected version 1.1.10, got %s", resp.Version)
	}

	if len(resp.Platforms[domain.PlatformWindows]) != 1 {
		t.Errorf("expected 1 windows download, got %d", len(resp.Platforms[domain.PlatformWindows]))
	}
}
