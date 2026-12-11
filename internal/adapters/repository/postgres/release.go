package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/kodahq-cloud/api-server/internal/domain"
	"github.com/kodahq-cloud/api-server/internal/ports"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type releaseRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewReleaseRepository(db *sqlx.DB) ports.ReleaseRepository {
	return &releaseRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func (r *releaseRepository) GetLatestRelease(ctx context.Context) (*domain.AppRelease, error) {
	query, args, err := r.builder.
		Select("id", "version", "title", "changelog", "is_latest", "status", "released_at", "created_at", "updated_at").
		From("app_releases").
		Where(sq.Eq{"is_latest": true, "status": "published"}).
		OrderBy("released_at DESC").
		Limit(1).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build query for latest release: %w", err)
	}

	var rel domain.AppRelease
	if err := r.db.GetContext(ctx, &rel, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Fallback to highest released_at if is_latest wasn't marked
			fallbackQuery, fArgs, _ := r.builder.
				Select("id", "version", "title", "changelog", "is_latest", "status", "released_at", "created_at", "updated_at").
				From("app_releases").
				Where(sq.Eq{"status": "published"}).
				OrderBy("released_at DESC").
				Limit(1).
				ToSql()
			if err2 := r.db.GetContext(ctx, &rel, fallbackQuery, fArgs...); err2 != nil {
				return nil, fmt.Errorf("no published releases found: %w", err2)
			}
		} else {
			return nil, fmt.Errorf("failed to get latest release: %w", err)
		}
	}

	downloads, err := r.GetDownloadsByReleaseID(ctx, rel.ID)
	if err != nil {
		return nil, err
	}
	rel.Downloads = downloads

	return &rel, nil
}

func (r *releaseRepository) GetReleaseByVersion(ctx context.Context, version string) (*domain.AppRelease, error) {
	query, args, err := r.builder.
		Select("id", "version", "title", "changelog", "is_latest", "status", "released_at", "created_at", "updated_at").
		From("app_releases").
		Where(sq.Eq{"version": version}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build query for release by version: %w", err)
	}

	var rel domain.AppRelease
	if err := r.db.GetContext(ctx, &rel, query, args...); err != nil {
		return nil, fmt.Errorf("failed to get release by version: %w", err)
	}

	downloads, err := r.GetDownloadsByReleaseID(ctx, rel.ID)
	if err != nil {
		return nil, err
	}
	rel.Downloads = downloads

	return &rel, nil
}

func (r *releaseRepository) ListReleases(ctx context.Context, platform *domain.ReleasePlatform) ([]*domain.AppRelease, error) {
	queryBuilder := r.builder.
		Select("id", "version", "title", "changelog", "is_latest", "status", "released_at", "created_at", "updated_at").
		From("app_releases").
		Where(sq.Eq{"status": "published"}).
		OrderBy("released_at DESC")

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build query for listing releases: %w", err)
	}

	var releases []*domain.AppRelease
	if err := r.db.SelectContext(ctx, &releases, query, args...); err != nil {
		return nil, fmt.Errorf("failed to select releases: %w", err)
	}

	for _, rel := range releases {
		downloads, err := r.GetDownloadsByReleaseID(ctx, rel.ID)
		if err != nil {
			return nil, err
		}

		if platform != nil && *platform != "" {
			var filtered []domain.AppReleaseDownload
			for _, d := range downloads {
				if d.Platform == *platform {
					filtered = append(filtered, d)
				}
			}
			rel.Downloads = filtered
		} else {
			rel.Downloads = downloads
		}
	}

	return releases, nil
}

func (r *releaseRepository) GetDownloadsByReleaseID(ctx context.Context, releaseID string) ([]domain.AppReleaseDownload, error) {
	query, args, err := r.builder.
		Select("id", "release_id", "platform", "arch", "package_type", "file_name", "download_url", "file_size_bytes", "checksum_sha256", "download_count", "created_at").
		From("app_release_downloads").
		Where(sq.Eq{"release_id": releaseID}).
		OrderBy("platform ASC, package_type ASC, arch ASC").
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build query for downloads: %w", err)
	}

	var downloads []domain.AppReleaseDownload
	if err := r.db.SelectContext(ctx, &downloads, query, args...); err != nil {
		return nil, fmt.Errorf("failed to select release downloads: %w", err)
	}

	return downloads, nil
}

func (r *releaseRepository) IncrementDownloadCount(ctx context.Context, downloadID string) error {
	query, args, err := r.builder.
		Update("app_release_downloads").
		Set("download_count", sq.Expr("download_count + 1")).
		Where(sq.Eq{"id": downloadID}).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build increment download query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to increment download count: %w", err)
	}

	return nil
}

func (r *releaseRepository) PublishRelease(ctx context.Context, rel *domain.AppRelease, downloads []domain.AppReleaseDownload) (*domain.AppRelease, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin publish release transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if rel.IsLatest {
		if _, err := tx.ExecContext(ctx, `UPDATE app_releases SET is_latest = FALSE, updated_at = CURRENT_TIMESTAMP WHERE is_latest = TRUE`); err != nil {
			return nil, fmt.Errorf("failed to clear previous latest release: %w", err)
		}
	}

	releaseID := rel.ID
	if releaseID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.New()
		}
		releaseID = id.String()
	}

	now := time.Now().UTC()
	releasedAt := rel.ReleasedAt
	if releasedAt.IsZero() {
		releasedAt = now
	}
	status := rel.Status
	if status == "" {
		status = "published"
	}

	var saved domain.AppRelease
	err = tx.QueryRowxContext(ctx, `
		INSERT INTO app_releases (id, version, title, changelog, is_latest, status, released_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		ON CONFLICT (version) DO UPDATE SET
			title = EXCLUDED.title,
			changelog = EXCLUDED.changelog,
			is_latest = EXCLUDED.is_latest,
			status = EXCLUDED.status,
			released_at = EXCLUDED.released_at,
			updated_at = CURRENT_TIMESTAMP
		RETURNING id, version, title, changelog, is_latest, status, released_at, created_at, updated_at
	`, releaseID, rel.Version, rel.Title, rel.Changelog, rel.IsLatest, status, releasedAt, now).StructScan(&saved)
	if err != nil {
		return nil, fmt.Errorf("failed to upsert app_releases: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM app_release_downloads WHERE release_id = $1`, saved.ID); err != nil {
		return nil, fmt.Errorf("failed to clear existing release downloads: %w", err)
	}

	savedDownloads := make([]domain.AppReleaseDownload, 0, len(downloads))
	for _, d := range downloads {
		dlID := d.ID
		if dlID == "" {
			id, err := uuid.NewV7()
			if err != nil {
				id = uuid.New()
			}
			dlID = id.String()
		}
		var savedDL domain.AppReleaseDownload
		err = tx.QueryRowxContext(ctx, `
			INSERT INTO app_release_downloads (id, release_id, platform, arch, package_type, file_name, download_url, file_size_bytes, checksum_sha256, download_count, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 0, $10)
			RETURNING id, release_id, platform, arch, package_type, file_name, download_url, file_size_bytes, checksum_sha256, download_count, created_at
		`, dlID, saved.ID, d.Platform, d.Arch, d.PackageType, d.FileName, d.DownloadURL, d.FileSizeBytes, d.ChecksumSHA256, now).StructScan(&savedDL)
		if err != nil {
			return nil, fmt.Errorf("failed to insert app_release_downloads (%s): %w", d.FileName, err)
		}
		savedDownloads = append(savedDownloads, savedDL)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit publish release transaction: %w", err)
	}

	saved.Downloads = savedDownloads
	return &saved, nil
}
