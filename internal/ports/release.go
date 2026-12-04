package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/domain"
)

type ReleaseRepository interface {
	GetLatestRelease(ctx context.Context) (*domain.AppRelease, error)
	GetReleaseByVersion(ctx context.Context, version string) (*domain.AppRelease, error)
	ListReleases(ctx context.Context, platform *domain.ReleasePlatform) ([]*domain.AppRelease, error)
	GetDownloadsByReleaseID(ctx context.Context, releaseID string) ([]domain.AppReleaseDownload, error)
	IncrementDownloadCount(ctx context.Context, downloadID string) error
}

type ReleaseService interface {
	GetLatestRelease(ctx context.Context) (*domain.ReleaseDetailResponse, error)
	GetReleaseByVersion(ctx context.Context, version string) (*domain.ReleaseDetailResponse, error)
	ListReleases(ctx context.Context, platform *domain.ReleasePlatform) ([]*domain.ReleaseDetailResponse, error)
	TrackDownload(ctx context.Context, downloadID string) error
}
