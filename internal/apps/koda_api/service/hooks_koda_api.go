package service

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	platformports "github.com/kodahq-cloud/api-server/internal/platform/ports"
	pb "github.com/kodahq-cloud/proto/gen/go/koda-api/v1"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type workspaceProvisioner struct {
	workspaceRepo ports.WorkspaceRepository
	config        *config.Config
}

// NewWorkspaceProvisioner creates the Koda API UserProvisioner hook that
// provisions a default free workspace for newly registered users.
func NewWorkspaceProvisioner(workspaceRepo ports.WorkspaceRepository, cfg *config.Config) platformports.UserProvisioner {
	if workspaceRepo == nil {
		return nil
	}
	return &workspaceProvisioner{workspaceRepo: workspaceRepo, config: cfg}
}

func (p *workspaceProvisioner) ProvisionNewUser(ctx context.Context, userID, name, publicKey string) error {
	if p == nil || p.workspaceRepo == nil {
		return nil
	}
	now := time.Now().UTC()
	wsID, err := uuid.NewV7()
	if err != nil {
		wsID = uuid.Must(uuid.NewRandom())
	}

	firstName := name
	if parts := strings.Fields(name); len(parts) > 0 {
		firstName = parts[0]
	}
	plainName := fmt.Sprintf("%s's Workspace", firstName)

	rawDEKBytes, err := security.GenerateRandomKey(32)
	if err != nil {
		log.Error().Err(err).Msg("Failed to generate random DEK")
		return err
	}
	rawDEK := base64.StdEncoding.EncodeToString(rawDEKBytes)

	encWSName, err := security.EncryptAES(plainName, rawDEK)
	if err != nil {
		log.Error().Err(err).Msg("Failed to encrypt default workspace name with DEK")
		encWSName = plainName
	}

	workspace := &domain.Workspace{
		ID:        wsID.String(),
		Name:      encWSName,
		Type:      domain.WorkspaceTypeFree,
		Status:    domain.WorkspaceStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := p.workspaceRepo.CreateWorkspace(ctx, workspace); err != nil {
		log.Error().Err(err).Str("user_id", userID).Msg("Failed to create default workspace for user")
		return err
	}

	var encryptedDEK string
	if publicKey != "" {
		encryptedDEK, err = security.EncryptWithPublicKey([]byte(rawDEK), publicKey)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to encrypt DEK with RSA public key, falling back to AES")
			encryptedDEK, _ = security.EncryptAES(rawDEK, p.config.OTPEncryptionKey)
		}
	} else {
		encryptedDEK, _ = security.EncryptAES(rawDEK, p.config.OTPEncryptionKey)
	}

	memberID, err := uuid.NewV7()
	if err != nil {
		memberID = uuid.Must(uuid.NewRandom())
	}
	inviteKeyBytes, _ := security.GenerateRandomKey(16)

	member := &domain.WorkspaceUser{
		ID:           memberID.String(),
		WorkspaceID:  workspace.ID,
		UserID:       userID,
		Role:         domain.WorkspaceRoleOwner,
		InviteKey:    hex.EncodeToString(inviteKeyBytes),
		DEKEncrypted: encryptedDEK,
		Status:       domain.WorkspaceStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := p.workspaceRepo.CreateWorkspaceUser(ctx, member); err != nil {
		log.Error().Err(err).Str("workspace_id", workspace.ID).Str("user_id", userID).Msg("Failed to create workspace owner user")
		return err
	}
	log.Info().Str("workspace_id", workspace.ID).Str("user_id", userID).Msg("Default workspace created for new user")
	return nil
}

type workspaceSubscriptionHook struct {
	workspaceRepo ports.WorkspaceRepository
	eventBus      ports.EventBus
}

// NewWorkspaceSubscriptionHook creates the Koda API SubscriptionHook that
// verifies workspace membership and broadcasts subscription changes.
func NewWorkspaceSubscriptionHook(workspaceRepo ports.WorkspaceRepository, eventBus ports.EventBus) platformports.SubscriptionHook {
	if workspaceRepo == nil && eventBus == nil {
		return nil
	}
	return &workspaceSubscriptionHook{workspaceRepo: workspaceRepo, eventBus: eventBus}
}

func (h *workspaceSubscriptionHook) VerifySubjectAccess(ctx context.Context, subjectID, userID string) error {
	if h == nil || h.workspaceRepo == nil {
		return domain.ErrUnauthorized
	}
	_, err := h.workspaceRepo.GetWorkspaceUser(ctx, subjectID, userID)
	return err
}

func (h *workspaceSubscriptionHook) OnSubscriptionChanged(ctx context.Context, userID, plan string, subscriptionEndAt *time.Time) {
	if h == nil || h.eventBus == nil || h.workspaceRepo == nil {
		return
	}
	workspaces, err := h.workspaceRepo.ListUserWorkspaces(ctx, userID, nil)
	if err != nil {
		return
	}
	now := time.Now().UTC()
	payload, _ := json.Marshal(map[string]any{
		"user_id":             userID,
		"plan":                plan,
		"subscription_end_at": subscriptionEndAt,
	})
	for _, ws := range workspaces {
		eventID, err := uuid.NewV7()
		if err != nil {
			eventID = uuid.Must(uuid.NewRandom())
		}
		_ = h.eventBus.PublishWorkspaceEvent(ctx, ws.ID, &pb.WorkspaceEvent{
			EventId:     eventID.String(),
			Type:        pb.EventType_EVENT_TYPE_SUBSCRIPTION_CHANGED,
			WorkspaceId: ws.ID,
			UserId:      userID,
			PayloadJson: string(payload),
			Timestamp:   now.Unix(),
		})
	}
}
