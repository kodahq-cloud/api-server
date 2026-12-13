package service

import (
	"context"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"

	"github.com/rs/zerolog/log"
)

// StartWorkspaceCleaner launches a daily background task to purge soft-deleted workspaces older than 30 days.
func StartWorkspaceCleaner(ctx context.Context, wsSvc ports.WorkspaceService) {
	go func() {
		log.Info().Msg("Workspace cleaner background worker initialized")

		for {
			now := time.Now().UTC()
			// Calculate next run at 01:00 AM UTC
			nextRun := time.Date(now.Year(), now.Month(), now.Day(), 1, 0, 0, 0, time.UTC)
			if !nextRun.After(now) {
				nextRun = nextRun.Add(24 * time.Hour)
			}

			waitDuration := nextRun.Sub(now)
			log.Debug().Time("next_run", nextRun).Dur("wait", waitDuration).Msg("Workspace cleaner scheduled")

			select {
			case <-ctx.Done():
				log.Info().Msg("Workspace cleaner stopped")
				return
			case <-time.After(waitDuration):
				cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				deletedCount, err := wsSvc.HardDeleteExpiredWorkspaces(cleanupCtx)
				cancel()

				if err != nil {
					log.Error().Err(err).Msg("Error during automated workspace hard delete cleanup")
				} else if deletedCount > 0 {
					log.Info().Int64("count", deletedCount).Msg("Automated cleanup: hard-deleted expired soft-deleted workspaces (>30 days)")
				}
			}
		}
	}()
}
