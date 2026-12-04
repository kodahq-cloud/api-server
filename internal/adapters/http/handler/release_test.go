package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/adapters/http/handler"
	"github.com/kodahq-cloud/api-server/internal/domain"
)

type mockReleaseService struct {
	latestRelease *domain.ReleaseDetailResponse
	releases      []*domain.ReleaseDetailResponse
}

func (m *mockReleaseService) GetLatestRelease(ctx context.Context) (*domain.ReleaseDetailResponse, error) {
	return m.latestRelease, nil
}

func (m *mockReleaseService) GetReleaseByVersion(ctx context.Context, version string) (*domain.ReleaseDetailResponse, error) {
	return m.latestRelease, nil
}

func (m *mockReleaseService) ListReleases(ctx context.Context, platform *domain.ReleasePlatform) ([]*domain.ReleaseDetailResponse, error) {
	return m.releases, nil
}

func (m *mockReleaseService) TrackDownload(ctx context.Context, downloadID string) error {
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
	h := handler.NewReleaseHandler(svc)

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
