package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/internal/platform/service"
)

type mockReleaseRepo struct {
	latestRelease   *domain.AppRelease
	releaseByVer    *domain.AppRelease
	releases        []*domain.AppRelease
	incrementCalled bool
	deletedID       string
}

func (m *mockReleaseRepo) GetLatestRelease(ctx context.Context, product string) (*domain.AppRelease, error) {
	return m.latestRelease, nil
}

func (m *mockReleaseRepo) GetReleaseByVersion(ctx context.Context, product, version string) (*domain.AppRelease, error) {
	return m.releaseByVer, nil
}

func (m *mockReleaseRepo) ListReleases(ctx context.Context, product string, platform *domain.ReleasePlatform) ([]*domain.AppRelease, error) {
	return m.releases, nil
}

func (m *mockReleaseRepo) ListReleasesPaginated(ctx context.Context, product string, platform *domain.ReleasePlatform, page, limit int) ([]*domain.AppRelease, int, error) {
	return m.releases, len(m.releases), nil
}

func (m *mockReleaseRepo) GetDownloadsByReleaseID(ctx context.Context, releaseID string) ([]domain.AppReleaseDownload, error) {
	return m.latestRelease.Downloads, nil
}

func (m *mockReleaseRepo) IncrementDownloadCount(ctx context.Context, downloadID string) error {
	m.incrementCalled = true
	return nil
}

func (m *mockReleaseRepo) RecordDesktopHeartbeat(ctx context.Context, clientID, appVersion, platform string) error {
	return nil
}

func (m *mockReleaseRepo) PublishRelease(ctx context.Context, rel *domain.AppRelease, downloads []domain.AppReleaseDownload) (*domain.AppRelease, error) {
	rel.ID = "rel-published"
	rel.Downloads = downloads
	return rel, nil
}

func (m *mockReleaseRepo) ListReleasesByStatus(ctx context.Context, status string) ([]*domain.AppRelease, error) {
	return m.releases, nil
}

func (m *mockReleaseRepo) ListReleasesPaginatedByFilter(ctx context.Context, status string, productIDs []string, page, limit int) ([]*domain.AppRelease, int, error) {
	return m.releases, len(m.releases), nil
}

func (m *mockReleaseRepo) GetReleaseByIDOrVersion(ctx context.Context, idOrVersion string) (*domain.AppRelease, error) {
	return m.releaseByVer, nil
}

func (m *mockReleaseRepo) UpdateReleaseStatus(ctx context.Context, idOrVersion, newStatus, actorID, actorName, note string, setLatest bool) (*domain.AppRelease, error) {
	rel := *m.latestRelease
	rel.Status = newStatus
	rel.IsLatest = setLatest && newStatus == domain.ReleaseStatusApproved
	rel.Histories = []domain.AppReleaseHistory{
		{
			ID:         "hist-1",
			ReleaseID:  rel.ID,
			FromStatus: domain.ReleaseStatusPending,
			ToStatus:   newStatus,
			Action:     newStatus,
			ActorName:  actorName,
			Note:       note,
		},
	}
	return &rel, nil
}

func (m *mockReleaseRepo) UpdateReleaseChangelog(ctx context.Context, idOrVersion, changelog string, releasedAt *time.Time) (*domain.AppRelease, error) {
	rel := *m.releaseByVer
	rel.Changelog = changelog
	if releasedAt != nil {
		rel.ReleasedAt = *releasedAt
	}
	m.releaseByVer = &rel
	return &rel, nil
}

func (m *mockReleaseRepo) GetHistoriesByReleaseID(ctx context.Context, releaseID string) ([]domain.AppReleaseHistory, error) {
	return nil, nil
}

func (m *mockReleaseRepo) DeleteRelease(ctx context.Context, idOrVersion string) error {
	m.deletedID = idOrVersion
	return nil
}

type mockReleaseStorage struct {
	deleted []string
}

func (m *mockReleaseStorage) IsConfigured() bool { return true }
func (m *mockReleaseStorage) PresignGetObject(ctx context.Context, objectKey string, expiry time.Duration) (string, error) {
	return objectKey, nil
}
func (m *mockReleaseStorage) ResolveDownloadURL(ctx context.Context, rawURL string, expiry time.Duration) (string, error) {
	return rawURL, nil
}
func (m *mockReleaseStorage) DeleteObject(ctx context.Context, rawURL string) error {
	m.deleted = append(m.deleted, rawURL)
	return nil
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

	resp, err := svc.GetLatestRelease(context.Background(), domain.ReleaseProductAPI)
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

func TestReleaseService_ApprovalWorkflow(t *testing.T) {
	mockRel := &domain.AppRelease{
		ID:      "rel-1",
		Version: "0.2.0",
		Title:   "Koda API v0.2.0",
		Status:  domain.ReleaseStatusPending,
		Downloads: []domain.AppReleaseDownload{
			{
				ID:          "dl-1",
				Platform:    domain.PlatformLinux,
				Arch:        domain.ArchX64,
				PackageType: domain.PackageTypeAppImage,
				FileName:    "Koda-API-0.2.0.AppImage",
				DownloadURL: "https://example.com/appimage",
			},
		},
	}

	repo := &mockReleaseRepo{latestRelease: mockRel}
	svc := service.NewReleaseService(repo, nil)

	// 1. PublishRelease starts as pending and not latest
	pubResp, err := svc.PublishRelease(context.Background(), ports.PublishReleaseRequest{
		Version: "v0.2.0",
		Downloads: []ports.PublishReleaseDownloadInput{
			{
				Platform:    domain.PlatformLinux,
				Arch:        domain.ArchX64,
				PackageType: "appimage",
				FileName:    "Koda-API-0.2.0.AppImage",
				DownloadURL: "https://example.com/appimage",
			},
		},
	})
	if err != nil {
		t.Fatalf("PublishRelease failed: %v", err)
	}
	if pubResp.Status != domain.ReleaseStatusPending {
		t.Errorf("expected status pending, got %q", pubResp.Status)
	}
	if pubResp.IsLatest {
		t.Errorf("expected newly published pending release not to be latest")
	}

	// 2. AdminApproveRelease marks approved and latest, with history
	appResp, err := svc.AdminApproveRelease(context.Background(), "0.2.0", "admin-1", "admin", ports.ReleaseReviewRequest{
		Note: "Tested on Linux & Windows",
	})
	if err != nil {
		t.Fatalf("AdminApproveRelease failed: %v", err)
	}
	if appResp.Status != domain.ReleaseStatusApproved || !appResp.IsLatest {
		t.Errorf("expected approved & is_latest=true, got status=%q is_latest=%v", appResp.Status, appResp.IsLatest)
	}
	if len(appResp.Histories) != 1 || appResp.Histories[0].Note != "Tested on Linux & Windows" {
		t.Errorf("expected approval history with note, got %+v", appResp.Histories)
	}

	// 3. AdminRejectRelease marks rejected and clears is_latest
	rejResp, err := svc.AdminRejectRelease(context.Background(), "0.2.0", "admin-1", "admin", ports.ReleaseReviewRequest{
		Note: "Crash on startup",
	})
	if err != nil {
		t.Fatalf("AdminRejectRelease failed: %v", err)
	}
	if rejResp.Status != domain.ReleaseStatusRejected || rejResp.IsLatest {
		t.Errorf("expected rejected & is_latest=false, got status=%q is_latest=%v", rejResp.Status, rejResp.IsLatest)
	}
}

func TestReleaseService_AdminDeleteRelease_DeletesStorageObjects(t *testing.T) {
	rel := &domain.AppRelease{
		ID:      "rel-del-1",
		Version: "0.1.1",
		Downloads: []domain.AppReleaseDownload{
			{ID: "dl-1", FileName: "app.exe", DownloadURL: "releases/0.1.1/app.exe"},
			{ID: "dl-2", FileName: "app.dmg", DownloadURL: "s3://koda/releases/0.1.1/app.dmg"},
		},
	}
	repo := &mockReleaseRepo{
		latestRelease: rel,
		releaseByVer:  rel,
	}
	store := &mockReleaseStorage{}
	svc := service.NewReleaseService(repo, store)

	if err := svc.AdminDeleteRelease(context.Background(), "rel-del-1"); err != nil {
		t.Fatalf("AdminDeleteRelease failed: %v", err)
	}
	if len(store.deleted) != 2 {
		t.Fatalf("expected 2 storage objects deleted, got %d", len(store.deleted))
	}
	if repo.deletedID != "rel-del-1" {
		t.Errorf("expected repo.DeleteRelease called with rel-del-1, got %q", repo.deletedID)
	}
}

func TestReleaseService_AdminUpdateReleaseChangelog(t *testing.T) {
	pendingRel := &domain.AppRelease{
		ID:        "rel-1",
		Version:   "0.1.0",
		Changelog: "Initial notes",
		Status:    domain.ReleaseStatusPending,
	}
	repo := &mockReleaseRepo{
		latestRelease: pendingRel,
		releaseByVer:  pendingRel,
	}
	svc := service.NewReleaseService(repo, nil)

	// 1. Pending release changelog can be edited
	updated, err := svc.AdminUpdateReleaseChangelog(context.Background(), "rel-1", ports.UpdateReleaseChangelogRequest{
		Changelog: "  Updated changelog notes  ",
	})
	if err != nil {
		t.Fatalf("expected pending changelog update to succeed, got %v", err)
	}
	if updated.Changelog != "Updated changelog notes" {
		t.Errorf("expected trimmed changelog, got %q", updated.Changelog)
	}

	// 2. Empty changelog is rejected
	if _, err := svc.AdminUpdateReleaseChangelog(context.Background(), "rel-1", ports.UpdateReleaseChangelogRequest{
		Changelog: "   ",
	}); err == nil {
		t.Fatalf("expected error for empty changelog")
	}

	// 3. Approved release changelog and release date can also be edited
	approvedRel := &domain.AppRelease{
		ID:        "rel-2",
		Version:   "0.2.0",
		Changelog: "Approved notes",
		Status:    domain.ReleaseStatusApproved,
	}
	repo.releaseByVer = approvedRel
	customDate := time.Date(2026, 12, 25, 10, 30, 0, 0, time.UTC)
	updatedApproved, err := svc.AdminUpdateReleaseChangelog(context.Background(), "rel-2", ports.UpdateReleaseChangelogRequest{
		Changelog:  "Updated approved notes",
		ReleasedAt: &customDate,
	})
	if err != nil {
		t.Fatalf("expected approved changelog update to succeed, got %v", err)
	}
	if updatedApproved.Changelog != "Updated approved notes" {
		t.Errorf("expected updated approved changelog, got %q", updatedApproved.Changelog)
	}
	if !updatedApproved.ReleasedAt.Equal(customDate) {
		t.Errorf("expected released_at %v, got %v", customDate, updatedApproved.ReleasedAt)
	}
}
