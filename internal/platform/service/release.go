package service

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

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

func (s *releaseService) GetLatestRelease(ctx context.Context, product string) (*domain.ReleaseDetailResponse, error) {
	rel, err := s.releaseRepo.GetLatestRelease(ctx, product)
	if err != nil {
		return nil, err
	}

	return s.mapReleaseToResponse(ctx, rel), nil
}

func (s *releaseService) GetReleaseByVersion(ctx context.Context, product, version string) (*domain.ReleaseDetailResponse, error) {
	rel, err := s.releaseRepo.GetReleaseByVersion(ctx, product, version)
	if err != nil {
		return nil, err
	}

	return s.mapReleaseToResponse(ctx, rel), nil
}

func (s *releaseService) ListReleases(ctx context.Context, product string, platform *domain.ReleasePlatform) ([]*domain.ReleaseDetailResponse, error) {
	releases, err := s.releaseRepo.ListReleases(ctx, product, platform)
	if err != nil {
		return nil, err
	}

	var responses []*domain.ReleaseDetailResponse
	for _, rel := range releases {
		responses = append(responses, s.mapReleaseToResponse(ctx, rel))
	}

	return responses, nil
}

func (s *releaseService) ListReleasesPaginated(ctx context.Context, product string, platform *domain.ReleasePlatform, page, limit int) (*domain.PaginatedReleasesResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}

	releases, total, err := s.releaseRepo.ListReleasesPaginated(ctx, product, platform, page, limit)
	if err != nil {
		return nil, err
	}

	items := make([]*domain.ReleaseDetailResponse, 0, len(releases))
	for _, rel := range releases {
		items = append(items, s.mapReleaseToResponse(ctx, rel))
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}

	return &domain.PaginatedReleasesResponse{
		Items:      items,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

func (s *releaseService) TrackDownload(ctx context.Context, downloadID string) error {
	return s.releaseRepo.IncrementDownloadCount(ctx, downloadID)
}

func (s *releaseService) RecordDesktopHeartbeat(ctx context.Context, clientID, appVersion, platform string) error {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return domain.ErrInvalidInput
	}
	if len(clientID) > 128 {
		clientID = clientID[:128]
	}
	appVersion = strings.TrimSpace(appVersion)
	if len(appVersion) > 50 {
		appVersion = appVersion[:50]
	}
	platform = strings.TrimSpace(platform)
	if len(platform) > 50 {
		platform = platform[:50]
	}
	return s.releaseRepo.RecordDesktopHeartbeat(ctx, clientID, appVersion, platform)
}

func (s *releaseService) PublishRelease(ctx context.Context, req ports.PublishReleaseRequest) (*domain.ReleaseDetailResponse, error) {
	version := strings.TrimSpace(strings.TrimPrefix(req.Version, "v"))
	if version == "" {
		return nil, domain.ErrInvalidInput
	}

	rawProduct := strings.TrimSpace(req.ProductID)
	if rawProduct == "" {
		rawProduct = req.Product
	}
	productID := domain.ResolveReleaseProductID(rawProduct)
	product := domain.ReleaseProductCodeFromID(productID)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		if name, ok := domain.RegisteredProductName(product); ok && name != "" {
			title = fmt.Sprintf("%s Desktop v%s", name, version)
		} else if product == domain.ReleaseProductDB {
			title = fmt.Sprintf("Koda DB Desktop v%s", version)
		} else if product == domain.ReleaseProductTerm {
			title = fmt.Sprintf("Koda Term Desktop v%s", version)
		} else {
			title = fmt.Sprintf("Koda API Desktop v%s", version)
		}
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
		ProductID:  productID,
		Version:    version,
		Title:      title,
		Changelog:  changelog,
		IsLatest:   false,
		Status:     domain.ReleaseStatusPending,
		ReleasedAt: time.Now().UTC(),
	}

	_ = isLatest // is_latest is only activated once an admin approves the release

	saved, err := s.releaseRepo.PublishRelease(ctx, rel, downloads)
	if err != nil {
		return nil, err
	}

	return s.mapReleaseToResponse(ctx, saved), nil
}

func (s *releaseService) AdminListReleases(ctx context.Context, status string) ([]*domain.ReleaseDetailResponse, error) {
	status = strings.TrimSpace(strings.ToLower(status))
	if status != "" &&
		status != domain.ReleaseStatusPending &&
		status != domain.ReleaseStatusApproved &&
		status != domain.ReleaseStatusRejected {
		return nil, domain.ErrInvalidInput
	}

	releases, err := s.releaseRepo.ListReleasesByStatus(ctx, status)
	if err != nil {
		return nil, err
	}

	responses := make([]*domain.ReleaseDetailResponse, 0, len(releases))
	for _, rel := range releases {
		responses = append(responses, s.mapReleaseToResponse(ctx, rel))
	}

	return responses, nil
}

func (s *releaseService) AdminListReleasesPaginated(ctx context.Context, status string, productIDs []string, page, limit int) (*domain.PaginatedReleasesResponse, error) {
	status = strings.TrimSpace(strings.ToLower(status))
	if status != "" &&
		status != domain.ReleaseStatusPending &&
		status != domain.ReleaseStatusApproved &&
		status != domain.ReleaseStatusRejected {
		return nil, domain.ErrInvalidInput
	}

	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	cleanProductIDs := make([]string, 0, len(productIDs))
	seen := make(map[string]struct{}, len(productIDs))
	for _, id := range productIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; !ok {
			seen[trimmed] = struct{}{}
			cleanProductIDs = append(cleanProductIDs, trimmed)
		}
	}

	releases, total, err := s.releaseRepo.ListReleasesPaginatedByFilter(ctx, status, cleanProductIDs, page, limit)
	if err != nil {
		return nil, err
	}

	items := make([]*domain.ReleaseDetailResponse, 0, len(releases))
	for _, rel := range releases {
		items = append(items, s.mapReleaseToResponse(ctx, rel))
	}

	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}

	return &domain.PaginatedReleasesResponse{
		Items:      items,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

func (s *releaseService) AdminGetReleaseDetail(ctx context.Context, idOrVersion string) (*domain.ReleaseDetailResponse, error) {
	if strings.TrimSpace(idOrVersion) == "" {
		return nil, domain.ErrInvalidInput
	}

	rel, err := s.releaseRepo.GetReleaseByIDOrVersion(ctx, idOrVersion)
	if err != nil {
		return nil, err
	}

	return s.mapReleaseToResponse(ctx, rel), nil
}

func (s *releaseService) AdminUpdateReleaseChangelog(ctx context.Context, idOrVersion string, req ports.UpdateReleaseChangelogRequest) (*domain.ReleaseDetailResponse, error) {
	if strings.TrimSpace(idOrVersion) == "" {
		return nil, domain.ErrInvalidInput
	}

	changelog := strings.TrimSpace(req.Changelog)
	if changelog == "" {
		return nil, utils.NewAppError(http.StatusBadRequest, "changelog cannot be empty")
	}

	rel, err := s.releaseRepo.GetReleaseByIDOrVersion(ctx, idOrVersion)
	if err != nil {
		return nil, err
	}
	if rel == nil {
		return nil, domain.ErrNotFound
	}

	var releasedAtUTC *time.Time
	if req.ReleasedAt != nil {
		utc := req.ReleasedAt.UTC()
		releasedAtUTC = &utc
	}

	updated, err := s.releaseRepo.UpdateReleaseChangelog(ctx, idOrVersion, changelog, releasedAtUTC)
	if err != nil {
		return nil, err
	}

	return s.mapReleaseToResponse(ctx, updated), nil
}

func (s *releaseService) AdminApproveRelease(ctx context.Context, idOrVersion, actorID, actorName string, req ports.ReleaseReviewRequest) (*domain.ReleaseDetailResponse, error) {
	if strings.TrimSpace(idOrVersion) == "" {
		return nil, domain.ErrInvalidInput
	}

	setLatest := true
	if req.IsLatest != nil {
		setLatest = *req.IsLatest
	}

	updated, err := s.releaseRepo.UpdateReleaseStatus(
		ctx,
		idOrVersion,
		domain.ReleaseStatusApproved,
		actorID,
		actorName,
		req.EffectiveNote(),
		setLatest,
	)
	if err != nil {
		return nil, err
	}

	return s.mapReleaseToResponse(ctx, updated), nil
}

func (s *releaseService) AdminRejectRelease(ctx context.Context, idOrVersion, actorID, actorName string, req ports.ReleaseReviewRequest) (*domain.ReleaseDetailResponse, error) {
	if strings.TrimSpace(idOrVersion) == "" {
		return nil, domain.ErrInvalidInput
	}

	updated, err := s.releaseRepo.UpdateReleaseStatus(
		ctx,
		idOrVersion,
		domain.ReleaseStatusRejected,
		actorID,
		actorName,
		req.EffectiveNote(),
		false,
	)
	if err != nil {
		return nil, err
	}

	return s.mapReleaseToResponse(ctx, updated), nil
}

func (s *releaseService) AdminDeleteRelease(ctx context.Context, idOrVersion string) error {
	rel, err := s.releaseRepo.GetReleaseByIDOrVersion(ctx, idOrVersion)
	if err != nil {
		return err
	}
	if rel == nil {
		return domain.ErrNotFound
	}

	downloads := rel.Downloads
	if len(downloads) == 0 {
		if fetched, err := s.releaseRepo.GetDownloadsByReleaseID(ctx, rel.ID); err == nil {
			downloads = fetched
		}
	}

	if s.storage != nil && s.storage.IsConfigured() {
		for _, d := range downloads {
			if strings.TrimSpace(d.DownloadURL) == "" {
				continue
			}
			if err := s.storage.DeleteObject(ctx, d.DownloadURL); err != nil {
				log.Error().Err(err).Str("release_id", rel.ID).Str("download_id", d.ID).Str("url", d.DownloadURL).Msg("Failed to delete release object from S3/R2 storage")
				return fmt.Errorf("failed to delete release file %s from storage: %w", d.FileName, err)
			}
		}
	}

	return s.releaseRepo.DeleteRelease(ctx, rel.ID)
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
		ProductID:  rel.ProductID,
		Product:    domain.ReleaseProductCodeFromID(rel.ProductID),
		Version:    rel.Version,
		Title:      rel.Title,
		Changelog:  rel.Changelog,
		IsLatest:   rel.IsLatest,
		Status:     rel.Status,
		ReleasedAt: rel.ReleasedAt,
		Platforms:  platformMap,
		Histories:  rel.Histories,
	}
}
