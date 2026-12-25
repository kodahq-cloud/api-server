package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	ReleaseProductAPI  = "api"
	ReleaseProductDB   = "db"
	ReleaseProductTerm = "term"

	ReleaseProductIDAPI  = "01a2af0c-3793-7e7b-aee3-e5075da3f014"
	ReleaseProductIDTerm = "01a2af0c-116f-7b5d-8b6f-70a110670a7e"
	ReleaseProductIDDB   = "01a2af0f-9708-79c1-8d90-6ae0aee02222"
)

// NormalizeReleaseProduct normalizes product query/payload values using the dynamic
// product registry, with built-in fallbacks for "api", "db", and "term".
func NormalizeReleaseProduct(raw string) string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if code := ReleaseProductCodeFromIDIfKnown(trimmed); code != "" {
		return code
	}
	if code, ok := ResolveRegisteredProduct(trimmed); ok {
		return code
	}
	switch trimmed {
	case "db", "koda-db", "koda_db":
		return ReleaseProductDB
	case "term", "koda-term", "koda_term":
		return ReleaseProductTerm
	default:
		return ReleaseProductAPI
	}
}

// ResolveReleaseProductID returns the product UUID for app_releases.product_id.
// If raw is already a valid UUID it is returned normalized; otherwise it maps the product code.
func ResolveReleaseProductID(raw string) string {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if _, err := uuid.Parse(trimmed); err == nil {
		return trimmed
	}
	switch NormalizeReleaseProduct(trimmed) {
	case ReleaseProductDB:
		return ReleaseProductIDDB
	case ReleaseProductTerm:
		return ReleaseProductIDTerm
	default:
		return ReleaseProductIDAPI
	}
}

// ReleaseProductCodeFromIDIfKnown maps a known product UUID to its short product code.
func ReleaseProductCodeFromIDIfKnown(productID string) string {
	switch strings.ToLower(strings.TrimSpace(productID)) {
	case ReleaseProductIDDB:
		return ReleaseProductDB
	case ReleaseProductIDTerm:
		return ReleaseProductTerm
	case ReleaseProductIDAPI:
		return ReleaseProductAPI
	default:
		return ""
	}
}

// ReleaseProductCodeFromID maps a product UUID to its short product code, defaulting to "api".
func ReleaseProductCodeFromID(productID string) string {
	if code := ReleaseProductCodeFromIDIfKnown(productID); code != "" {
		return code
	}
	return ReleaseProductAPI
}

type ReleasePlatform string

const (
	PlatformWindows ReleasePlatform = "windows"
	PlatformMacOS   ReleasePlatform = "macos"
	PlatformLinux   ReleasePlatform = "linux"
)

type ReleaseArch string

const (
	ArchX64       ReleaseArch = "x64"
	ArchARM64     ReleaseArch = "arm64"
	ArchUniversal ReleaseArch = "universal"
)

type ReleasePackageType string

const (
	PackageTypeExe      ReleasePackageType = "exe"
	PackageTypeMsi      ReleasePackageType = "msi"
	PackageTypeDmg      ReleasePackageType = "dmg"
	PackageTypePkg      ReleasePackageType = "pkg"
	PackageTypeDeb      ReleasePackageType = "deb"
	PackageTypeAppImage ReleasePackageType = "appimage"
	PackageTypeTarGz    ReleasePackageType = "tar.gz"
)

type ReleaseStatus string

const (
	ReleaseStatusPending  string = "pending"
	ReleaseStatusApproved string = "approved"
	ReleaseStatusRejected string = "rejected"
)

// AppRelease represents an application version release
type AppRelease struct {
	ID          string               `db:"id" json:"id"`
	ProductID   string               `db:"product_id" json:"product_id"`
	Version     string               `db:"version" json:"version"`
	Title       string               `db:"title" json:"title"`
	Changelog   string               `db:"changelog" json:"changelog"`
	IsLatest    bool                 `db:"is_latest" json:"is_latest"`
	Status      string               `db:"status" json:"status"`
	ReleasedAt  time.Time            `db:"released_at" json:"released_at"`
	CreatedAt   time.Time            `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time            `db:"updated_at" json:"updated_at"`
	Downloads   []AppReleaseDownload `db:"-" json:"downloads,omitempty"`
	Histories   []AppReleaseHistory  `db:"-" json:"histories,omitempty"`
}

// AppReleaseHistory records status transitions and review actions on a release
type AppReleaseHistory struct {
	ID         string    `db:"id" json:"id"`
	ReleaseID  string    `db:"release_id" json:"release_id"`
	FromStatus string    `db:"from_status" json:"from_status"`
	ToStatus   string    `db:"to_status" json:"to_status"`
	Action     string    `db:"action" json:"action"`
	ActorID    *string   `db:"actor_id" json:"actor_id,omitempty"`
	ActorName  string    `db:"actor_name" json:"actor_name"`
	ActorEmail string    `db:"actor_email" json:"actor_email,omitempty"`
	Note       string    `db:"note" json:"note"`
	CreatedAt  time.Time `db:"created_at" json:"created_at"`
}

// AppReleaseDownload represents a downloadable asset for a specific platform & architecture
type AppReleaseDownload struct {
	ID             string             `db:"id" json:"id"`
	ReleaseID      string             `db:"release_id" json:"release_id"`
	Platform       ReleasePlatform    `db:"platform" json:"platform"`
	Arch           ReleaseArch        `db:"arch" json:"arch"`
	PackageType    ReleasePackageType `db:"package_type" json:"package_type"`
	FileName       string             `db:"file_name" json:"file_name"`
	DownloadURL    string             `db:"download_url" json:"download_url"`
	FileSizeBytes  int64              `db:"file_size_bytes" json:"file_size_bytes"`
	ChecksumSHA256 string             `db:"checksum_sha256" json:"checksum_sha256"`
	DownloadCount  int                `db:"download_count" json:"download_count"`
	CreatedAt      time.Time          `db:"created_at" json:"created_at"`
}

// ReleaseDetailResponse groups downloads by platform for easy frontend consumption
type ReleaseDetailResponse struct {
	ID         string                                   `json:"id"`
	ProductID  string                                   `json:"product_id"`
	Product    string                                   `json:"product"`
	Version    string                                   `json:"version"`
	Title      string                                   `json:"title"`
	Changelog  string                                   `json:"changelog"`
	IsLatest   bool                                     `json:"is_latest"`
	Status     string                                   `json:"status"`
	ReleasedAt time.Time                                `json:"released_at"`
	Platforms  map[ReleasePlatform][]AppReleaseDownload `json:"platforms"`
	Histories  []AppReleaseHistory                      `json:"histories,omitempty"`
}

// PaginatedReleasesResponse represents a paginated list of releases for public consumption
type PaginatedReleasesResponse struct {
	Items      []*ReleaseDetailResponse `json:"items"`
	Total      int                      `json:"total"`
	Page       int                      `json:"page"`
	Limit      int                      `json:"limit"`
	TotalPages int                      `json:"total_pages"`
}
