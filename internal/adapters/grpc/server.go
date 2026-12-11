package grpc

import (
	"fmt"
	"net"
	"time"

	"github.com/kodahq-cloud/api-server/internal/adapters/grpc/interceptor"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/ports"

	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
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
	authHandler *AuthHandler,
	workspaceHandler *WorkspaceHandler,
	projectHandler *ProjectHandler,
	invoiceHandler *InvoiceHandler,
	eventHandler *EventHandler,
	chatHandler *ChatHandler,
	releaseHandler *ReleaseHandler,
	feedbackHandler *FeedbackHandler,
) (*Server, error) {
	addr := fmt.Sprintf("%s:%s", cfg.GRPCHost, cfg.GRPCPort)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	authInterceptor := interceptor.NewAuthInterceptor(tokenMaker)

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(authInterceptor.Unary()),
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

	pb.RegisterAuthServiceServer(grpcServer, authHandler)
	pb.RegisterWorkspaceServiceServer(grpcServer, workspaceHandler)
	pb.RegisterProjectServiceServer(grpcServer, projectHandler)
	pb.RegisterInvoiceServiceServer(grpcServer, invoiceHandler)
	pb.RegisterEventServiceServer(grpcServer, eventHandler)
	pb.RegisterChatServiceServer(grpcServer, chatHandler)
	pb.RegisterReleaseServiceServer(grpcServer, releaseHandler)
	if feedbackHandler != nil {
		pb.RegisterFeedbackServiceServer(grpcServer, feedbackHandler)
	}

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
