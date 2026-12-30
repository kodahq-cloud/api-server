package grpc

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	pb "github.com/kodahq-cloud/proto/gen/go/platform/v1"
)

type mockReleaseServiceGRPC struct {
	latest      *domain.ReleaseDetailResponse
	tracked     string
	lastProduct string
}

func (m *mockReleaseServiceGRPC) GetLatestRelease(ctx context.Context, product string) (*domain.ReleaseDetailResponse, error) {
	m.lastProduct = product
	return m.latest, nil
}

func (m *mockReleaseServiceGRPC) GetReleaseByVersion(ctx context.Context, product, version string) (*domain.ReleaseDetailResponse, error) {
	return m.latest, nil
}

func (m *mockReleaseServiceGRPC) ListReleases(ctx context.Context, product string, platform *domain.ReleasePlatform) ([]*domain.ReleaseDetailResponse, error) {
	return []*domain.ReleaseDetailResponse{m.latest}, nil
}

func (m *mockReleaseServiceGRPC) ListReleasesPaginated(ctx context.Context, product string, platform *domain.ReleasePlatform, page, limit int) (*domain.PaginatedReleasesResponse, error) {
	return &domain.PaginatedReleasesResponse{
		Items:      []*domain.ReleaseDetailResponse{m.latest},
		Total:      1,
		Page:       page,
		Limit:      limit,
		TotalPages: 1,
	}, nil
}

func (m *mockReleaseServiceGRPC) TrackDownload(ctx context.Context, downloadID string) error {
	m.tracked = downloadID
	return nil
}

func (m *mockReleaseServiceGRPC) RecordDesktopHeartbeat(ctx context.Context, clientID, appVersion, platform string) error {
	return nil
}

func (m *mockReleaseServiceGRPC) PublishRelease(ctx context.Context, req ports.PublishReleaseRequest) (*domain.ReleaseDetailResponse, error) {
	return m.latest, nil
}

func (m *mockReleaseServiceGRPC) AdminListReleases(ctx context.Context, status string) ([]*domain.ReleaseDetailResponse, error) {
	return []*domain.ReleaseDetailResponse{m.latest}, nil
}

func (m *mockReleaseServiceGRPC) AdminListReleasesPaginated(ctx context.Context, status string, productIDs []string, page, limit int) (*domain.PaginatedReleasesResponse, error) {
	return &domain.PaginatedReleasesResponse{Items: []*domain.ReleaseDetailResponse{m.latest}, Total: 1, Page: page, Limit: limit}, nil
}

func (m *mockReleaseServiceGRPC) AdminGetReleaseDetail(ctx context.Context, idOrVersion string) (*domain.ReleaseDetailResponse, error) {
	return m.latest, nil
}

func (m *mockReleaseServiceGRPC) AdminUpdateReleaseChangelog(ctx context.Context, idOrVersion string, req ports.UpdateReleaseChangelogRequest) (*domain.ReleaseDetailResponse, error) {
	return m.latest, nil
}

func (m *mockReleaseServiceGRPC) AdminApproveRelease(ctx context.Context, idOrVersion, actorID, actorName string, req ports.ReleaseReviewRequest) (*domain.ReleaseDetailResponse, error) {
	return m.latest, nil
}

func (m *mockReleaseServiceGRPC) AdminRejectRelease(ctx context.Context, idOrVersion, actorID, actorName string, req ports.ReleaseReviewRequest) (*domain.ReleaseDetailResponse, error) {
	return m.latest, nil
}

func (m *mockReleaseServiceGRPC) AdminDeleteRelease(ctx context.Context, idOrVersion string) error {
	return nil
}

func TestReleaseHandler_CheckUpdate(t *testing.T) {
	svc := &mockReleaseServiceGRPC{
		latest: &domain.ReleaseDetailResponse{
			ID:         "rel-1",
			Version:    "1.2.0",
			Title:      "Koda API v1.2.0",
			Changelog:  "- S3 presigned updates",
			IsLatest:   true,
			ReleasedAt: time.Now(),
			Platforms: map[domain.ReleasePlatform][]domain.AppReleaseDownload{
				domain.PlatformWindows: {
					{
						ID:          "dl-win",
						Platform:    domain.PlatformWindows,
						Arch:        domain.ArchX64,
						PackageType: domain.PackageTypeExe,
						FileName:    "Koda-API-Setup-1.2.0.exe",
						DownloadURL: "https://s3.example.com/koda-api/Koda-API-Setup-1.2.0.exe?X-Amz-Signature=abc",
					},
				},
				domain.PlatformMacOS: {
					{
						ID:          "dl-mac-uni",
						Platform:    domain.PlatformMacOS,
						Arch:        domain.ArchUniversal,
						PackageType: domain.PackageTypeDmg,
						FileName:    "Koda-API-1.2.0-Universal.dmg",
						DownloadURL: "https://s3.example.com/koda-api/Koda-API-1.2.0-Universal.dmg?X-Amz-Signature=def",
					},
				},
			},
		},
	}

	h := NewReleaseHandler(svc)

	// 1. Outdated Windows client -> update available with exe presigned URL
	resp, err := h.CheckUpdate(context.Background(), &pb.CheckUpdateRequest{
		CurrentVersion: "1.1.10",
		Platform:       "windows",
		Arch:           "amd64",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp.UpdateAvailable {
		t.Errorf("expected update_available=true")
	}
	if resp.Download == nil || resp.Download.Id != "dl-win" {
		t.Errorf("expected dl-win, got %+v", resp.Download)
	}

	// 2. macOS arm64 falls back to universal
	resp, err = h.CheckUpdate(context.Background(), &pb.CheckUpdateRequest{
		CurrentVersion: "1.1.10",
		Platform:       "darwin",
		Arch:           "arm64",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Download == nil || resp.Download.Id != "dl-mac-uni" {
		t.Errorf("expected dl-mac-uni fallback, got %+v", resp.Download)
	}

	// 3. Up-to-date client -> update_available=false
	resp, err = h.CheckUpdate(context.Background(), &pb.CheckUpdateRequest{
		CurrentVersion: "1.2.0",
		Platform:       "windows",
		Arch:           "x64",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.UpdateAvailable {
		t.Errorf("expected update_available=false for same version")
	}

	// 4. Product "db" is forwarded to releaseService.GetLatestRelease
	_, err = h.CheckUpdate(context.Background(), &pb.CheckUpdateRequest{
		CurrentVersion: "1.0.0",
		Platform:       "linux",
		Arch:           "amd64",
		Product:        "db",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if svc.lastProduct != domain.ReleaseProductDB {
		t.Errorf("expected product %q, got %q", domain.ReleaseProductDB, svc.lastProduct)
	}
}
