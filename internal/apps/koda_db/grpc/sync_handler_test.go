package grpc

import (
	"context"
	"strings"
	"testing"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	kodadbv1 "github.com/kodahq-cloud/proto/gen/go/koda-db/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func authCtx(userID string) context.Context {
	return context.WithValue(context.Background(), domain.AuthorizationPayloadKey, &domain.TokenPayload{UserID: userID})
}

func TestSyncHandler_AuthGuards(t *testing.T) {
	h := NewSyncHandler(nil, nil, nil)

	t.Run("unauthenticated PushSync", func(t *testing.T) {
		_, err := h.PushSync(context.Background(), &kodadbv1.PushSyncRequest{})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expected Unauthenticated, got %v", err)
		}
	})

	t.Run("unauthenticated PullSync", func(t *testing.T) {
		_, err := h.PullSync(context.Background(), &kodadbv1.PullSyncRequest{})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expected Unauthenticated, got %v", err)
		}
	})

	t.Run("unauthenticated PushConfig", func(t *testing.T) {
		_, err := h.PushConfig(context.Background(), &kodadbv1.PushConfigRequest{})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expected Unauthenticated, got %v", err)
		}
	})

	t.Run("unauthenticated PullConfig", func(t *testing.T) {
		_, err := h.PullConfig(context.Background(), &kodadbv1.PullConfigRequest{})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expected Unauthenticated, got %v", err)
		}
	})
}

func TestSyncHandler_Validation(t *testing.T) {
	h := NewSyncHandler(nil, nil, nil)
	ctx := authCtx("01940000-0000-7000-8000-000000000001")

	t.Run("negative since_revision", func(t *testing.T) {
		_, err := h.PullSync(ctx, &kodadbv1.PullSyncRequest{SinceRevision: -1})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument, got %v", err)
		}
	})

	t.Run("invalid folder uuid", func(t *testing.T) {
		_, err := h.PushSync(ctx, &kodadbv1.PushSyncRequest{
			ConnectionFolders: []*kodadbv1.SyncConnectionFolder{{Id: "not-a-uuid"}},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument, got %v", err)
		}
	})

	t.Run("self-referencing folder parent_id", func(t *testing.T) {
		id := "01940000-0000-7000-8000-000000000010"
		_, err := h.PushSync(ctx, &kodadbv1.PushSyncRequest{
			ConnectionFolders: []*kodadbv1.SyncConnectionFolder{{Id: id, ParentId: id}},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument, got %v", err)
		}
	})

	t.Run("invalid connection folder_id", func(t *testing.T) {
		_, err := h.PushSync(ctx, &kodadbv1.PushSyncRequest{
			Connections: []*kodadbv1.SyncConnection{{
				Id:       "01940000-0000-7000-8000-000000000011",
				FolderId: "bad",
			}},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument, got %v", err)
		}
	})

	t.Run("invalid worksheet connection_id", func(t *testing.T) {
		_, err := h.PushSync(ctx, &kodadbv1.PushSyncRequest{
			Worksheets: []*kodadbv1.SyncWorksheet{{
				Id:           "01940000-0000-7000-8000-000000000012",
				ConnectionId: "bad",
			}},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument, got %v", err)
		}
	})

	t.Run("empty setting key", func(t *testing.T) {
		_, err := h.PushSync(ctx, &kodadbv1.PushSyncRequest{
			Settings: []*kodadbv1.SyncSetting{{Key: "   "}},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument, got %v", err)
		}
	})

	t.Run("too long setting key", func(t *testing.T) {
		_, err := h.PushSync(ctx, &kodadbv1.PushSyncRequest{
			Settings: []*kodadbv1.SyncSetting{{Key: strings.Repeat("k", 256)}},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument, got %v", err)
		}
	})
}
