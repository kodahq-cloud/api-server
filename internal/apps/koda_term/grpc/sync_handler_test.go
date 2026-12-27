package grpc

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	kodatermv1 "github.com/kodahq-cloud/proto/gen/go/koda-term/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type stubUserRepo struct {
	user *domain.User
	err  error
}

func (s *stubUserRepo) Create(context.Context, *domain.User) error  { return nil }
func (s *stubUserRepo) Update(context.Context, *domain.User) error  { return nil }
func (s *stubUserRepo) FindByID(context.Context, string) (*domain.User, error) {
	return s.user, s.err
}
func (s *stubUserRepo) FindByEmail(context.Context, string) (*domain.User, error) {
	return s.user, s.err
}
func (s *stubUserRepo) List(context.Context, int, int) ([]*domain.User, error) {
	return nil, nil
}

func TestSyncHandler_AuthAndPlanGuards(t *testing.T) {
	t.Run("unauthenticated push", func(t *testing.T) {
		h := NewSyncHandler(nil, nil, nil)
		_, err := h.PushWorkspaceSnapshot(context.Background(), &kodatermv1.PushWorkspaceSnapshotRequest{
			WorkspaceId:      "ws-1",
			EncryptedPayload: "ciphertext",
		})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expected Unauthenticated, got %v", err)
		}
	})

	t.Run("unauthenticated pull", func(t *testing.T) {
		h := NewSyncHandler(nil, nil, nil)
		_, err := h.PullWorkspaceSnapshot(context.Background(), &kodatermv1.PullWorkspaceSnapshotRequest{
			WorkspaceId: "ws-1",
		})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("expected Unauthenticated, got %v", err)
		}
	})

	t.Run("missing workspace id", func(t *testing.T) {
		h := NewSyncHandler(nil, nil, nil)
		ctx := context.WithValue(context.Background(), domain.AuthorizationPayloadKey, &domain.TokenPayload{UserID: "u-1"})
		_, err := h.PushWorkspaceSnapshot(ctx, &kodatermv1.PushWorkspaceSnapshotRequest{})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument, got %v", err)
		}
	})

	t.Run("free user denied", func(t *testing.T) {
		h := NewSyncHandler(nil, &stubUserRepo{user: &domain.User{ID: "u-1", Plan: domain.SubscriptionPlanFree}}, nil)
		ctx := context.WithValue(context.Background(), domain.AuthorizationPayloadKey, &domain.TokenPayload{UserID: "u-1"})
		_, err := h.PullWorkspaceSnapshot(ctx, &kodatermv1.PullWorkspaceSnapshotRequest{WorkspaceId: "ws-1"})
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("expected PermissionDenied, got %v", err)
		}
	})

	t.Run("expired pro user denied", func(t *testing.T) {
		past := time.Now().UTC().Add(-24 * time.Hour)
		h := NewSyncHandler(nil, &stubUserRepo{user: &domain.User{
			ID:                "u-1",
			Plan:              domain.SubscriptionPlanPro,
			SubscriptionEndAt: &past,
		}}, nil)
		ctx := context.WithValue(context.Background(), domain.AuthorizationPayloadKey, &domain.TokenPayload{UserID: "u-1"})
		_, err := h.PushWorkspaceSnapshot(ctx, &kodatermv1.PushWorkspaceSnapshotRequest{
			WorkspaceId:      "ws-1",
			EncryptedPayload: "ciphertext",
		})
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("expected PermissionDenied, got %v", err)
		}
	})
}
