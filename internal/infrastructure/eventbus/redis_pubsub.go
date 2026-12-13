package eventbus

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"

	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"
)

const (
	wsEventPattern   = "koda-api:workspace:*:events"
	chatChannelPat   = "koda-api:project:*:chat"
	subBufferSize    = 100
)

type redisEventBus struct {
	client *redis.Client

	wsMu      sync.RWMutex
	wsSubs    map[string]map[chan *pb.WorkspaceEvent]struct{}
	wsStarted bool

	chatMu      sync.RWMutex
	chatSubs    map[string]map[chan *pb.ChatMessage]struct{}
	chatStarted bool
}

// NewRedisEventBus creates a new EventBus backed by Redis Pub/Sub with an in-memory multiplexer
// so concurrent client streams share a single PSUBSCRIBE connection per channel pattern.
func NewRedisEventBus(client *redis.Client) ports.EventBus {
	return &redisEventBus{
		client:   client,
		wsSubs:   make(map[string]map[chan *pb.WorkspaceEvent]struct{}),
		chatSubs: make(map[string]map[chan *pb.ChatMessage]struct{}),
	}
}

func (b *redisEventBus) PublishWorkspaceEvent(ctx context.Context, workspaceID string, event *pb.WorkspaceEvent) error {
	channel := fmt.Sprintf("koda-api:workspace:%s:events", workspaceID)
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal workspace event: %w", err)
	}

	return b.client.Publish(ctx, channel, data).Err()
}

func (b *redisEventBus) ensureWorkspaceMultiplexer() error {
	b.wsMu.Lock()
	if b.wsStarted {
		b.wsMu.Unlock()
		return nil
	}

	pubsub := b.client.PSubscribe(context.Background(), wsEventPattern)
	if _, err := pubsub.Receive(context.Background()); err != nil {
		_ = pubsub.Close()
		b.wsMu.Unlock()
		return fmt.Errorf("failed to psubscribe to %s: %w", wsEventPattern, err)
	}
	b.wsStarted = true
	b.wsMu.Unlock()

	go b.runWorkspaceMultiplexer(pubsub)
	return nil
}

func (b *redisEventBus) runWorkspaceMultiplexer(pubsub *redis.PubSub) {
	for {
		ch := pubsub.Channel()
		for msg := range ch {
			var event pb.WorkspaceEvent
			if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
				log.Warn().Err(err).Str("payload", msg.Payload).Msg("Failed to unmarshal workspace event from pubsub")
				continue
			}

			wsID := extractIDFromChannel(msg.Channel, "koda-api:workspace:", ":events")
			if wsID == "" {
				wsID = event.WorkspaceId
			}

			b.wsMu.RLock()
			subs := b.wsSubs[wsID]
			for subCh := range subs {
				select {
				case subCh <- &event:
				default:
					// Slow consumer: drop rather than stalling the shared multiplexer.
				}
			}
			b.wsMu.RUnlock()
		}

		_ = pubsub.Close()
		log.Warn().Msg("Redis workspace pubsub multiplexer disconnected, reconnecting...")
		time.Sleep(1 * time.Second)

		for {
			next := b.client.PSubscribe(context.Background(), wsEventPattern)
			if _, err := next.Receive(context.Background()); err == nil {
				pubsub = next
				break
			}
			_ = next.Close()
			time.Sleep(2 * time.Second)
		}
	}
}

func (b *redisEventBus) SubscribeWorkspaceEvents(ctx context.Context, workspaceIDs []string) (<-chan *pb.WorkspaceEvent, func(), error) {
	if err := b.ensureWorkspaceMultiplexer(); err != nil {
		return nil, nil, err
	}

	outChan := make(chan *pb.WorkspaceEvent, subBufferSize)

	b.wsMu.Lock()
	for _, wsID := range workspaceIDs {
		if b.wsSubs[wsID] == nil {
			b.wsSubs[wsID] = make(map[chan *pb.WorkspaceEvent]struct{})
		}
		b.wsSubs[wsID][outChan] = struct{}{}
	}
	b.wsMu.Unlock()

	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			b.wsMu.Lock()
			for _, wsID := range workspaceIDs {
				if subs := b.wsSubs[wsID]; subs != nil {
					delete(subs, outChan)
					if len(subs) == 0 {
						delete(b.wsSubs, wsID)
					}
				}
			}
			b.wsMu.Unlock()
			close(outChan)
		})
	}

	go func() {
		<-ctx.Done()
		cleanup()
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

func (b *redisEventBus) ensureChatMultiplexer() error {
	b.chatMu.Lock()
	if b.chatStarted {
		b.chatMu.Unlock()
		return nil
	}

	pubsub := b.client.PSubscribe(context.Background(), chatChannelPat)
	if _, err := pubsub.Receive(context.Background()); err != nil {
		_ = pubsub.Close()
		b.chatMu.Unlock()
		return fmt.Errorf("failed to psubscribe to %s: %w", chatChannelPat, err)
	}
	b.chatStarted = true
	b.chatMu.Unlock()

	go b.runChatMultiplexer(pubsub)
	return nil
}

func (b *redisEventBus) runChatMultiplexer(pubsub *redis.PubSub) {
	for {
		ch := pubsub.Channel()
		for msg := range ch {
			var chatMsg pb.ChatMessage
			if err := json.Unmarshal([]byte(msg.Payload), &chatMsg); err != nil {
				log.Warn().Err(err).Str("payload", msg.Payload).Msg("Failed to unmarshal chat message from pubsub")
				continue
			}

			projectID := extractIDFromChannel(msg.Channel, "koda-api:project:", ":chat")
			if projectID == "" {
				projectID = chatMsg.ProjectId
			}

			b.chatMu.RLock()
			subs := b.chatSubs[projectID]
			for subCh := range subs {
				select {
				case subCh <- &chatMsg:
				default:
				}
			}
			b.chatMu.RUnlock()
		}

		_ = pubsub.Close()
		log.Warn().Msg("Redis chat pubsub multiplexer disconnected, reconnecting...")
		time.Sleep(1 * time.Second)

		for {
			next := b.client.PSubscribe(context.Background(), chatChannelPat)
			if _, err := next.Receive(context.Background()); err == nil {
				pubsub = next
				break
			}
			_ = next.Close()
			time.Sleep(2 * time.Second)
		}
	}
}

func (b *redisEventBus) SubscribeChatMessages(ctx context.Context, projectID string) (<-chan *pb.ChatMessage, func(), error) {
	if err := b.ensureChatMultiplexer(); err != nil {
		return nil, nil, err
	}

	outChan := make(chan *pb.ChatMessage, subBufferSize)

	b.chatMu.Lock()
	if b.chatSubs[projectID] == nil {
		b.chatSubs[projectID] = make(map[chan *pb.ChatMessage]struct{})
	}
	b.chatSubs[projectID][outChan] = struct{}{}
	b.chatMu.Unlock()

	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			b.chatMu.Lock()
			if subs := b.chatSubs[projectID]; subs != nil {
				delete(subs, outChan)
				if len(subs) == 0 {
					delete(b.chatSubs, projectID)
				}
			}
			b.chatMu.Unlock()
			close(outChan)
		})
	}

	go func() {
		<-ctx.Done()
		cleanup()
	}()

	return outChan, cleanup, nil
}

func extractIDFromChannel(channel, prefix, suffix string) string {
	if !strings.HasPrefix(channel, prefix) || !strings.HasSuffix(channel, suffix) {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(channel, prefix), suffix)
}
