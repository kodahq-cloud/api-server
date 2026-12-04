package eventbus

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/kodahq-cloud/api-server/internal/ports"

	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"
)

type redisEventBus struct {
	client *redis.Client
}

// NewRedisEventBus creates a new EventBus backed by Redis Pub/Sub
func NewRedisEventBus(client *redis.Client) ports.EventBus {
	return &redisEventBus{client: client}
}

func (b *redisEventBus) PublishWorkspaceEvent(ctx context.Context, workspaceID string, event *pb.WorkspaceEvent) error {
	channel := fmt.Sprintf("koda-api:workspace:%s:events", workspaceID)
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal workspace event: %w", err)
	}

	return b.client.Publish(ctx, channel, data).Err()
}

func (b *redisEventBus) SubscribeWorkspaceEvents(ctx context.Context, workspaceIDs []string) (<-chan *pb.WorkspaceEvent, func(), error) {
	channels := make([]string, len(workspaceIDs))
	for i, wsID := range workspaceIDs {
		channels[i] = fmt.Sprintf("koda-api:workspace:%s:events", wsID)
	}

	pubsub := b.client.Subscribe(ctx, channels...)

	// Confirm subscription is active
	_, err := pubsub.Receive(ctx)
	if err != nil {
		_ = pubsub.Close()
		return nil, nil, fmt.Errorf("failed to subscribe to channels: %w", err)
	}

	outChan := make(chan *pb.WorkspaceEvent, 100)
	var once sync.Once

	cleanup := func() {
		once.Do(func() {
			_ = pubsub.Close()
			close(outChan)
		})
	}

	go func() {
		ch := pubsub.Channel()
		for {
			select {
			case <-ctx.Done():
				cleanup()
				return
			case msg, ok := <-ch:
				if !ok {
					cleanup()
					return
				}

				var event pb.WorkspaceEvent
				if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
					log.Warn().Err(err).Str("payload", msg.Payload).Msg("Failed to unmarshal workspace event from pubsub")
					continue
				}

				select {
				case outChan <- &event:
				case <-ctx.Done():
					cleanup()
					return
				}
			}
		}
	}()

	return outChan, cleanup, nil
}

func (b *redisEventBus) PublishChatMessage(ctx context.Context, projectID string, msg *pb.ChatMessage) error {
	channel := fmt.Sprintf("koda-api:project:%s:chat", projectID)
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal chat message: %w", err)
	}

	return b.client.Publish(ctx, channel, data).Err()
}

func (b *redisEventBus) SubscribeChatMessages(ctx context.Context, projectID string) (<-chan *pb.ChatMessage, func(), error) {
	channel := fmt.Sprintf("koda-api:project:%s:chat", projectID)
	pubsub := b.client.Subscribe(ctx, channel)

	// Confirm subscription is active
	_, err := pubsub.Receive(ctx)
	if err != nil {
		_ = pubsub.Close()
		return nil, nil, fmt.Errorf("failed to subscribe to chat channel %s: %w", channel, err)
	}

	outChan := make(chan *pb.ChatMessage, 100)
	var once sync.Once

	cleanup := func() {
		once.Do(func() {
			_ = pubsub.Close()
			close(outChan)
		})
	}

	go func() {
		ch := pubsub.Channel()
		for {
			select {
			case <-ctx.Done():
				cleanup()
				return
			case msg, ok := <-ch:
				if !ok {
					cleanup()
					return
				}

				var chatMsg pb.ChatMessage
				if err := json.Unmarshal([]byte(msg.Payload), &chatMsg); err != nil {
					log.Warn().Err(err).Str("payload", msg.Payload).Msg("Failed to unmarshal chat message from pubsub")
					continue
				}

				select {
				case outChan <- &chatMsg:
				case <-ctx.Done():
					cleanup()
					return
				}
			}
		}
	}()

	return outChan, cleanup, nil
}
