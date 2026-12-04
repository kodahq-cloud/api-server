package domain

import "time"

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

// AppRelease represents an application version release
type AppRelease struct {
	ID          string               `db:"id" json:"id"`
	Version     string               `db:"version" json:"version"`
	Title       string               `db:"title" json:"title"`
	Changelog   string               `db:"changelog" json:"changelog"`
	IsLatest    bool                 `db:"is_latest" json:"is_latest"`
	Status      string               `db:"status" json:"status"`
	ReleasedAt  time.Time            `db:"released_at" json:"released_at"`
	CreatedAt   time.Time            `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time            `db:"updated_at" json:"updated_at"`
	Downloads   []AppReleaseDownload `db:"-" json:"downloads,omitempty"`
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
	ID         string                            `json:"id"`
	Version    string                            `json:"version"`
	Title      string                            `json:"title"`
	Changelog  string                            `json:"changelog"`
	IsLatest   bool                              `json:"is_latest"`
	ReleasedAt time.Time                         `json:"released_at"`
	Platforms  map[ReleasePlatform][]AppReleaseDownload `json:"platforms"`
}
