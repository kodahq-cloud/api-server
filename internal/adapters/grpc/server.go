package grpc

import (
	"fmt"
	"net"
	"time"

	kodaapigrpc "github.com/kodahq-cloud/api-server/internal/apps/koda_api/grpc"
	kodadbgrpc "github.com/kodahq-cloud/api-server/internal/apps/koda_db/grpc"
	kodatermgrpc "github.com/kodahq-cloud/api-server/internal/apps/koda_term/grpc"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	platformgrpc "github.com/kodahq-cloud/api-server/internal/platform/grpc"
	"github.com/kodahq-cloud/api-server/internal/platform/grpc/interceptor"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/rs/zerolog/log"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"
)

type Server struct {
	server   *grpc.Server
	listener net.Listener
	cfg      *config.Config
}

func NewServer(
	cfg *config.Config,
	tokenMaker ports.TokenMaker,
	authHandler *platformgrpc.AuthHandler,
	workspaceHandler *kodaapigrpc.WorkspaceHandler,
	projectHandler *kodaapigrpc.ProjectHandler,
	invoiceHandler *platformgrpc.InvoiceHandler,
	eventHandler *kodaapigrpc.EventHandler,
	chatHandler *kodaapigrpc.ChatHandler,
	releaseHandler *platformgrpc.ReleaseHandler,
	feedbackHandler *platformgrpc.FeedbackHandler,
	dbSyncHandler *kodadbgrpc.SyncHandler,
	termSyncHandler *kodatermgrpc.SyncHandler,
	sessionValidators ...ports.SessionValidator,
) (*Server, error) {
	addr := fmt.Sprintf("%s:%s", cfg.GRPCHost, cfg.GRPCPort)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	rateLimitInterceptor := interceptor.NewRateLimitInterceptor(20, time.Minute)
	authInterceptor := interceptor.NewAuthInterceptor(tokenMaker, sessionValidators...)

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(rateLimitInterceptor.Unary(), authInterceptor.Unary()),
		grpc.StreamInterceptor(authInterceptor.Stream()),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			Time:              30 * time.Second,
			Timeout:           10 * time.Second,
			MaxConnectionIdle: 5 * time.Minute,
		}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             15 * time.Second,
			PermitWithoutStream: true,
		}),
	)

	platformgrpc.RegisterServices(grpcServer, platformgrpc.Deps{
		AuthHandler:     authHandler,
		InvoiceHandler:  invoiceHandler,
		ReleaseHandler:  releaseHandler,
		FeedbackHandler: feedbackHandler,
	})
	kodaapigrpc.RegisterServices(grpcServer, kodaapigrpc.Deps{
		WorkspaceHandler: workspaceHandler,
		ProjectHandler:   projectHandler,
		EventHandler:     eventHandler,
		ChatHandler:      chatHandler,
	})
	kodadbgrpc.RegisterServices(grpcServer, dbSyncHandler)
	kodatermgrpc.RegisterServices(grpcServer, termSyncHandler)

	if cfg.AppEnv == "development" {
		reflection.Register(grpcServer)
	}

	return &Server{
		server:   grpcServer,
		listener: listener,
		cfg:      cfg,
	}, nil
}

func (s *Server) Start() error {
	addr := fmt.Sprintf("%s:%s", s.cfg.GRPCHost, s.cfg.GRPCPort)
	log.Info().Str("addr", addr).Msg("gRPC Server listening")
	return s.server.Serve(s.listener)
}

func (s *Server) GracefulStop() {
	s.server.GracefulStop()
}
