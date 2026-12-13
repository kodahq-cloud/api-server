package grpc

import (
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
	"google.golang.org/grpc"
)

// Deps are the gRPC handlers of the Koda API product module.
type Deps struct {
	WorkspaceHandler *WorkspaceHandler
	ProjectHandler   *ProjectHandler
	EventHandler     *EventHandler
	ChatHandler      *ChatHandler
}

// RegisterServices registers Koda API product gRPC services
// (workspaces, projects, sync events, chat).
func RegisterServices(srv *grpc.Server, d Deps) {
	pb.RegisterWorkspaceServiceServer(srv, d.WorkspaceHandler)
	pb.RegisterProjectServiceServer(srv, d.ProjectHandler)
	pb.RegisterEventServiceServer(srv, d.EventHandler)
	pb.RegisterChatServiceServer(srv, d.ChatHandler)
}
