package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kodahq-cloud/api-server/database/migration"
	grpcadapter "github.com/kodahq-cloud/api-server/internal/adapters/grpc"
	kodaapiports "github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	kodaapiservice "github.com/kodahq-cloud/api-server/internal/apps/koda_api/service"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/logger"

	"github.com/go-chi/chi/v5"
	"github.com/getsentry/sentry-go"
	"github.com/rs/zerolog/log"
)

type Application struct {
	Router            *chi.Mux
	GRPCServer        *grpcadapter.Server
	Config            *config.Config
	WorkspaceService  kodaapiports.WorkspaceService
	ProjectService    kodaapiports.ProjectService
	ActivityService   kodaapiports.ActivityService
	WriteBehindBuffer *kodaapiservice.WriteBehindBuffer
}

func NewApplication(
	router *chi.Mux,
	grpcServer *grpcadapter.Server,
	cfg *config.Config,
	workspaceService kodaapiports.WorkspaceService,
	projectService kodaapiports.ProjectService,
	activityService kodaapiports.ActivityService,
	readCache kodaapiservice.ProjectReadCache,
	writeBehindBuffer *kodaapiservice.WriteBehindBuffer,
) *Application {
	if s, ok := projectService.(interface{ SetWriteBehind(kodaapiservice.WriteBehindQueue) }); ok && writeBehindBuffer != nil {
		s.SetWriteBehind(writeBehindBuffer)
	}
	if s, ok := projectService.(interface{ SetReadCache(kodaapiservice.ProjectReadCache) }); ok && readCache != nil {
		s.SetReadCache(readCache)
	}
	if s, ok := activityService.(interface{ SetWriteBehind(kodaapiservice.WriteBehindQueue) }); ok && writeBehindBuffer != nil {
		s.SetWriteBehind(writeBehindBuffer)
	}
	if writeBehindBuffer != nil && readCache != nil {
		writeBehindBuffer.SetReadCache(readCache)
	}
	return &Application{
		Router:            router,
		GRPCServer:        grpcServer,
		Config:            cfg,
		WorkspaceService:  workspaceService,
		ProjectService:    projectService,
		ActivityService:   activityService,
		WriteBehindBuffer: writeBehindBuffer,
	}
}

func main() {
	// 1. Load Configuration via Viper
	cfg, err := config.LoadConfig(".")
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to load configuration")
	}

	// 2. Initialize Zerolog Logger
	logApp := logger.InitLogger(cfg.AppEnv)
	logApp.Info().Str("env", cfg.AppEnv).Msg("Starting application server (Dual Mode: REST + gRPC)")

	// 2.1 Initialize Sentry Error & Crash Reporting if configured
	if cfg.SentryDSN != "" {
		if err := sentry.Init(sentry.ClientOptions{
			Dsn:         cfg.SentryDSN,
			Environment: cfg.AppEnv,
			Release:     "koda-api-server",
		}); err != nil {
			logApp.Warn().Err(err).Msg("Failed to initialize Sentry on server")
		} else {
			logApp.Info().Msg("Sentry initialized successfully on server")
			defer sentry.Flush(2 * time.Second)
		}
	}

	// 3. Run Database Migrations (golang-migrate)
	if err := migration.RunMigrations(cfg.MigrationURL()); err != nil {
		log.Warn().Err(err).Msg("Database migration returned warning/error (verify DB connection)")
	}

	// 4. Initialize Dependency Injection Graph via Google Wire
	app, err := InitializeApplication(cfg)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize server dependencies")
	}

	// Start Workspace background cleaner (Daily 01:00 AM hard delete)
	cleanerCtx, cleanerCancel := context.WithCancel(context.Background())
	defer cleanerCancel()
	kodaapiservice.StartWorkspaceCleaner(cleanerCtx, app.WorkspaceService)
	// Purge activity history beyond the retention window (7 days Free, 60 days Pro)
	kodaapiservice.StartActivityCleaner(cleanerCtx, app.ActivityService)
	// Start Redis write-behind buffer worker (flushes every 4s or 500 items)
	if app.WriteBehindBuffer != nil {
		app.WriteBehindBuffer.Start(cleanerCtx)
	}

	// 5. Configure HTTP Server (RESTful API & Webhooks)
	httpSrv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      app.Router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// 6. Start HTTP Server asynchronously
	go func() {
		logApp.Info().Str("port", cfg.Port).Msg("HTTP REST server listening (for Webhooks & Callbacks)")
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logApp.Fatal().Err(err).Msg("HTTP server crashed")
		}
	}()

	// 7. Start gRPC Server asynchronously
	go func() {
		if err := app.GRPCServer.Start(); err != nil {
			logApp.Fatal().Err(err).Msg("gRPC server crashed")
		}
	}()

	// 8. Graceful Shutdown listener
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logApp.Info().Msg("Shutting down servers gracefully...")

	cleanerCancel()

	// Graceful stop gRPC server
	app.GRPCServer.GracefulStop()
	logApp.Info().Msg("gRPC server stopped")

	// Graceful stop HTTP server
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := httpSrv.Shutdown(ctx); err != nil {
		logApp.Error().Err(err).Msg("HTTP server forced to shutdown")
	}

	if app.WriteBehindBuffer != nil {
		wbCtx, wbCancel := context.WithTimeout(context.Background(), 15*time.Second)
		app.WriteBehindBuffer.Stop(wbCtx)
		wbCancel()
		logApp.Info().Msg("Write-behind buffer flushed and stopped")
	}

	logApp.Info().Msg("Application stopped gracefully")
}
