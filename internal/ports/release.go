package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/domain"
)

type PublishReleaseDownloadInput struct {
	Platform       domain.ReleasePlatform `json:"platform"`
	Arch           domain.ReleaseArch     `json:"arch"`
	PackageType    string                 `json:"package_type"`
	FileName       string                 `json:"file_name"`
	DownloadURL    string                 `json:"download_url"`
	FileSizeBytes  int64                  `json:"file_size_bytes"`
	ChecksumSHA256 string                 `json:"checksum_sha256"`
}

type PublishReleaseRequest struct {
	Version   string                        `json:"version"`
	Title     string                        `json:"title"`
	Changelog string                        `json:"changelog"`
	IsLatest  *bool                         `json:"is_latest,omitempty"`
	Downloads []PublishReleaseDownloadInput `json:"downloads"`
}

type ReleaseRepository interface {
	GetLatestRelease(ctx context.Context) (*domain.AppRelease, error)
	GetReleaseByVersion(ctx context.Context, version string) (*domain.AppRelease, error)
	ListReleases(ctx context.Context, platform *domain.ReleasePlatform) ([]*domain.AppRelease, error)
	GetDownloadsByReleaseID(ctx context.Context, releaseID string) ([]domain.AppReleaseDownload, error)
	IncrementDownloadCount(ctx context.Context, downloadID string) error
	PublishRelease(ctx context.Context, rel *domain.AppRelease, downloads []domain.AppReleaseDownload) (*domain.AppRelease, error)
}

type ReleaseService interface {
	GetLatestRelease(ctx context.Context) (*domain.ReleaseDetailResponse, error)
	GetReleaseByVersion(ctx context.Context, version string) (*domain.ReleaseDetailResponse, error)
	ListReleases(ctx context.Context, platform *domain.ReleasePlatform) ([]*domain.ReleaseDetailResponse, error)
	TrackDownload(ctx context.Context, downloadID string) error
	PublishRelease(ctx context.Context, req PublishReleaseRequest) (*domain.ReleaseDetailResponse, error)
}
