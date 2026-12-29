package service

import (
	"context"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
)

func (s *workspaceService) GetUserResourceAccess(ctx context.Context, workspaceID, currentUserID, targetUserID, resourceType string) (*domain.UserResourceAccessResult, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	currentUserID = strings.TrimSpace(currentUserID)
	targetUserID = strings.TrimSpace(targetUserID)
	if workspaceID == "" || currentUserID == "" || targetUserID == "" {
		return nil, domain.ErrInvalidInput
	}

	caller, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, currentUserID)
	if err != nil {
		return nil, domain.ErrForbidden
	}

	items, err := s.workspaceRepo.GetUserResourceAccess(ctx, workspaceID, targetUserID, strings.TrimSpace(resourceType))
	if err != nil {
		return nil, err
	}

	canManage := caller.Role == domain.WorkspaceRoleOwner || caller.Role == domain.WorkspaceRoleAdmin
	return &domain.UserResourceAccessResult{
		WorkspaceID:  workspaceID,
		TargetUserID: targetUserID,
		Items:        items,
		CanManage:    canManage,
	}, nil
}

func (s *workspaceService) SetUserResourceAccess(ctx context.Context, workspaceID, currentUserID, targetUserID string, items []*domain.ResourceAccessItem) ([]*domain.ResourceAccessItem, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	currentUserID = strings.TrimSpace(currentUserID)
	targetUserID = strings.TrimSpace(targetUserID)
	if workspaceID == "" || currentUserID == "" || targetUserID == "" {
		return nil, domain.ErrInvalidInput
	}

	caller, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, currentUserID)
	if err != nil || (caller.Role != domain.WorkspaceRoleOwner && caller.Role != domain.WorkspaceRoleAdmin) {
		return nil, domain.ErrForbidden
	}

	if err := s.workspaceRepo.SetUserResourceAccess(ctx, workspaceID, targetUserID, items); err != nil {
		return nil, err
	}

	return s.workspaceRepo.GetUserResourceAccess(ctx, workspaceID, targetUserID, "")
}
