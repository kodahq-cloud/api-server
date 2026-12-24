//go:build wireinject
// +build wireinject

package main

import (
	kodaapigrpc "github.com/kodahq-cloud/api-server/internal/apps/koda_api/grpc"
	kodadbgrpc "github.com/kodahq-cloud/api-server/internal/apps/koda_db/grpc"
	kodatermgrpc "github.com/kodahq-cloud/api-server/internal/apps/koda_term/grpc"
	kodaapihandler "github.com/kodahq-cloud/api-server/internal/apps/koda_api/http/handler"
	kodaapirepo "github.com/kodahq-cloud/api-server/internal/apps/koda_api/repository/postgres"
	kodaapiservice "github.com/kodahq-cloud/api-server/internal/apps/koda_api/service"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/cache"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/database"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/email"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/eventbus"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/storage"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/validator"
	platformgrpc "github.com/kodahq-cloud/api-server/internal/platform/grpc"
	platformhandler "github.com/kodahq-cloud/api-server/internal/platform/http/handler"
	customMiddleware "github.com/kodahq-cloud/api-server/internal/platform/http/middleware"
	platformrepo "github.com/kodahq-cloud/api-server/internal/platform/repository/postgres"
	platformservice "github.com/kodahq-cloud/api-server/internal/platform/service"

	"github.com/google/wire"
)

// InfrastructureSet provides shared infrastructure (DB, Redis, crypto, mail, storage).
var InfrastructureSet = wire.NewSet(
	database.NewPostgresDB,
	cache.NewRedisClient,
	cache.NewRedisStore,
	eventbus.NewRedisEventBus,
	validator.NewValidator,
	security.NewPasetoMaker,
	email.NewSMTPEmailSender,
	storage.NewS3Presigner,
)

// PlatformSet provides global platform services shared across all Koda products
// (auth, users, sessions, invoices, payments, vouchers, releases, feedback, admin).
var PlatformSet = wire.NewSet(
	platformrepo.NewUserRepository,
	platformrepo.NewSessionRepository,
	platformrepo.NewInvoiceRepository,
	platformrepo.NewPaymentMethodConfigRepository,
	platformrepo.NewAdminRepository,
	platformrepo.NewReleaseRepository,
	platformrepo.NewFeedbackRepository,
	platformrepo.NewVoucherRepository,
	platformrepo.NewBlogRepository,
	platformrepo.NewProductRepository,
	platformrepo.NewUserIdentityRepository,
	platformrepo.NewDeviceApprovalRepository,
	platformservice.NewUserService,
	platformservice.NewAuthServiceWithRepos,
	platformservice.NewVoucherService,
	platformservice.NewInvoiceServiceWithVoucher,
	platformservice.NewReleaseService,
	platformservice.NewPaymentService,
	platformservice.NewAdminServiceFull,
	customMiddleware.NewSessionValidator,
	platformservice.NewFeedbackService,
	platformservice.NewBlogService,
	platformservice.NewProductService,
	platformhandler.NewUserHandler,
	platformhandler.NewAuthHandler,
	platformhandler.NewInvoiceHandler,
	platformhandler.NewReleaseHandler,
	platformhandler.NewPaymentHandler,
	platformhandler.NewAdminHandler,
	platformhandler.NewFeedbackHandler,
	platformhandler.NewVoucherHandler,
	platformhandler.NewBlogHandler,
	platformhandler.NewProductHandler,
)

// PlatformGRPCSet provides gRPC handlers for the global platform module.
var PlatformGRPCSet = wire.NewSet(
	platformgrpc.NewAuthHandler,
	platformgrpc.NewInvoiceHandler,
	platformgrpc.NewReleaseHandler,
	platformgrpc.NewFeedbackHandler,
)

// KodaAPISet provides Koda API product services (workspaces, projects, requests, caching).
var KodaAPISet = wire.NewSet(
	kodaapirepo.NewWorkspaceRepository,
	kodaapirepo.NewProjectRepository,
	kodaapiservice.NewWorkspaceProvisioner,
	kodaapiservice.NewWorkspaceSubscriptionHook,
	kodaapiservice.NewWorkspaceServiceWithConfig,
	kodaapiservice.NewProjectService,
	kodaapihandler.NewWorkspaceHandler,
	kodaapihandler.NewProjectHandler,
)

// KodaAPIExtraSet provides Koda API services only needed by the full Application (gRPC + write-behind).
var KodaAPIExtraSet = wire.NewSet(
	kodaapirepo.NewChatRepository,
	kodaapirepo.NewActivityRepository,
	kodaapiservice.NewChatService,
	kodaapiservice.NewActivityService,
	kodaapiservice.NewProjectReadCache,
	kodaapiservice.NewWriteBehindBuffer,
	kodaapigrpc.NewWorkspaceHandler,
	kodaapigrpc.NewProjectHandler,
	kodaapigrpc.NewEventHandler,
	kodaapigrpc.NewChatHandler,
)

// KodaDBSet is the placeholder provider set for the upcoming Koda DB product module.
// Add Koda DB repositories, services, and handlers here when ready.
var KodaDBSet = wire.NewSet(
	kodadbgrpc.NewSyncHandler,
)

// KodaTermSet provides Koda Term product gRPC handlers (E2E encrypted workspace sync).
var KodaTermSet = wire.NewSet(
	kodatermgrpc.NewSyncHandler,
)
