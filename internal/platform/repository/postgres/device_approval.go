package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type deviceApprovalRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

// NewDeviceApprovalRepository creates a Postgres repository for device_approval_requests.
func NewDeviceApprovalRepository(db *sqlx.DB) ports.DeviceApprovalRepository {
	return &deviceApprovalRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func (r *deviceApprovalRepository) Create(ctx context.Context, req *domain.DeviceApprovalRequest) error {
	if req.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		req.ID = id.String()
	}

	query, args, err := r.builder.
		Insert("device_approval_requests").
		Columns("id", "user_id", "device_name", "temp_public_key", "verification_code", "status", "encrypted_payload", "created_at", "expires_at").
		Values(req.ID, req.UserID, req.DeviceName, req.TempPublicKey, req.VerificationCode, req.Status, req.EncryptedPayload, req.CreatedAt, req.ExpiresAt).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build insert device_approval query: %w", err)
	}

	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to insert device_approval: %w", err)
	}
	return nil
}

func (r *deviceApprovalRepository) FindByID(ctx context.Context, id string) (*domain.DeviceApprovalRequest, error) {
	query, args, err := r.builder.
		Select("id", "user_id", "device_name", "temp_public_key", "verification_code", "status", "encrypted_payload", "created_at", "expires_at").
		From("device_approval_requests").
		Where(sq.Eq{"id": id}).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build find device_approval query: %w", err)
	}

	var req domain.DeviceApprovalRequest
	if err := r.db.GetContext(ctx, &req, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to find device_approval: %w", err)
	}
	return &req, nil
}

func (r *deviceApprovalRepository) ListPendingByUserID(ctx context.Context, userID string) ([]*domain.DeviceApprovalRequest, error) {
	query, args, err := r.builder.
		Select("id", "user_id", "device_name", "temp_public_key", "verification_code", "status", "encrypted_payload", "created_at", "expires_at").
		From("device_approval_requests").
		Where(sq.And{
			sq.Eq{"user_id": userID, "status": domain.DeviceApprovalStatusPending},
			sq.Gt{"expires_at": time.Now().UTC()},
		}).
		OrderBy("created_at DESC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build list pending device_approvals query: %w", err)
	}

	var list []*domain.DeviceApprovalRequest
	if err := r.db.SelectContext(ctx, &list, query, args...); err != nil {
		return nil, fmt.Errorf("failed to list pending device_approvals: %w", err)
	}
	return list, nil
}

func (r *deviceApprovalRepository) UpdateStatusAndPayload(ctx context.Context, id, userID, status, encryptedPayload string) error {
	query, args, err := r.builder.
		Update("device_approval_requests").
		Set("status", status).
		Set("encrypted_payload", encryptedPayload).
		Where(sq.Eq{"id": id, "user_id": userID}).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build update device_approval query: %w", err)
	}

	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to update device_approval: %w", err)
	}
	return nil
}
