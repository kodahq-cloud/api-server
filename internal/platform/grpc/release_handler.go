package grpc

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	pb "github.com/kodahq-cloud/proto/gen/go/platform/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ReleaseHandler struct {
	pb.UnimplementedReleaseServiceServer
	releaseService ports.ReleaseService
}

func NewReleaseHandler(releaseService ports.ReleaseService) *ReleaseHandler {
	return &ReleaseHandler{
		releaseService: releaseService,
	}
}

func (h *ReleaseHandler) CheckUpdate(ctx context.Context, req *pb.CheckUpdateRequest) (*pb.CheckUpdateResponse, error) {
	product := domain.NormalizeReleaseProduct(req.GetProduct())
	latest, err := h.releaseService.GetLatestRelease(ctx, product)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "failed to get latest release: %v", err)
	}

	updateAvailable := compareSemver(req.GetCurrentVersion(), latest.Version) < 0
	selected := selectBestDownload(latest, req.GetPlatform(), req.GetArch(), req.GetPackageType())

	resp := &pb.CheckUpdateResponse{
		UpdateAvailable: updateAvailable,
		LatestVersion:   latest.Version,
		Title:           latest.Title,
		Changelog:       latest.Changelog,
		ReleasedAt:      latest.ReleasedAt.UTC().Format(time.RFC3339),
	}
	if selected != nil {
		resp.Download = toProtoReleaseDownload(*selected)
	}

	return resp, nil
}

func (h *ReleaseHandler) GetLatestRelease(ctx context.Context, req *pb.GetLatestReleaseRequest) (*pb.GetLatestReleaseResponse, error) {
	product := domain.NormalizeReleaseProduct(req.GetProduct())
	latest, err := h.releaseService.GetLatestRelease(ctx, product)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "failed to get latest release: %v", err)
	}

	filterPlatform := normalizePlatform(req.GetPlatform())
	var downloads []*pb.ReleaseDownload
	for p, list := range latest.Platforms {
		if filterPlatform != "" && p != filterPlatform {
			continue
		}
		for _, d := range list {
			downloads = append(downloads, toProtoReleaseDownload(d))
		}
	}

	return &pb.GetLatestReleaseResponse{
		Release: &pb.AppRelease{
			Id:         latest.ID,
			Version:    latest.Version,
			Title:      latest.Title,
			Changelog:  latest.Changelog,
			IsLatest:   latest.IsLatest,
			ReleasedAt: latest.ReleasedAt.UTC().Format(time.RFC3339),
			Downloads:  downloads,
		},
	}, nil
}

func (h *ReleaseHandler) TrackReleaseDownload(ctx context.Context, req *pb.TrackReleaseDownloadRequest) (*pb.TrackReleaseDownloadResponse, error) {
	if strings.TrimSpace(req.GetDownloadId()) == "" {
		return nil, status.Error(codes.InvalidArgument, "download_id is required")
	}

	if err := h.releaseService.TrackDownload(ctx, req.GetDownloadId()); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to track download: %v", err)
	}

	return &pb.TrackReleaseDownloadResponse{Success: true}, nil
}

func (h *ReleaseHandler) RecordDesktopHeartbeat(ctx context.Context, req *pb.RecordDesktopHeartbeatRequest) (*pb.RecordDesktopHeartbeatResponse, error) {
	if strings.TrimSpace(req.GetClientId()) == "" {
		return nil, status.Error(codes.InvalidArgument, "client_id is required")
	}

	if err := h.releaseService.RecordDesktopHeartbeat(ctx, req.GetClientId(), req.GetAppVersion(), req.GetPlatform()); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to record desktop heartbeat: %v", err)
	}

	return &pb.RecordDesktopHeartbeatResponse{Success: true}, nil
}

func toProtoReleaseDownload(d domain.AppReleaseDownload) *pb.ReleaseDownload {
	return &pb.ReleaseDownload{
		Id:             d.ID,
		ReleaseId:      d.ReleaseID,
		Platform:       string(d.Platform),
		Arch:           string(d.Arch),
		PackageType:    string(d.PackageType),
		FileName:       d.FileName,
		DownloadUrl:    d.DownloadURL,
		FileSizeBytes:  d.FileSizeBytes,
		ChecksumSha256: d.ChecksumSHA256,
		DownloadCount:  int32(d.DownloadCount),
		CreatedAt:      d.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func normalizePlatform(p string) domain.ReleasePlatform {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "windows", "win", "win32":
		return domain.PlatformWindows
	case "darwin", "macos", "mac", "osx":
		return domain.PlatformMacOS
	case "linux":
		return domain.PlatformLinux
	default:
		return domain.ReleasePlatform(strings.ToLower(strings.TrimSpace(p)))
	}
}

func normalizeArch(a string) domain.ReleaseArch {
	switch strings.ToLower(strings.TrimSpace(a)) {
	case "amd64", "x86_64", "x64":
		return domain.ArchX64
	case "arm64", "aarch64":
		return domain.ArchARM64
	case "universal":
		return domain.ArchUniversal
	default:
		return domain.ReleaseArch(strings.ToLower(strings.TrimSpace(a)))
	}
}

func defaultPackageType(p domain.ReleasePlatform) domain.ReleasePackageType {
	switch p {
	case domain.PlatformWindows:
		return domain.PackageTypeExe
	case domain.PlatformMacOS:
		return domain.PackageTypeDmg
	case domain.PlatformLinux:
		return domain.PackageTypeAppImage
	default:
		return ""
	}
}

func selectBestDownload(rel *domain.ReleaseDetailResponse, rawPlatform, rawArch, rawPkgType string) *domain.AppReleaseDownload {
	platform := normalizePlatform(rawPlatform)
	if platform == "" {
		return nil
	}
	candidates := rel.Platforms[platform]
	if len(candidates) == 0 {
		return nil
	}

	arch := normalizeArch(rawArch)
	pkgType := domain.ReleasePackageType(strings.ToLower(strings.TrimSpace(rawPkgType)))
	preferredPkg := pkgType
	if preferredPkg == "" {
		preferredPkg = defaultPackageType(platform)
	}

	bestScore := -1
	var best *domain.AppReleaseDownload
	for i := range candidates {
		c := &candidates[i]
		score := 0
		if arch != "" {
			if c.Arch == arch {
				score += 10
			} else if c.Arch == domain.ArchUniversal {
				score += 5
			} else {
				continue
			}
		}
		if pkgType != "" && c.PackageType == pkgType {
			score += 4
		} else if preferredPkg != "" && c.PackageType == preferredPkg {
			score += 2
		}

		if score > bestScore {
			bestScore = score
			best = c
		}
	}

	if best != nil {
		return best
	}
	if arch == "" {
		return &candidates[0]
	}
	return nil
}

// compareSemver returns -1 if a < b, 0 if a == b, 1 if a > b.
func compareSemver(a, b string) int {
	pa := parseSemverParts(a)
	pb := parseSemverParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

func parseSemverParts(v string) [3]int {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if idx := strings.IndexAny(v, "-+"); idx != -1 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(strings.TrimSpace(parts[i]))
		if err == nil && n >= 0 {
			out[i] = n
		}
	}
	return out
}
