package service

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	platformports "github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

const (
	defaultMaxWorkspacesPerUser   = 20
	defaultMaxMembersPerWorkspace = 100
)

type workspaceService struct {
	workspaceRepo ports.WorkspaceRepository
	userRepo      platformports.UserRepository
	config        *config.Config
}

func NewWorkspaceService(workspaceRepo ports.WorkspaceRepository, userRepo platformports.UserRepository) ports.WorkspaceService {
	return &workspaceService{
		workspaceRepo: workspaceRepo,
		userRepo:      userRepo,
	}
}

func NewWorkspaceServiceWithConfig(workspaceRepo ports.WorkspaceRepository, userRepo platformports.UserRepository, cfg *config.Config) ports.WorkspaceService {
	return &workspaceService{
		workspaceRepo: workspaceRepo,
		userRepo:      userRepo,
		config:        cfg,
	}
}

func (s *workspaceService) maxWorkspacesPerUser() int {
	if s.config != nil && s.config.MaxWorkspacesPerUser > 0 {
		return s.config.MaxWorkspacesPerUser
	}
	return defaultMaxWorkspacesPerUser
}

func (s *workspaceService) maxMembersPerWorkspace() int {
	if s.config != nil && s.config.MaxMembersPerWorkspace > 0 {
		return s.config.MaxMembersPerWorkspace
	}
	return defaultMaxMembersPerWorkspace
}

func (s *workspaceService) checkUserWorkspaceLimit(ctx context.Context, userID string) error {
	limit := s.maxWorkspacesPerUser()
	if limit <= 0 {
		return nil
	}
	existing, err := s.workspaceRepo.ListUserWorkspaces(ctx, userID, nil)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to check workspace limit", err)
	}
	if len(existing) >= limit {
		return utils.NewAppError(http.StatusBadRequest, fmt.Sprintf("maximum limit of %d workspaces per user reached", limit), domain.ErrInvalidInput)
	}
	return nil
}

func (s *workspaceService) ensureUserProActive(ctx context.Context, userID string) (*platformdomain.User, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify user", err)
	}
	if err := user.EnsureProActive(); err != nil {
		return nil, err
	}
	return user, nil
}

func (s *workspaceService) CreateWorkspace(ctx context.Context, userID, name string, seats int) (*domain.Workspace, error) {
	userID = strings.TrimSpace(userID)
	name = strings.TrimSpace(name)

	if userID == "" || name == "" {
		return nil, domain.ErrInvalidInput
	}

	user, err := s.ensureUserProActive(ctx, userID)
	if err != nil {
		return nil, err
	}

	if err := s.checkUserWorkspaceLimit(ctx, userID); err != nil {
		return nil, err
	}

	wsType := domain.WorkspaceTypePro
	wsStatus := domain.WorkspaceStatusActive
	if seats <= 0 {
		seats = 1
	}

	now := time.Now().UTC()
	wsID, err := uuid.NewV7()
	if err != nil {
		wsID = uuid.Must(uuid.NewRandom())
	}

	// Generate DEK
	rawDEKBytes, err := security.GenerateRandomKey(32)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate DEK", err)
	}
	rawDEK := base64.StdEncoding.EncodeToString(rawDEKBytes)

	// Encrypt workspace name with DEK
	encWSName, err := security.EncryptAES(name, rawDEK)
	if err != nil {
		encWSName = name
	}

	ws := &domain.Workspace{
		ID:                 wsID.String(),
		Name:               encWSName,
		Type:               wsType,
		Seats:              seats,
		CurrentPeriodStart: nil,
		SubscriptionEndAt:  nil,
		Status:             wsStatus,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	if err := s.workspaceRepo.CreateWorkspace(ctx, ws); err != nil {
		log.Error().Err(err).Str("user_id", userID).Msg("Failed to create workspace")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create workspace", err)
	}

	var encryptedDEK string
	if user.PublicKey != "" {
		encryptedDEK, err = security.EncryptWithPublicKey([]byte(rawDEK), user.PublicKey)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to encrypt DEK with public key, storing raw base64")
			encryptedDEK = rawDEK
		}
	} else {
		encryptedDEK = rawDEK
	}

	memberID, _ := uuid.NewV7()
	inviteKeyBytes, _ := security.GenerateRandomKey(16)
	inviteKey := hex.EncodeToString(inviteKeyBytes)

	member := &domain.WorkspaceUser{
		ID:           memberID.String(),
		WorkspaceID:  ws.ID,
		UserID:       user.ID,
		Role:         domain.WorkspaceRoleOwner,
		InviteKey:    inviteKey,
		DEKEncrypted: encryptedDEK,
		Status:       domain.WorkspaceStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.workspaceRepo.CreateWorkspaceUser(ctx, member); err != nil {
		log.Error().Err(err).Str("workspace_id", ws.ID).Msg("Failed to create workspace owner member")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to assign workspace owner", err)
	}

	log.Info().Str("workspace_id", ws.ID).Str("user_id", user.ID).Msg("Workspace created successfully")
	return ws, nil
}

func (s *workspaceService) GetWorkspaceByID(ctx context.Context, workspaceID, userID string) (*domain.Workspace, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)

	if workspaceID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	// Verify user is a member of the workspace
	_, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check membership", err)
	}

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	return ws, nil
}

func (s *workspaceService) UpdateWorkspace(ctx context.Context, workspaceID, userID, name string) (*domain.Workspace, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)
	name = strings.TrimSpace(name)

	if workspaceID == "" || userID == "" || name == "" {
		return nil, domain.ErrInvalidInput
	}

	// Verify user is owner or admin of the workspace
	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check membership", err)
	}

	if member.Role != domain.WorkspaceRoleOwner && member.Role != domain.WorkspaceRoleAdmin {
		return nil, utils.NewAppError(http.StatusForbidden, "only owner or admin can update workspace", domain.ErrUnauthorized)
	}

	if _, err := s.ensureUserProActive(ctx, userID); err != nil {
		return nil, err
	}

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	ws.Name = name
	ws.UpdatedAt = time.Now().UTC()

	if err := s.workspaceRepo.UpdateWorkspace(ctx, ws); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update workspace", err)
	}

	log.Info().Str("workspace_id", workspaceID).Str("user_id", userID).Str("new_name", name).Msg("Workspace name updated successfully")
	return ws, nil
}

func (s *workspaceService) ListUserWorkspaces(ctx context.Context, userID string, lastSync *time.Time) ([]*domain.WorkspaceWithUser, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, domain.ErrInvalidInput
	}

	workspaces, err := s.workspaceRepo.ListUserWorkspaces(ctx, userID, lastSync)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list workspaces", err)
	}

	return workspaces, nil
}

func (s *workspaceService) AddWorkspaceUser(ctx context.Context, workspaceID, currentUserID, targetUserID string, role domain.WorkspaceRole, dekEncrypted string) (*domain.WorkspaceUser, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	currentUserID = strings.TrimSpace(currentUserID)
	targetUserID = strings.TrimSpace(targetUserID)

	if workspaceID == "" || currentUserID == "" || targetUserID == "" || dekEncrypted == "" {
		return nil, domain.ErrInvalidInput
	}

	if _, err := s.ensureUserProActive(ctx, currentUserID); err != nil {
		return nil, err
	}

	// Verify workspace exists
	_, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	// Verify current user is owner or admin
	currentMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, currentUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
	}

	if currentMember.Role != domain.WorkspaceRoleOwner && currentMember.Role != domain.WorkspaceRoleAdmin {
		return nil, utils.NewAppError(http.StatusForbidden, "only owner or admin can add members", domain.ErrUnauthorized)
	}

	// Verify target user exists
	_, err = s.userRepo.FindByID(ctx, targetUserID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to find target user", err)
	}

	now := time.Now().UTC()
	memberID, _ := uuid.NewV7()
	inviteKeyBytes, _ := security.GenerateRandomKey(16)

	member := &domain.WorkspaceUser{
		ID:           memberID.String(),
		WorkspaceID:  workspaceID,
		UserID:       targetUserID,
		Role:         role,
		InviteKey:    hex.EncodeToString(inviteKeyBytes),
		DEKEncrypted: dekEncrypted,
		Status:       domain.WorkspaceStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.workspaceRepo.CreateWorkspaceUser(ctx, member); err != nil {
		log.Error().Err(err).Str("workspace_id", workspaceID).Str("user_id", targetUserID).Msg("Failed to add workspace user")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to add user", err)
	}

	log.Info().Str("workspace_id", workspaceID).Str("target_user_id", targetUserID).Msg("Workspace user added successfully")
	return member, nil
}

func (s *workspaceService) CreateWorkspaceWithDEK(ctx context.Context, userID, name, dekEncrypted string, seats int, isDefault ...bool) (*domain.Workspace, error) {
	userID = strings.TrimSpace(userID)
	name = strings.TrimSpace(name)
	dekEncrypted = strings.TrimSpace(dekEncrypted)

	if userID == "" || name == "" {
		return nil, domain.ErrInvalidInput
	}

	user, err := s.ensureUserProActive(ctx, userID)
	if err != nil {
		return nil, err
	}

	if err := s.checkUserWorkspaceLimit(ctx, userID); err != nil {
		return nil, err
	}

	wsType := domain.WorkspaceTypePro
	wsStatus := domain.WorkspaceStatusActive
	if seats <= 0 {
		seats = 1
	}

	now := time.Now().UTC()
	wsID, err := uuid.NewV7()
	if err != nil {
		wsID = uuid.Must(uuid.NewRandom())
	}

	ws := &domain.Workspace{
		ID:                 wsID.String(),
		Name:               name,
		Type:               wsType,
		Seats:              seats,
		CurrentPeriodStart: nil,
		SubscriptionEndAt:  nil,
		Status:             wsStatus,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	if err := s.workspaceRepo.CreateWorkspace(ctx, ws); err != nil {
		log.Error().Err(err).Str("user_id", userID).Msg("Failed to create workspace")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create workspace", err)
	}

	if dekEncrypted == "" {
		// Fallback auto-generate DEK
		rawDEKBytes, _ := security.GenerateRandomKey(32)
		rawDEK := base64.StdEncoding.EncodeToString(rawDEKBytes)
		if user.PublicKey != "" {
			dekEncrypted, _ = security.EncryptWithPublicKey([]byte(rawDEK), user.PublicKey)
		} else {
			dekEncrypted = rawDEK
		}
	}

	memberID, _ := uuid.NewV7()
	inviteKeyBytes, _ := security.GenerateRandomKey(16)
	inviteKey := hex.EncodeToString(inviteKeyBytes)

	member := &domain.WorkspaceUser{
		ID:           memberID.String(),
		WorkspaceID:  ws.ID,
		UserID:       user.ID,
		Role:         domain.WorkspaceRoleOwner,
		InviteKey:    inviteKey,
		DEKEncrypted: dekEncrypted,
		Status:       domain.WorkspaceStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.workspaceRepo.CreateWorkspaceUser(ctx, member); err != nil {
		log.Error().Err(err).Str("workspace_id", ws.ID).Str("user_id", user.ID).Msg("Failed to add owner to workspace")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to add owner", err)
	}

	log.Info().Str("workspace_id", ws.ID).Str("user_id", userID).Msg("New workspace created with provided DEK")
	return ws, nil
}

func (s *workspaceService) DeleteWorkspace(ctx context.Context, workspaceID, userID, _ string) error {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)

	if workspaceID == "" || userID == "" {
		return domain.ErrInvalidInput
	}

	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			// Distinguish a missing/local-only workspace from an existing workspace owned by another user.
			if _, wsErr := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID); errors.Is(wsErr, domain.ErrNotFound) {
				return domain.ErrWorkspaceNotFound
			}
			return domain.ErrUnauthorized
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to check membership", err)
	}

	// Only Owner can delete the workspace
	if member.Role != domain.WorkspaceRoleOwner {
		return utils.NewAppError(http.StatusForbidden, "only workspace owner can delete the workspace", domain.ErrUnauthorized)
	}

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrWorkspaceNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	activeCount, err := s.workspaceRepo.CountUserActiveWorkspaces(ctx, userID)
	if err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to count active workspaces", err)
	}
	if activeCount <= 1 {
		return utils.NewAppError(http.StatusBadRequest, "cannot delete your last remaining workspace", domain.ErrInvalidInput)
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrUnauthorized
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to verify user", err)
	}
	if err := user.EnsureProActive(); err != nil {
		return err
	}

	now := time.Now().UTC()
	ws.Status = domain.WorkspaceStatusDeleted
	ws.DeletedAt = &now
	ws.UpdatedAt = now

	if err := s.workspaceRepo.UpdateWorkspace(ctx, ws); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete workspace", err)
	}

	log.Info().Str("workspace_id", workspaceID).Str("user_id", userID).Msg("Workspace deleted successfully")
	return nil
}

func (s *workspaceService) LeaveWorkspace(ctx context.Context, workspaceID, userID, password string) error {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)
	password = strings.TrimSpace(password)

	if workspaceID == "" || userID == "" || password == "" {
		return domain.ErrInvalidInput
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return domain.ErrUnauthorized
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to verify user", err)
	}

	if err := security.CheckPassword(password, user.Password); err != nil {
		return domain.ErrInvalidCredentials
	}

	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			// Distinguish a missing/local-only workspace from an existing workspace owned by another user.
			if _, wsErr := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID); errors.Is(wsErr, domain.ErrNotFound) {
				return domain.ErrWorkspaceNotFound
			}
			return domain.ErrUnauthorized
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to check membership", err)
	}

	// Owner cannot leave workspace without transferring ownership or deleting it
	if member.Role == domain.WorkspaceRoleOwner {
		return utils.NewAppError(http.StatusBadRequest, "workspace owner cannot leave workspace; delete the workspace instead", domain.ErrInvalidInput)
	}

	if err := s.workspaceRepo.DeleteWorkspaceUser(ctx, member.ID); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to leave workspace", err)
	}

	log.Info().Str("workspace_id", workspaceID).Str("user_id", userID).Msg("User left workspace successfully")
	return nil
}

func (s *workspaceService) RemoveWorkspaceUser(ctx context.Context, workspaceID, currentUserID, targetUserID string) error {
	workspaceID = strings.TrimSpace(workspaceID)
	currentUserID = strings.TrimSpace(currentUserID)
	targetUserID = strings.TrimSpace(targetUserID)

	if workspaceID == "" || currentUserID == "" || targetUserID == "" {
		return domain.ErrInvalidInput
	}

	currentMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, currentUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
	}

	if currentMember.Role != domain.WorkspaceRoleOwner && currentMember.Role != domain.WorkspaceRoleAdmin {
		return utils.NewAppError(http.StatusForbidden, "only owner or admin can remove members", domain.ErrUnauthorized)
	}

	targetMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, targetUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to get target member", err)
	}

	// Owner cannot be removed by anyone (including themselves)
	if targetMember.Role == domain.WorkspaceRoleOwner {
		return utils.NewAppError(http.StatusForbidden, "workspace owner cannot be removed", domain.ErrUnauthorized)
	}

	if err := s.workspaceRepo.DeleteWorkspaceUser(ctx, targetMember.ID); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to remove workspace member", err)
	}

	log.Info().Str("workspace_id", workspaceID).Str("removed_by", currentUserID).Str("target_user_id", targetUserID).Msg("Workspace user removed successfully")
	return nil
}

func (s *workspaceService) DowngradeWorkspace(ctx context.Context, workspaceID, userID string) (*domain.Workspace, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)

	if workspaceID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check membership", err)
	}

	if member.Role != domain.WorkspaceRoleOwner {
		return nil, utils.NewAppError(http.StatusForbidden, "only workspace owner can downgrade workspace", domain.ErrUnauthorized)
	}

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	if ws.Type == domain.WorkspaceTypeFree {
		return nil, utils.NewAppError(http.StatusBadRequest, "workspace is already on Free plan", domain.ErrInvalidInput)
	}

	// Check if user already owns another active Free workspace
	userWorkspaces, err := s.workspaceRepo.ListUserWorkspaces(ctx, userID, nil)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check user workspaces", err)
	}

	for _, w := range userWorkspaces {
		if w.ID != workspaceID && w.Role == domain.WorkspaceRoleOwner && w.Type == domain.WorkspaceTypeFree && w.Status == domain.WorkspaceStatusActive {
			return nil, utils.NewAppError(http.StatusBadRequest, "maximum 1 Free workspace allowed per account; you already own a Free workspace", domain.ErrInvalidInput)
		}
	}

	// Check active member count in this workspace (must be <= 2)
	activeSeats, err := s.workspaceRepo.GetActiveWorkspaceUserCount(ctx, workspaceID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check active members", err)
	}
	if activeSeats > 2 {
		return nil, utils.NewAppError(http.StatusBadRequest, "cannot downgrade: workspace has more than 2 active members; please remove members until only 2 remain", domain.ErrInvalidInput)
	}

	now := time.Now().UTC()
	ws.Type = domain.WorkspaceTypeFree
	ws.Seats = 2
	ws.CurrentPeriodStart = nil
	ws.SubscriptionEndAt = nil
	ws.UpdatedAt = now

	if err := s.workspaceRepo.UpdateWorkspace(ctx, ws); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to downgrade workspace", err)
	}

	log.Info().Str("workspace_id", workspaceID).Str("user_id", userID).Msg("Workspace downgraded to Free successfully")
	return ws, nil
}

func (s *workspaceService) UpgradeWorkspace(ctx context.Context, workspaceID, userID string, seats int) (*domain.Workspace, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)

	if workspaceID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	if seats < 3 {
		seats = 3
	}

	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check membership", err)
	}

	if member.Role != domain.WorkspaceRoleOwner {
		return nil, utils.NewAppError(http.StatusForbidden, "only workspace owner can upgrade workspace", domain.ErrUnauthorized)
	}

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	now := time.Now().UTC()
	oneMonthLater := now.AddDate(0, 1, 0)
	ws.Type = domain.WorkspaceTypePro
	ws.Seats = seats
	ws.CurrentPeriodStart = &now
	ws.SubscriptionEndAt = &oneMonthLater
	ws.Status = domain.WorkspaceStatusActive
	ws.UpdatedAt = now

	if err := s.workspaceRepo.UpdateWorkspace(ctx, ws); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to upgrade workspace", err)
	}

	log.Info().Str("workspace_id", workspaceID).Str("user_id", userID).Int("seats", seats).Msg("Workspace upgraded to Pro successfully")
	return ws, nil
}

func (s *workspaceService) HardDeleteExpiredWorkspaces(ctx context.Context) (int64, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -30)
	count, err := s.workspaceRepo.HardDeleteExpiredWorkspaces(ctx, cutoff)
	if err != nil {
		log.Error().Err(err).Time("cutoff", cutoff).Msg("Failed to hard delete expired soft-deleted workspaces")
		return 0, err
	}
	if count > 0 {
		log.Info().Int64("count", count).Time("cutoff", cutoff).Msg("Hard-deleted expired soft-deleted workspaces")
	}
	return count, nil
}

func (s *workspaceService) ListTrashedWorkspaces(ctx context.Context, userID string) ([]*domain.WorkspaceWithUser, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, domain.ErrInvalidInput
	}

	_, _ = s.HardDeleteExpiredWorkspaces(ctx)
	cutoff := time.Now().UTC().AddDate(0, 0, -30)
	return s.workspaceRepo.ListTrashedWorkspaces(ctx, userID, cutoff)
}

func (s *workspaceService) RestoreWorkspace(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceWithUser, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)
	if workspaceID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check membership", err)
	}
	if member.Role != domain.WorkspaceRoleOwner {
		return nil, utils.NewAppError(http.StatusForbidden, "only workspace owner can restore the workspace", domain.ErrUnauthorized)
	}

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	if ws.Status != domain.WorkspaceStatusDeleted || ws.DeletedAt == nil {
		return nil, utils.NewAppError(http.StatusBadRequest, "workspace is not in trash", domain.ErrInvalidInput)
	}

	cutoff := time.Now().UTC().AddDate(0, 0, -30)
	if ws.DeletedAt.Before(cutoff) {
		_, _ = s.HardDeleteExpiredWorkspaces(ctx)
		return nil, domain.ErrWorkspaceNotFound
	}

	now := time.Now().UTC()
	ws.Status = domain.WorkspaceStatusActive
	ws.DeletedAt = nil
	ws.UpdatedAt = now
	if err := s.workspaceRepo.UpdateWorkspace(ctx, ws); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to restore workspace", err)
	}

	return &domain.WorkspaceWithUser{
		Workspace:    *ws,
		Role:         member.Role,
		DEKEncrypted: member.DEKEncrypted,
		MemberStatus: member.Status,
	}, nil
}

func (s *workspaceService) GetTeams(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceTeamsResponse, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)

	if workspaceID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	// Verify user is a member of the workspace
	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check membership", err)
	}

	if member.Status != domain.WorkspaceStatusActive {
		return nil, domain.ErrUnauthorized
	}

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	if ws.Status == domain.WorkspaceStatusDeleted {
		return nil, domain.ErrWorkspaceNotFound
	}

	teams, err := s.workspaceRepo.GetWorkspaceTeams(ctx, workspaceID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace teams", err)
	}

	currentUser, err := s.userRepo.FindByID(ctx, userID)
	isUserExpired := err == nil && currentUser != nil && currentUser.IsSubscriptionExpired()

	usedSeats, err := s.workspaceRepo.GetActiveWorkspaceUserCount(ctx, workspaceID)
	if err != nil {
		usedSeats = len(teams)
	}

	res := &domain.WorkspaceTeamsResponse{
		WorkspaceID:        ws.ID,
		WorkspaceName:      ws.Name,
		SeatsLimit:         0, // Unlimited seats under user-level Pro subscription
		SeatsUsed:          usedSeats,
		CurrentPeriodStart: ws.CurrentPeriodStart,
		SubscriptionEndAt:  ws.SubscriptionEndAt,
		IsExpired:          isUserExpired,
		Members:            teams,
	}

	return res, nil
}

func (s *workspaceService) InviteMemberByEmail(
	ctx context.Context,
	workspaceID, currentUserID, name, email string,
	role domain.WorkspaceRole,
	projects []string,
	dekEncrypted, inviteKey string,
) (*domain.TeamMember, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	currentUserID = strings.TrimSpace(currentUserID)
	email = strings.TrimSpace(strings.ToLower(email))
	name = strings.TrimSpace(name)

	if workspaceID == "" || currentUserID == "" || email == "" {
		return nil, domain.ErrInvalidInput
	}
	if role == "" {
		role = domain.WorkspaceRoleMember
	}

	if _, err := s.ensureUserProActive(ctx, currentUserID); err != nil {
		return nil, err
	}

	// Verify workspace exists
	_, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	// Verify current user is owner or admin
	currentMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, currentUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
	}

	if currentMember.Role != domain.WorkspaceRoleOwner && currentMember.Role != domain.WorkspaceRoleAdmin {
		return nil, utils.NewAppError(http.StatusForbidden, "only owner or admin can invite members", domain.ErrUnauthorized)
	}

	if maxMembers := s.maxMembersPerWorkspace(); maxMembers > 0 {
		if teams, tErr := s.workspaceRepo.GetWorkspaceTeams(ctx, workspaceID); tErr == nil && len(teams) >= maxMembers {
			return nil, utils.NewAppError(http.StatusBadRequest, fmt.Sprintf("maximum limit of %d members per workspace reached", maxMembers), domain.ErrInvalidInput)
		}
	}

	now := time.Now().UTC()

	// Find or create user with status 'invitation'
	var targetUserID string
	var targetUserName string

	targetUser, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to lookup user", err)
	}

	if targetUser != nil {
		targetUserID = targetUser.ID
		targetUserName = targetUser.Name
	} else {
		newUserID, err := uuid.NewV7()
		if err != nil {
			newUserID = uuid.Must(uuid.NewRandom())
		}
		if name == "" {
			name = strings.Split(email, "@")[0]
		}
		targetUserName = name
		targetUserID = newUserID.String()

		newUser := &platformdomain.User{
			ID:            targetUserID,
			Name:          name,
			Email:         email,
			EmailVerified: false,
			Password:      "INVITATION_PENDING",
			Status:        platformdomain.UserStatusInvitation,
			CreatedAt:     now,
			UpdatedAt:     now,
		}

		if err := s.userRepo.Create(ctx, newUser); err != nil {
			log.Error().Err(err).Str("email", email).Msg("Failed to create invitation user")
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create invitation user", err)
		}
	}

	// Check if already a workspace member
	existingMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, targetUserID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to check existing membership", err)
	}

	var memberID string
	if existingMember != nil {
		if existingMember.Status == domain.WorkspaceStatusActive {
			return nil, utils.NewAppError(http.StatusConflict, "user is already an active member of this workspace", domain.ErrConflict)
		}
		// Re-invite / update pending invitation
		existingMember.Role = role
		existingMember.DEKEncrypted = dekEncrypted
		existingMember.InviteKey = inviteKey
		existingMember.Status = domain.WorkspaceStatusPending
		existingMember.UpdatedAt = now

		if err := s.workspaceRepo.UpdateWorkspaceUser(ctx, existingMember); err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update invitation", err)
		}
		memberID = existingMember.ID
	} else {
		newMemberID, _ := uuid.NewV7()
		memberID = newMemberID.String()

		newMember := &domain.WorkspaceUser{
			ID:           memberID,
			WorkspaceID:  workspaceID,
			UserID:       targetUserID,
			Role:         role,
			InviteKey:    inviteKey,
			DEKEncrypted: dekEncrypted,
			Status:       domain.WorkspaceStatusPending,
			CreatedAt:    now,
			UpdatedAt:    now,
		}

		if err := s.workspaceRepo.CreateWorkspaceUser(ctx, newMember); err != nil {
			log.Error().Err(err).Str("workspace_id", workspaceID).Str("user_id", targetUserID).Msg("Failed to create workspace invitation")
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create invitation", err)
		}
	}

	return &domain.TeamMember{
		ID:       memberID,
		UserID:   targetUserID,
		Name:     targetUserName,
		Email:    email,
		Role:     role,
		Status:   domain.WorkspaceStatusPending,
		Projects: projects,
	}, nil
}

func (s *workspaceService) ListUserInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, domain.ErrInvalidInput
	}

	invitations, err := s.workspaceRepo.GetPendingInvitations(ctx, userID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list invitations", err)
	}

	return invitations, nil
}

func (s *workspaceService) AcceptInvitation(ctx context.Context, invitationID, userID, dekEncrypted string) (*domain.Workspace, error) {
	invitationID = strings.TrimSpace(invitationID)
	userID = strings.TrimSpace(userID)

	if invitationID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	member, err := s.workspaceRepo.GetWorkspaceUserByID(ctx, invitationID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get invitation", err)
	}

	if member.UserID != userID {
		return nil, domain.ErrUnauthorized
	}

	if member.Status != domain.WorkspaceStatusPending {
		return nil, utils.NewAppError(http.StatusBadRequest, "invitation is no longer pending", domain.ErrInvalidInput)
	}

	// Verify 48-hour expiration limit
	if time.Now().UTC().After(member.UpdatedAt.Add(domain.InvitationExpiryDuration)) {
		return nil, domain.ErrInvitationExpired
	}

	// Only active Pro members can join workspaces
	if _, err := s.ensureUserProActive(ctx, userID); err != nil {
		return nil, err
	}

	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, member.WorkspaceID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	now := time.Now().UTC()
	member.Status = domain.WorkspaceStatusActive
	if dekEncrypted != "" {
		member.DEKEncrypted = dekEncrypted
		member.InviteKey = ""
	}
	member.UpdatedAt = now

	if err := s.workspaceRepo.UpdateWorkspaceUser(ctx, member); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to accept invitation", err)
	}

	log.Info().Str("invitation_id", invitationID).Str("workspace_id", member.WorkspaceID).Str("user_id", userID).Msg("Workspace invitation accepted successfully")
	return ws, nil
}

func (s *workspaceService) RejectInvitation(ctx context.Context, invitationID, userID string) error {
	invitationID = strings.TrimSpace(invitationID)
	userID = strings.TrimSpace(userID)

	if invitationID == "" || userID == "" {
		return domain.ErrInvalidInput
	}

	member, err := s.workspaceRepo.GetWorkspaceUserByID(ctx, invitationID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to get invitation", err)
	}

	if member.UserID != userID {
		return domain.ErrUnauthorized
	}

	if err := s.workspaceRepo.DeleteWorkspaceUser(ctx, invitationID); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete invitation", err)
	}

	log.Info().Str("invitation_id", invitationID).Str("workspace_id", member.WorkspaceID).Str("user_id", userID).Msg("Workspace invitation rejected/deleted")
	return nil
}

func (s *workspaceService) ResendInvitation(ctx context.Context, workspaceID, currentUserID, targetUserID string) (int64, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	currentUserID = strings.TrimSpace(currentUserID)
	targetUserID = strings.TrimSpace(targetUserID)

	if workspaceID == "" || currentUserID == "" || targetUserID == "" {
		return 0, domain.ErrInvalidInput
	}

	currentMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, currentUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, domain.ErrUnauthorized
		}
		return 0, utils.NewAppError(http.StatusInternalServerError, "failed to verify caller permissions", err)
	}

	if currentMember.Role != domain.WorkspaceRoleOwner && currentMember.Role != domain.WorkspaceRoleAdmin {
		return 0, utils.NewAppError(http.StatusForbidden, "only owner or admin can resend invitations", domain.ErrUnauthorized)
	}

	if _, err := s.ensureUserProActive(ctx, currentUserID); err != nil {
		return 0, err
	}

	if _, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, domain.ErrWorkspaceNotFound
		}
		return 0, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	targetMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, targetUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, domain.ErrNotFound
		}
		return 0, utils.NewAppError(http.StatusInternalServerError, "failed to get target invitation", err)
	}

	if targetMember.Status != domain.WorkspaceStatusPending {
		return 0, utils.NewAppError(http.StatusBadRequest, "member is not in pending invitation state", domain.ErrInvalidInput)
	}

	now := time.Now().UTC()
	targetMember.UpdatedAt = now
	if err := s.workspaceRepo.UpdateWorkspaceUser(ctx, targetMember); err != nil {
		return 0, utils.NewAppError(http.StatusInternalServerError, "failed to update invitation timestamp", err)
	}

	expiresAtUnix := now.Add(domain.InvitationExpiryDuration).Unix()
	log.Info().Str("workspace_id", workspaceID).Str("target_user_id", targetUserID).Msg("Invitation resent successfully")
	return expiresAtUnix, nil
}

func (s *workspaceService) RevokeInvitation(ctx context.Context, workspaceID, currentUserID, targetUserID string) error {
	workspaceID = strings.TrimSpace(workspaceID)
	currentUserID = strings.TrimSpace(currentUserID)
	targetUserID = strings.TrimSpace(targetUserID)

	if workspaceID == "" || currentUserID == "" || targetUserID == "" {
		return domain.ErrInvalidInput
	}

	currentMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, currentUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to verify caller permissions", err)
	}

	if currentMember.Role != domain.WorkspaceRoleOwner && currentMember.Role != domain.WorkspaceRoleAdmin {
		return utils.NewAppError(http.StatusForbidden, "only owner or admin can revoke invitations", domain.ErrUnauthorized)
	}

	targetMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, targetUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to get target invitation", err)
	}

	if targetMember.Status != domain.WorkspaceStatusPending {
		return utils.NewAppError(http.StatusBadRequest, "member is not in pending invitation state", domain.ErrInvalidInput)
	}

	if err := s.workspaceRepo.DeleteWorkspaceUser(ctx, targetMember.ID); err != nil {
		return utils.NewAppError(http.StatusInternalServerError, "failed to revoke invitation", err)
	}

	log.Info().Str("workspace_id", workspaceID).Str("target_user_id", targetUserID).Msg("Invitation revoked successfully")
	return nil
}
