package service

import (
	"context"
	"fmt"
	"strings"
	"time"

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

func (s *releaseService) PublishRelease(ctx context.Context, req ports.PublishReleaseRequest) (*domain.ReleaseDetailResponse, error) {
	version := strings.TrimSpace(strings.TrimPrefix(req.Version, "v"))
	if version == "" {
		return nil, domain.ErrInvalidInput
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = fmt.Sprintf("Koda API Desktop v%s", version)
	}

	changelog := strings.TrimSpace(req.Changelog)
	if changelog == "" {
		changelog = fmt.Sprintf("Release v%s", version)
	}

	isLatest := true
	if req.IsLatest != nil {
		isLatest = *req.IsLatest
	}

	downloads := make([]domain.AppReleaseDownload, 0, len(req.Downloads))
	for _, d := range req.Downloads {
		fileName := strings.TrimSpace(d.FileName)
		downloadURL := strings.TrimSpace(d.DownloadURL)
		pkgType := strings.TrimSpace(d.PackageType)
		if d.Platform == "" || d.Arch == "" || pkgType == "" || fileName == "" || downloadURL == "" {
			return nil, domain.ErrInvalidInput
		}
		downloads = append(downloads, domain.AppReleaseDownload{
			Platform:       d.Platform,
			Arch:           d.Arch,
			PackageType:    domain.ReleasePackageType(pkgType),
			FileName:       fileName,
			DownloadURL:    downloadURL,
			FileSizeBytes:  d.FileSizeBytes,
			ChecksumSHA256: strings.TrimSpace(d.ChecksumSHA256),
		})
	}

	rel := &domain.AppRelease{
		Version:    version,
		Title:      title,
		Changelog:  changelog,
		IsLatest:   isLatest,
		Status:     "published",
		ReleasedAt: time.Now().UTC(),
	}

	saved, err := s.releaseRepo.PublishRelease(ctx, rel, downloads)
	if err != nil {
		return nil, err
	}

	return s.mapReleaseToResponse(ctx, saved), nil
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
