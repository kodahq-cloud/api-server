package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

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

func (r *releaseRepository) GetLatestRelease(ctx context.Context, product string) (*domain.AppRelease, error) {
	productID := domain.ResolveReleaseProductID(product)
	query, args, err := r.builder.
		Select("id", "product_id", "version", "title", "changelog", "is_latest", "status", "released_at", "created_at", "updated_at").
		From("app_releases").
		Where(sq.Eq{"product_id": productID, "is_latest": true, "status": domain.ReleaseStatusApproved}).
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
				Select("id", "product_id", "version", "title", "changelog", "is_latest", "status", "released_at", "created_at", "updated_at").
				From("app_releases").
				Where(sq.Eq{"product_id": productID, "status": domain.ReleaseStatusApproved}).
				OrderBy("released_at DESC").
				Limit(1).
				ToSql()
			if err2 := r.db.GetContext(ctx, &rel, fallbackQuery, fArgs...); err2 != nil {
				return nil, fmt.Errorf("no approved releases found: %w", err2)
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

func (r *releaseRepository) GetReleaseByVersion(ctx context.Context, product, version string) (*domain.AppRelease, error) {
	productID := domain.ResolveReleaseProductID(product)
	query, args, err := r.builder.
		Select("id", "product_id", "version", "title", "changelog", "is_latest", "status", "released_at", "created_at", "updated_at").
		From("app_releases").
		Where(sq.Eq{"product_id": productID, "version": version, "status": domain.ReleaseStatusApproved}).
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

func (r *releaseRepository) ListReleases(ctx context.Context, product string, platform *domain.ReleasePlatform) ([]*domain.AppRelease, error) {
	productID := domain.ResolveReleaseProductID(product)
	queryBuilder := r.builder.
		Select("id", "product_id", "version", "title", "changelog", "is_latest", "status", "released_at", "created_at", "updated_at").
		From("app_releases").
		Where(sq.Eq{"product_id": productID, "status": domain.ReleaseStatusApproved}).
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

func (r *releaseRepository) ListReleasesPaginated(ctx context.Context, product string, platform *domain.ReleasePlatform, page, limit int) ([]*domain.AppRelease, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	offset := (page - 1) * limit
	productID := domain.ResolveReleaseProductID(product)

	countBuilder := r.builder.
		Select("COUNT(*)").
		From("app_releases").
		Where(sq.Eq{"product_id": productID, "status": domain.ReleaseStatusApproved})

	listBuilder := r.builder.
		Select("id", "product_id", "version", "title", "changelog", "is_latest", "status", "released_at", "created_at", "updated_at").
		From("app_releases").
		Where(sq.Eq{"product_id": productID, "status": domain.ReleaseStatusApproved}).
		OrderBy("released_at DESC").
		Limit(uint64(limit)).
		Offset(uint64(offset))

	if platform != nil && *platform != "" {
		platformFilter := sq.Expr("EXISTS (SELECT 1 FROM app_release_downloads d WHERE d.release_id = app_releases.id AND d.platform = ?)", string(*platform))
		countBuilder = countBuilder.Where(platformFilter)
		listBuilder = listBuilder.Where(platformFilter)
	}

	countQuery, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build count query for releases: %w", err)
	}

	var total int
	if err := r.db.GetContext(ctx, &total, countQuery, countArgs...); err != nil {
		return nil, 0, fmt.Errorf("failed to count releases: %w", err)
	}

	if total == 0 {
		return []*domain.AppRelease{}, 0, nil
	}

	query, args, err := listBuilder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build paginated query for releases: %w", err)
	}

	var releases []*domain.AppRelease
	if err := r.db.SelectContext(ctx, &releases, query, args...); err != nil {
		return nil, 0, fmt.Errorf("failed to select paginated releases: %w", err)
	}

	for _, rel := range releases {
		downloads, err := r.GetDownloadsByReleaseID(ctx, rel.ID)
		if err != nil {
			return nil, 0, err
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

	return releases, total, nil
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

	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to increment download count: %w", err)
	}

	if rows, err := res.RowsAffected(); err == nil && rows > 0 {
		_, _ = r.db.ExecContext(
			ctx,
			`INSERT INTO app_release_download_events (id, download_id, created_at) VALUES ($1, $2, CURRENT_TIMESTAMP)`,
			newUUID(),
			downloadID,
		)
	}

	return nil
}

func (r *releaseRepository) RecordDesktopHeartbeat(ctx context.Context, clientID, appVersion, platform string) error {
	query := `
		INSERT INTO desktop_active_sessions (id, client_id, visit_date, app_version, platform, first_seen_at, last_seen_at)
		VALUES ($1, $2, (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date, $3, $4, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT (client_id, visit_date)
		DO UPDATE SET
			app_version = CASE WHEN EXCLUDED.app_version != '' THEN EXCLUDED.app_version ELSE desktop_active_sessions.app_version END,
			platform = CASE WHEN EXCLUDED.platform != '' THEN EXCLUDED.platform ELSE desktop_active_sessions.platform END,
			last_seen_at = CURRENT_TIMESTAMP
	`
	_, err := r.db.ExecContext(ctx, query, newUUID(), clientID, appVersion, platform)
	return err
}

func (r *releaseRepository) PublishRelease(ctx context.Context, rel *domain.AppRelease, downloads []domain.AppReleaseDownload) (*domain.AppRelease, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin publish release transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	productID := domain.ResolveReleaseProductID(rel.ProductID)

	var prevStatus string
	err = tx.GetContext(ctx, &prevStatus, `SELECT status FROM app_releases WHERE product_id = $1 AND version = $2`, productID, rel.Version)
	action := "published"
	if err == nil {
		action = "resubmitted"
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("failed to check existing release: %w", err)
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
		status = domain.ReleaseStatusPending
	}

	var saved domain.AppRelease
	err = tx.QueryRowxContext(ctx, `
		INSERT INTO app_releases (id, product_id, version, title, changelog, is_latest, status, released_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, FALSE, $6, $7, $8, $8)
		ON CONFLICT (product_id, version) DO UPDATE SET
			title = EXCLUDED.title,
			changelog = EXCLUDED.changelog,
			is_latest = FALSE,
			status = EXCLUDED.status,
			released_at = EXCLUDED.released_at,
			updated_at = CURRENT_TIMESTAMP
		RETURNING id, product_id, version, title, changelog, is_latest, status, released_at, created_at, updated_at
	`, releaseID, productID, rel.Version, rel.Title, rel.Changelog, status, releasedAt, now).StructScan(&saved)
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

	histID, err := uuid.NewV7()
	if err != nil {
		histID = uuid.New()
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO app_release_histories (id, release_id, from_status, to_status, action, actor_id, actor_name, note, created_at)
		VALUES ($1, $2, $3, $4, $5, NULL, 'CI/CD', '', $6)
	`, histID.String(), saved.ID, prevStatus, saved.Status, action, now); err != nil {
		return nil, fmt.Errorf("failed to insert app_release_histories: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit publish release transaction: %w", err)
	}

	saved.Downloads = savedDownloads
	return &saved, nil
}

func (r *releaseRepository) ListReleasesByStatus(ctx context.Context, status string) ([]*domain.AppRelease, error) {
	queryBuilder := r.builder.
		Select("id", "product_id", "version", "title", "changelog", "is_latest", "status", "released_at", "created_at", "updated_at").
		From("app_releases").
		OrderBy("released_at DESC")

	if status != "" {
		queryBuilder = queryBuilder.Where(sq.Eq{"status": status})
	}

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build admin list releases query: %w", err)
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
		rel.Downloads = downloads
	}

	return releases, nil
}

func (r *releaseRepository) ListReleasesPaginatedByFilter(ctx context.Context, status string, productIDs []string, page, limit int) ([]*domain.AppRelease, int, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	countBuilder := r.builder.Select("COUNT(*)").From("app_releases")
	queryBuilder := r.builder.
		Select("id", "product_id", "version", "title", "changelog", "is_latest", "status", "released_at", "created_at", "updated_at").
		From("app_releases").
		OrderBy("released_at DESC")

	if status != "" {
		countBuilder = countBuilder.Where(sq.Eq{"status": status})
		queryBuilder = queryBuilder.Where(sq.Eq{"status": status})
	}
	if len(productIDs) > 0 {
		countBuilder = countBuilder.Where(sq.Eq{"product_id": productIDs})
		queryBuilder = queryBuilder.Where(sq.Eq{"product_id": productIDs})
	}

	countSQL, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build admin count releases query: %w", err)
	}
	var total int
	if err := r.db.GetContext(ctx, &total, countSQL, countArgs...); err != nil {
		return nil, 0, fmt.Errorf("failed to count releases: %w", err)
	}

	offset := (page - 1) * limit
	query, args, err := queryBuilder.
		Limit(uint64(limit)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build admin paginated releases query: %w", err)
	}

	var releases []*domain.AppRelease
	if err := r.db.SelectContext(ctx, &releases, query, args...); err != nil {
		return nil, 0, fmt.Errorf("failed to select paginated releases: %w", err)
	}

	for _, rel := range releases {
		downloads, err := r.GetDownloadsByReleaseID(ctx, rel.ID)
		if err != nil {
			return nil, 0, err
		}
		rel.Downloads = downloads
	}

	return releases, total, nil
}

func (r *releaseRepository) GetReleaseByIDOrVersion(ctx context.Context, idOrVersion string) (*domain.AppRelease, error) {
	trimmed := strings.TrimSpace(idOrVersion)
	normVersion := strings.TrimPrefix(trimmed, "v")

	var rel domain.AppRelease
	var err error
	if _, parseErr := uuid.Parse(trimmed); parseErr == nil {
		err = r.db.GetContext(ctx, &rel, `
			SELECT id, product_id, version, title, changelog, is_latest, status, released_at, created_at, updated_at
			FROM app_releases
			WHERE id = $1 OR version = $2
			LIMIT 1
		`, trimmed, normVersion)
	} else {
		err = r.db.GetContext(ctx, &rel, `
			SELECT id, product_id, version, title, changelog, is_latest, status, released_at, created_at, updated_at
			FROM app_releases
			WHERE version = $1 OR version = $2
			LIMIT 1
		`, trimmed, normVersion)
	}
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get release: %w", err)
	}

	downloads, err := r.GetDownloadsByReleaseID(ctx, rel.ID)
	if err != nil {
		return nil, err
	}
	rel.Downloads = downloads

	histories, err := r.GetHistoriesByReleaseID(ctx, rel.ID)
	if err != nil {
		return nil, err
	}
	rel.Histories = histories

	return &rel, nil
}

func (r *releaseRepository) GetHistoriesByReleaseID(ctx context.Context, releaseID string) ([]domain.AppReleaseHistory, error) {
	query := `
		SELECT
			h.id,
			h.release_id,
			h.from_status,
			h.to_status,
			h.action,
			h.actor_id,
			COALESCE(NULLIF(a.name, ''), h.actor_name, '') AS actor_name,
			COALESCE(a.email, '') AS actor_email,
			h.note,
			h.created_at
		FROM app_release_histories h
		LEFT JOIN admins a ON a.id = h.actor_id
		WHERE h.release_id = $1
		ORDER BY h.created_at DESC
	`

	var histories []domain.AppReleaseHistory
	if err := r.db.SelectContext(ctx, &histories, query, releaseID); err != nil {
		return nil, fmt.Errorf("failed to select release histories: %w", err)
	}
	return histories, nil
}

func (r *releaseRepository) lockReleaseForUpdate(ctx context.Context, tx *sqlx.Tx, idOrVersion string) (*domain.AppRelease, error) {
	trimmed := strings.TrimSpace(idOrVersion)
	normVersion := strings.TrimPrefix(trimmed, "v")

	var current domain.AppRelease
	var err error
	if _, parseErr := uuid.Parse(trimmed); parseErr == nil {
		err = tx.GetContext(ctx, &current, `
			SELECT id, product_id, version, title, changelog, is_latest, status, released_at, created_at, updated_at
			FROM app_releases
			WHERE id = $1 OR version = $2
			FOR UPDATE
		`, trimmed, normVersion)
	} else {
		err = tx.GetContext(ctx, &current, `
			SELECT id, product_id, version, title, changelog, is_latest, status, released_at, created_at, updated_at
			FROM app_releases
			WHERE version = $1 OR version = $2
			FOR UPDATE
		`, trimmed, normVersion)
	}
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to lock release for update: %w", err)
	}
	return &current, nil
}

func (r *releaseRepository) UpdateReleaseChangelog(ctx context.Context, idOrVersion, changelog string, releasedAt *time.Time) (*domain.AppRelease, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin update release changelog transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	current, err := r.lockReleaseForUpdate(ctx, tx, idOrVersion)
	if err != nil {
		return nil, err
	}

	var updated domain.AppRelease
	err = tx.QueryRowxContext(ctx, `
		UPDATE app_releases
		SET changelog = $1, released_at = COALESCE($2, released_at), updated_at = CURRENT_TIMESTAMP
		WHERE id = $3
		RETURNING id, product_id, version, title, changelog, is_latest, status, released_at, created_at, updated_at
	`, changelog, releasedAt, current.ID).StructScan(&updated)
	if err != nil {
		return nil, fmt.Errorf("failed to update release changelog: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit release changelog update: %w", err)
	}

	downloads, err := r.GetDownloadsByReleaseID(ctx, updated.ID)
	if err != nil {
		return nil, err
	}
	updated.Downloads = downloads

	histories, err := r.GetHistoriesByReleaseID(ctx, updated.ID)
	if err != nil {
		return nil, err
	}
	updated.Histories = histories

	return &updated, nil
}

func (r *releaseRepository) UpdateReleaseStatus(ctx context.Context, idOrVersion, newStatus, actorID, actorName, note string, setLatest bool) (*domain.AppRelease, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin update release status transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	current, err := r.lockReleaseForUpdate(ctx, tx, idOrVersion)
	if err != nil {
		return nil, err
	}

	nextLatest := current.IsLatest
	if newStatus == domain.ReleaseStatusApproved {
		if setLatest {
			if _, err := tx.ExecContext(ctx, `UPDATE app_releases SET is_latest = FALSE, updated_at = CURRENT_TIMESTAMP WHERE is_latest = TRUE AND product_id = $1 AND id != $2`, current.ProductID, current.ID); err != nil {
				return nil, fmt.Errorf("failed to clear previous latest release: %w", err)
			}
			nextLatest = true
		}
	} else if newStatus == domain.ReleaseStatusRejected || newStatus == domain.ReleaseStatusPending {
		nextLatest = false
	}

	var updated domain.AppRelease
	err = tx.QueryRowxContext(ctx, `
		UPDATE app_releases
		SET status = $1, is_latest = $2, updated_at = CURRENT_TIMESTAMP
		WHERE id = $3
		RETURNING id, product_id, version, title, changelog, is_latest, status, released_at, created_at, updated_at
	`, newStatus, nextLatest, current.ID).StructScan(&updated)
	if err != nil {
		return nil, fmt.Errorf("failed to update release status: %w", err)
	}

	histID, err := uuid.NewV7()
	if err != nil {
		histID = uuid.New()
	}
	var actorIDPtr *string
	resolvedActorName := strings.TrimSpace(actorName)
	if strings.TrimSpace(actorID) != "" {
		a := strings.TrimSpace(actorID)
		actorIDPtr = &a
		var adminName string
		if nameErr := tx.GetContext(ctx, &adminName, `SELECT name FROM admins WHERE id = $1`, a); nameErr == nil && strings.TrimSpace(adminName) != "" {
			resolvedActorName = strings.TrimSpace(adminName)
		}
	}
	action := newStatus
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO app_release_histories (id, release_id, from_status, to_status, action, actor_id, actor_name, note, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, CURRENT_TIMESTAMP)
	`, histID.String(), updated.ID, current.Status, newStatus, action, actorIDPtr, resolvedActorName, strings.TrimSpace(note)); err != nil {
		return nil, fmt.Errorf("failed to insert release history: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit release status update: %w", err)
	}

	downloads, err := r.GetDownloadsByReleaseID(ctx, updated.ID)
	if err != nil {
		return nil, err
	}
	updated.Downloads = downloads

	histories, err := r.GetHistoriesByReleaseID(ctx, updated.ID)
	if err != nil {
		return nil, err
	}
	updated.Histories = histories

	return &updated, nil
}

func (r *releaseRepository) DeleteRelease(ctx context.Context, idOrVersion string) error {
	clean := strings.TrimSpace(strings.TrimPrefix(idOrVersion, "v"))
	res, err := r.db.ExecContext(ctx, `
		DELETE FROM app_releases
		WHERE id::text = $1 OR version = $2
	`, strings.TrimSpace(idOrVersion), clean)
	if err != nil {
		return fmt.Errorf("failed to delete release: %w", err)
	}
	rows, err := res.RowsAffected()
	if err == nil && rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}
