package grpc

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	platformports "github.com/kodahq-cloud/api-server/internal/platform/ports"
	kodatermv1 "github.com/kodahq-cloud/proto/gen/go/koda-term/v1"

	"github.com/jmoiron/sqlx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// SyncHandler implements koda_term.v1.KodaTermSyncServiceServer for E2E encrypted
// per-workspace snapshot sync (Pro unified plan).
type SyncHandler struct {
	kodatermv1.UnimplementedKodaTermSyncServiceServer
	db       *sqlx.DB
	userRepo platformports.UserRepository
}

func NewSyncHandler(db *sqlx.DB, userRepo platformports.UserRepository) *SyncHandler {
	return &SyncHandler{
		db:       db,
		userRepo: userRepo,
	}
}

func RegisterServices(s *grpc.Server, handler *SyncHandler) {
	if handler != nil {
		kodatermv1.RegisterKodaTermSyncServiceServer(s, handler)
	}
}

func (h *SyncHandler) requireActiveProMember(ctx context.Context, workspaceID string) (string, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || strings.TrimSpace(payload.UserID) == "" {
		return "", status.Errorf(codes.Unauthenticated, "unauthorized")
	}
	if strings.TrimSpace(workspaceID) == "" {
		return "", status.Errorf(codes.InvalidArgument, "workspace_id is required")
	}

	if h.userRepo != nil {
		user, err := h.userRepo.FindByID(ctx, payload.UserID)
		if err != nil {
			return "", status.Errorf(codes.Internal, "failed to load user: %v", err)
		}
		if err := user.EnsureProActive(); err != nil {
			if errors.Is(err, domain.ErrUserSubscriptionExpired) {
				return "", status.Errorf(codes.PermissionDenied, "pro subscription expired")
			}
			return "", status.Errorf(codes.PermissionDenied, "pro subscription required for cloud sync")
		}
	}

	var exists int
	err := h.db.QueryRowContext(ctx, `
		SELECT 1
		FROM api.workspace_users wu
		JOIN api.workspaces w ON w.id = wu.workspace_id
		WHERE wu.workspace_id = $1
		  AND wu.user_id = $2
		  AND wu.status = 'active'
		  AND w.deleted_at IS NULL
	`, workspaceID, payload.UserID).Scan(&exists)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", status.Errorf(codes.PermissionDenied, "not an active member of workspace")
		}
		return "", status.Errorf(codes.Internal, "failed to verify workspace membership: %v", err)
	}

	return payload.UserID, nil
}

func (h *SyncHandler) PushWorkspaceSnapshot(ctx context.Context, req *kodatermv1.PushWorkspaceSnapshotRequest) (*kodatermv1.PushWorkspaceSnapshotResponse, error) {
	workspaceID := strings.TrimSpace(req.GetWorkspaceId())
	if _, err := h.requireActiveProMember(ctx, workspaceID); err != nil {
		return nil, err
	}
	return nil, status.Errorf(codes.Unimplemented, "snapshot sync has been replaced by per-entity term sync (term.sync_state, term.folders, term.keychain_items, term.hosts, term.snippets)")
}

func (h *SyncHandler) PullWorkspaceSnapshot(ctx context.Context, req *kodatermv1.PullWorkspaceSnapshotRequest) (*kodatermv1.PullWorkspaceSnapshotResponse, error) {
	workspaceID := strings.TrimSpace(req.GetWorkspaceId())
	if _, err := h.requireActiveProMember(ctx, workspaceID); err != nil {
		return nil, err
	}
	var revision int64
	var updatedAt time.Time
	err := h.db.QueryRowContext(ctx, `
		SELECT revision, updated_at
		FROM term.sync_state
		WHERE workspace_id = $1
	`, workspaceID).Scan(&revision, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &kodatermv1.PullWorkspaceSnapshotResponse{
				WorkspaceId: workspaceID,
			}, nil
		}
		return nil, status.Errorf(codes.Internal, "failed to load workspace sync state: %v", err)
	}
	return &kodatermv1.PullWorkspaceSnapshotResponse{
		WorkspaceId: workspaceID,
		Revision:    revision,
		UpdatedAt:   updatedAt.UTC().Format(time.RFC3339),
	}, nil
}
