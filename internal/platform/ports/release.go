package ports

import (
	"context"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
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
	ProductID string                        `json:"product_id,omitempty"`
	Product   string                        `json:"product,omitempty"`
	Version   string                        `json:"version"`
	Title     string                        `json:"title"`
	Changelog string                        `json:"changelog"`
	IsLatest  *bool                         `json:"is_latest,omitempty"`
	Downloads []PublishReleaseDownloadInput `json:"downloads"`
}

type UpdateReleaseChangelogRequest struct {
	Changelog  string     `json:"changelog"`
	ReleasedAt *time.Time `json:"released_at,omitempty"`
}

type ReleaseReviewRequest struct {
	Note     string `json:"note"`
	Message  string `json:"message"`
	Reason   string `json:"reason"`
	IsLatest *bool  `json:"is_latest,omitempty"`
}

func (r ReleaseReviewRequest) EffectiveNote() string {
	for _, s := range []string{r.Note, r.Message, r.Reason} {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

type ReleaseRepository interface {
	GetLatestRelease(ctx context.Context, product string) (*domain.AppRelease, error)
	GetReleaseByVersion(ctx context.Context, product, version string) (*domain.AppRelease, error)
	ListReleases(ctx context.Context, product string, platform *domain.ReleasePlatform) ([]*domain.AppRelease, error)
	ListReleasesPaginated(ctx context.Context, product string, platform *domain.ReleasePlatform, page, limit int) ([]*domain.AppRelease, int, error)
	GetDownloadsByReleaseID(ctx context.Context, releaseID string) ([]domain.AppReleaseDownload, error)
	IncrementDownloadCount(ctx context.Context, downloadID string) error
	RecordDesktopHeartbeat(ctx context.Context, clientID, appVersion, platform string) error
	PublishRelease(ctx context.Context, rel *domain.AppRelease, downloads []domain.AppReleaseDownload) (*domain.AppRelease, error)

	// Admin release management
	ListReleasesByStatus(ctx context.Context, status string) ([]*domain.AppRelease, error)
	ListReleasesPaginatedByFilter(ctx context.Context, status string, productIDs []string, page, limit int) ([]*domain.AppRelease, int, error)
	GetReleaseByIDOrVersion(ctx context.Context, idOrVersion string) (*domain.AppRelease, error)
	UpdateReleaseStatus(ctx context.Context, idOrVersion, newStatus, actorID, actorName, note string, setLatest bool) (*domain.AppRelease, error)
	UpdateReleaseChangelog(ctx context.Context, idOrVersion, changelog string, releasedAt *time.Time) (*domain.AppRelease, error)
	GetHistoriesByReleaseID(ctx context.Context, releaseID string) ([]domain.AppReleaseHistory, error)
	DeleteRelease(ctx context.Context, idOrVersion string) error
}

type ReleaseService interface {
	GetLatestRelease(ctx context.Context, product string) (*domain.ReleaseDetailResponse, error)
	GetReleaseByVersion(ctx context.Context, product, version string) (*domain.ReleaseDetailResponse, error)
	ListReleases(ctx context.Context, product string, platform *domain.ReleasePlatform) ([]*domain.ReleaseDetailResponse, error)
	ListReleasesPaginated(ctx context.Context, product string, platform *domain.ReleasePlatform, page, limit int) (*domain.PaginatedReleasesResponse, error)
	TrackDownload(ctx context.Context, downloadID string) error
	RecordDesktopHeartbeat(ctx context.Context, clientID, appVersion, platform string) error
	PublishRelease(ctx context.Context, req PublishReleaseRequest) (*domain.ReleaseDetailResponse, error)

	// Admin release management
	AdminListReleases(ctx context.Context, status string) ([]*domain.ReleaseDetailResponse, error)
	AdminListReleasesPaginated(ctx context.Context, status string, productIDs []string, page, limit int) (*domain.PaginatedReleasesResponse, error)
	AdminGetReleaseDetail(ctx context.Context, idOrVersion string) (*domain.ReleaseDetailResponse, error)
	AdminUpdateReleaseChangelog(ctx context.Context, idOrVersion string, req UpdateReleaseChangelogRequest) (*domain.ReleaseDetailResponse, error)
	AdminApproveRelease(ctx context.Context, idOrVersion, actorID, actorName string, req ReleaseReviewRequest) (*domain.ReleaseDetailResponse, error)
	AdminRejectRelease(ctx context.Context, idOrVersion, actorID, actorName string, req ReleaseReviewRequest) (*domain.ReleaseDetailResponse, error)
	AdminDeleteRelease(ctx context.Context, idOrVersion string) error
}
