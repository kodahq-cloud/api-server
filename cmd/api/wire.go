//go:build wireinject
// +build wireinject

package main

import (
	grpcadapter "github.com/kodahq-cloud/api-server/internal/adapters/grpc"
	httpadapter "github.com/kodahq-cloud/api-server/internal/adapters/http"
	"github.com/kodahq-cloud/api-server/internal/adapters/http/handler"
	"github.com/kodahq-cloud/api-server/internal/adapters/repository/postgres"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/cache"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/database"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/email"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/eventbus"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/storage"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/validator"
	"github.com/kodahq-cloud/api-server/internal/service"

	"github.com/go-chi/chi/v5"
	"github.com/google/wire"
)


func InitializeServer(cfg *config.Config) (*chi.Mux, error) {
	wire.Build(
		database.NewPostgresDB,
		cache.NewRedisClient,
		cache.NewRedisStore,
		eventbus.NewRedisEventBus,
		validator.NewValidator,
		security.NewPasetoMaker,
		email.NewSMTPEmailSender,
		storage.NewS3Presigner,
		postgres.NewUserRepository,
		postgres.NewSessionRepository,
		postgres.NewWorkspaceRepository,
		postgres.NewProjectRepository,
		postgres.NewInvoiceRepository,
		postgres.NewPaymentMethodConfigRepository,
		postgres.NewAdminRepository,
		postgres.NewReleaseRepository,
		postgres.NewChatRepository,
		postgres.NewFeedbackRepository,
		postgres.NewVoucherRepository,
		postgres.NewUserIdentityRepository,
		postgres.NewDeviceApprovalRepository,
		service.NewUserService,
		service.NewWorkspaceServiceWithConfig,
		service.NewProjectService,
		service.NewAuthServiceWithRepos,
		service.NewVoucherService,
		service.NewInvoiceServiceWithVoucher,
		service.NewReleaseService,
		service.NewPaymentService,
		service.NewAdminServiceWithEmail,
		service.NewFeedbackService,
		handler.NewUserHandler,
		handler.NewAuthHandler,
		handler.NewWorkspaceHandler,
		handler.NewProjectHandler,
		handler.NewInvoiceHandler,
		handler.NewReleaseHandler,
		handler.NewPaymentHandler,
		handler.NewAdminHandler,
		handler.NewFeedbackHandler,
		handler.NewVoucherHandler,
		httpadapter.NewRouter,
	)
	return nil, nil
}

func InitializeApplication(cfg *config.Config) (*Application, error) {
	wire.Build(
		database.NewPostgresDB,
		cache.NewRedisClient,
		cache.NewRedisStore,
		eventbus.NewRedisEventBus,
		validator.NewValidator,
		security.NewPasetoMaker,
		email.NewSMTPEmailSender,
		storage.NewS3Presigner,
		postgres.NewUserRepository,
		postgres.NewSessionRepository,
		postgres.NewWorkspaceRepository,
		postgres.NewProjectRepository,
		postgres.NewInvoiceRepository,
		postgres.NewPaymentMethodConfigRepository,
		postgres.NewAdminRepository,
		postgres.NewReleaseRepository,
		postgres.NewChatRepository,
		postgres.NewActivityRepository,
		postgres.NewFeedbackRepository,
		postgres.NewVoucherRepository,
		postgres.NewUserIdentityRepository,
		postgres.NewDeviceApprovalRepository,
		service.NewUserService,
		service.NewWorkspaceServiceWithConfig,
		service.NewProjectService,
		service.NewAuthServiceWithRepos,
		service.NewVoucherService,
		service.NewInvoiceServiceWithVoucher,
		service.NewReleaseService,
		service.NewPaymentService,
		service.NewAdminServiceWithEmail,
		service.NewFeedbackService,
		service.NewChatService,
		service.NewActivityService,
		service.NewProjectReadCache,
		service.NewWriteBehindBuffer,
		handler.NewUserHandler,
		handler.NewAuthHandler,
		handler.NewWorkspaceHandler,
		handler.NewProjectHandler,
		handler.NewInvoiceHandler,
		handler.NewReleaseHandler,
		handler.NewPaymentHandler,
		handler.NewAdminHandler,
		handler.NewFeedbackHandler,
		handler.NewVoucherHandler,
		httpadapter.NewRouter,
		grpcadapter.NewAuthHandler,
		grpcadapter.NewWorkspaceHandler,
		grpcadapter.NewProjectHandler,
		grpcadapter.NewInvoiceHandler,
		grpcadapter.NewEventHandler,
		grpcadapter.NewChatHandler,
		grpcadapter.NewReleaseHandler,
		grpcadapter.NewFeedbackHandler,
		grpcadapter.NewServer,
		NewApplication,
	)
	return nil, nil
}
