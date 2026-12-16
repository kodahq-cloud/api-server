package grpc

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	kodadbv1 "github.com/kodahq-cloud/proto/gen/go/koda-db/v1"

	"github.com/jmoiron/sqlx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// SyncHandler implements koda_db.v1.KodaDBSyncServiceServer for E2E encrypted DB config sync.
type SyncHandler struct {
	kodadbv1.UnimplementedKodaDBSyncServiceServer
	db *sqlx.DB
}

func NewSyncHandler(db *sqlx.DB) *SyncHandler {
	return &SyncHandler{db: db}
}

func RegisterServices(s *grpc.Server, handler *SyncHandler) {
	if handler != nil {
		kodadbv1.RegisterKodaDBSyncServiceServer(s, handler)
	}
}

func (h *SyncHandler) PushConfig(ctx context.Context, req *kodadbv1.PushConfigRequest) (*kodadbv1.PushConfigResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	now := time.Now().UTC()
	var revision int64
	var updatedAt time.Time
	err := h.db.QueryRowContext(ctx, `
		INSERT INTO koda_db_sync_configs (user_id, encrypted_payload, revision, updated_at)
		VALUES ($1, $2, 1, $3)
		ON CONFLICT (user_id) DO UPDATE SET
			encrypted_payload = EXCLUDED.encrypted_payload,
			revision = koda_db_sync_configs.revision + 1,
			updated_at = EXCLUDED.updated_at
		RETURNING revision, updated_at
	`, payload.UserID, req.GetEncryptedPayload(), now).Scan(&revision, &updatedAt)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to save sync config: %v", err)
	}

	return &kodadbv1.PushConfigResponse{
		Revision:  revision,
		UpdatedAt: updatedAt.UTC().Format(time.RFC3339),
	}, nil
}

func (h *SyncHandler) PullConfig(ctx context.Context, _ *kodadbv1.PullConfigRequest) (*kodadbv1.PullConfigResponse, error) {
	payload, ok := domain.GetAuthPayload(ctx)
	if !ok || payload == nil || payload.UserID == "" {
		return nil, status.Errorf(codes.Unauthenticated, "unauthorized")
	}

	var encPayload string
	var revision int64
	var updatedAt time.Time
	err := h.db.QueryRowContext(ctx, `
		SELECT encrypted_payload, revision, updated_at
		FROM koda_db_sync_configs
		WHERE user_id = $1
	`, payload.UserID).Scan(&encPayload, &revision, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &kodadbv1.PullConfigResponse{}, nil
		}
		return nil, status.Errorf(codes.Internal, "failed to load sync config: %v", err)
	}

	return &kodadbv1.PullConfigResponse{
		EncryptedPayload: encPayload,
		Revision:         revision,
		UpdatedAt:        updatedAt.UTC().Format(time.RFC3339),
	}, nil
}

