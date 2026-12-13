package ports

import (
	"context"

	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
)

// EventBus defines the port for publishing and subscribing to realtime workspace and project chat events
type EventBus interface {
	PublishWorkspaceEvent(ctx context.Context, workspaceID string, event *pb.WorkspaceEvent) error
	SubscribeWorkspaceEvents(ctx context.Context, workspaceIDs []string) (<-chan *pb.WorkspaceEvent, func(), error)
	PublishChatMessage(ctx context.Context, projectID string, msg *pb.ChatMessage) error
	SubscribeChatMessages(ctx context.Context, projectID string) (<-chan *pb.ChatMessage, func(), error)
}
