package eventbus_test

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/eventbus"
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestRedisEventBus_MultiplexerRoutesEventsToSubscribers(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	bus := eventbus.NewRedisEventBus(rdb)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch1, cleanup1, err := bus.SubscribeWorkspaceEvents(ctx, []string{"ws-1", "ws-2"})
	if err != nil {
		t.Fatalf("SubscribeWorkspaceEvents 1 failed: %v", err)
	}
	defer cleanup1()

	ch2, cleanup2, err := bus.SubscribeWorkspaceEvents(ctx, []string{"ws-2"})
	if err != nil {
		t.Fatalf("SubscribeWorkspaceEvents 2 failed: %v", err)
	}
	defer cleanup2()

	if err := bus.PublishWorkspaceEvent(ctx, "ws-2", &pb.WorkspaceEvent{
		EventId:     "evt-1",
		WorkspaceId: "ws-2",
	}); err != nil {
		t.Fatalf("PublishWorkspaceEvent failed: %v", err)
	}

	for idx, ch := range []<-chan *pb.WorkspaceEvent{ch1, ch2} {
		select {
		case evt := <-ch:
			if evt == nil || evt.EventId != "evt-1" {
				t.Fatalf("subscriber %d got unexpected event: %+v", idx+1, evt)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("subscriber %d timed out waiting for event", idx+1)
		}
	}
}
