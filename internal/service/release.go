package service

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/ports"

	"github.com/rs/zerolog/log"
)

type releaseService struct {
	releaseRepo ports.ReleaseRepository
	storage     ports.ObjectStorage
}

func NewReleaseService(releaseRepo ports.ReleaseRepository, storage ports.ObjectStorage) ports.ReleaseService {
	return &releaseService{
		releaseRepo: releaseRepo,
		storage:     storage,
	}
}

func (s *releaseService) GetLatestRelease(ctx context.Context) (*domain.ReleaseDetailResponse, error) {
	rel, err := s.releaseRepo.GetLatestRelease(ctx)
	if err != nil {
		return nil, err
	}

	return s.mapReleaseToResponse(ctx, rel), nil
}

func (s *releaseService) GetReleaseByVersion(ctx context.Context, version string) (*domain.ReleaseDetailResponse, error) {
	rel, err := s.releaseRepo.GetReleaseByVersion(ctx, version)
	if err != nil {
		return nil, err
	}

	return s.mapReleaseToResponse(ctx, rel), nil
}

func (s *releaseService) ListReleases(ctx context.Context, platform *domain.ReleasePlatform) ([]*domain.ReleaseDetailResponse, error) {
	releases, err := s.releaseRepo.ListReleases(ctx, platform)
	if err != nil {
		return nil, err
	}

	var responses []*domain.ReleaseDetailResponse
	for _, rel := range releases {
		responses = append(responses, s.mapReleaseToResponse(ctx, rel))
	}

	return responses, nil
}

func (s *releaseService) TrackDownload(ctx context.Context, downloadID string) error {
	return s.releaseRepo.IncrementDownloadCount(ctx, downloadID)
}

func (s *releaseService) mapReleaseToResponse(ctx context.Context, rel *domain.AppRelease) *domain.ReleaseDetailResponse {
	platformMap := make(map[domain.ReleasePlatform][]domain.AppReleaseDownload)
	platformMap[domain.PlatformWindows] = []domain.AppReleaseDownload{}
	platformMap[domain.PlatformMacOS] = []domain.AppReleaseDownload{}
	platformMap[domain.PlatformLinux] = []domain.AppReleaseDownload{}

	for _, d := range rel.Downloads {
		if s.storage != nil && s.storage.IsConfigured() {
			if resolved, err := s.storage.ResolveDownloadURL(ctx, d.DownloadURL, 0); err != nil {
				log.Warn().Err(err).Str("download_id", d.ID).Msg("Failed to generate S3 presigned URL for release download")
			} else {
				d.DownloadURL = resolved
			}
		}
		platformMap[d.Platform] = append(platformMap[d.Platform], d)
	}

	return &domain.ReleaseDetailResponse{
		ID:         rel.ID,
		Version:    rel.Version,
		Title:      rel.Title,
		Changelog:  rel.Changelog,
		IsLatest:   rel.IsLatest,
		ReleasedAt: rel.ReleasedAt,
		Platforms:  platformMap,
	}
}
