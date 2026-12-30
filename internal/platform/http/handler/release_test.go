package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/http/handler"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
)

type mockReleaseService struct {
	latestRelease *domain.ReleaseDetailResponse
	releases      []*domain.ReleaseDetailResponse
}

func (m *mockReleaseService) GetLatestRelease(ctx context.Context, product string) (*domain.ReleaseDetailResponse, error) {
	return m.latestRelease, nil
}

func (m *mockReleaseService) GetReleaseByVersion(ctx context.Context, product, version string) (*domain.ReleaseDetailResponse, error) {
	return m.latestRelease, nil
}

func (m *mockReleaseService) ListReleases(ctx context.Context, product string, platform *domain.ReleasePlatform) ([]*domain.ReleaseDetailResponse, error) {
	return m.releases, nil
}

func (m *mockReleaseService) ListReleasesPaginated(ctx context.Context, product string, platform *domain.ReleasePlatform, page, limit int) (*domain.PaginatedReleasesResponse, error) {
	return &domain.PaginatedReleasesResponse{
		Items:      m.releases,
		Total:      len(m.releases),
		Page:       page,
		Limit:      limit,
		TotalPages: 1,
	}, nil
}

func (m *mockReleaseService) TrackDownload(ctx context.Context, downloadID string) error {
	return nil
}

func (m *mockReleaseService) RecordDesktopHeartbeat(ctx context.Context, clientID, appVersion, platform string) error {
	return nil
}

func (m *mockReleaseService) PublishRelease(ctx context.Context, req ports.PublishReleaseRequest) (*domain.ReleaseDetailResponse, error) {
	return m.latestRelease, nil
}

func (m *mockReleaseService) AdminListReleases(ctx context.Context, status string) ([]*domain.ReleaseDetailResponse, error) {
	return m.releases, nil
}

func (m *mockReleaseService) AdminListReleasesPaginated(ctx context.Context, status string, productIDs []string, page, limit int) (*domain.PaginatedReleasesResponse, error) {
	return &domain.PaginatedReleasesResponse{Items: m.releases, Total: len(m.releases), Page: page, Limit: limit}, nil
}

func (m *mockReleaseService) AdminGetReleaseDetail(ctx context.Context, idOrVersion string) (*domain.ReleaseDetailResponse, error) {
	return m.latestRelease, nil
}

func (m *mockReleaseService) AdminUpdateReleaseChangelog(ctx context.Context, idOrVersion string, req ports.UpdateReleaseChangelogRequest) (*domain.ReleaseDetailResponse, error) {
	if m.latestRelease != nil {
		cp := *m.latestRelease
		cp.Changelog = req.Changelog
		return &cp, nil
	}
	return nil, nil
}

func (m *mockReleaseService) AdminApproveRelease(ctx context.Context, idOrVersion, actorID, actorName string, req ports.ReleaseReviewRequest) (*domain.ReleaseDetailResponse, error) {
	return m.latestRelease, nil
}

func (m *mockReleaseService) AdminRejectRelease(ctx context.Context, idOrVersion, actorID, actorName string, req ports.ReleaseReviewRequest) (*domain.ReleaseDetailResponse, error) {
	return m.latestRelease, nil
}

func (m *mockReleaseService) AdminDeleteRelease(ctx context.Context, idOrVersion string) error {
	return nil
}

func TestReleaseHandler_GetLatestRelease(t *testing.T) {
	mockResp := &domain.ReleaseDetailResponse{
		ID:         "rel-1",
		Version:    "1.1.10",
		Title:      "Koda API v1.1.10",
		Changelog:  "Test notes",
		IsLatest:   true,
		ReleasedAt: time.Now(),
		Platforms: map[domain.ReleasePlatform][]domain.AppReleaseDownload{
			domain.PlatformWindows: {
				{
					ID:          "dl-1",
					Platform:    domain.PlatformWindows,
					FileName:    "test.exe",
					DownloadURL: "https://example.com/test.exe",
				},
			},
		},
	}

	svc := &mockReleaseService{latestRelease: mockResp}
	h := handler.NewReleaseHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/releases/latest", nil)
	w := httptest.NewRecorder()

	h.GetLatestRelease(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var resp handler.Response
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp.Msg != "Latest release retrieved successfully" {
		t.Errorf("unexpected message: %s", resp.Msg)
	}
}

func TestReleaseHandler_PublishRelease(t *testing.T) {
	mockResp := &domain.ReleaseDetailResponse{
		ID:       "rel-1",
		Version:  "0.1.0",
		Title:    "Koda API Desktop v0.1.0",
		IsLatest: true,
	}
	svc := &mockReleaseService{latestRelease: mockResp}
	h := handler.NewReleaseHandler(svc, &config.Config{ReleasePublishSecret: "super-secret"})

	body := []byte(`{"version":"0.1.0","downloads":[{"platform":"linux","arch":"x64","package_type":"deb","file_name":"koda-api_0.1.0_linux_amd64.deb","download_url":"desktop/v0.1.0/koda-api_0.1.0_linux_amd64.deb"}]}`)

	// 1. Missing/invalid secret -> 401
	reqUnauth := httptest.NewRequest(http.MethodPost, "/releases/publish", bytes.NewReader(body))
	wUnauth := httptest.NewRecorder()
	h.PublishRelease(wUnauth, reqUnauth)
	if wUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without secret, got %d", wUnauth.Code)
	}

	// 2. Valid secret -> 200
	reqOK := httptest.NewRequest(http.MethodPost, "/releases/publish", bytes.NewReader(body))
	reqOK.Header.Set("X-Release-Secret", "super-secret")
	wOK := httptest.NewRecorder()
	h.PublishRelease(wOK, reqOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid secret, got %d (%s)", wOK.Code, wOK.Body.String())
	}
}
