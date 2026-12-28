package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"
	platformports "github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

type projectService struct {
	projectRepo   ports.ProjectRepository
	workspaceRepo ports.WorkspaceRepository
	userRepo      platformports.UserRepository
	writeBehind   WriteBehindQueue
	readCache     ProjectReadCache
}

func NewProjectService(projectRepo ports.ProjectRepository, workspaceRepo ports.WorkspaceRepository) ports.ProjectService {
	return &projectService{
		projectRepo:   projectRepo,
		workspaceRepo: workspaceRepo,
	}
}

// SetUserRepo attaches the user repository for checking user-level subscription status.
func (s *projectService) SetUserRepo(u platformports.UserRepository) {
	s.userRepo = u
}

// SetWriteBehind attaches a Redis write-behind queue for batching upserts.
func (s *projectService) SetWriteBehind(wb WriteBehindQueue) {
	s.writeBehind = wb
}

// SetReadCache attaches a Redis read cache for Pull* queries.
func (s *projectService) SetReadCache(rc ProjectReadCache) {
	s.readCache = rc
}

// IsWriteBehindEnabled reports whether upserts are buffered via Redis write-behind.
func (s *projectService) IsWriteBehindEnabled() bool {
	return s.writeBehind != nil
}

func (s *projectService) PullProjects(ctx context.Context, workspaceID, userID string, lastSync *time.Time) ([]*domain.ProjectWithRole, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)

	if workspaceID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	// 1. Verify user's workspace membership
	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify workspace access", err)
	}

	if member.Status == domain.WorkspaceStatusDeleted {
		return nil, domain.ErrUnauthorized
	}

	// Workspace owner & admin have full visibility into all workspace projects
	isWorkspaceOwnerOrAdmin := member.Role == domain.WorkspaceRoleOwner || member.Role == domain.WorkspaceRoleAdmin

	// 2. Fetch projects
	projects, err := s.projectRepo.ListProjectsForUserInWorkspace(ctx, workspaceID, userID, isWorkspaceOwnerOrAdmin, lastSync)
	if err != nil {
		log.Error().Err(err).Str("workspace_id", workspaceID).Str("user_id", userID).Msg("Failed to list projects for pull")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to retrieve projects", err)
	}

	return projects, nil
}

func (s *projectService) CreateProject(ctx context.Context, workspaceID, userID, name, description string) (*domain.Project, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)
	name = strings.TrimSpace(name)

	if workspaceID == "" || userID == "" || name == "" {
		return nil, domain.ErrInvalidInput
	}

	// Verify user is workspace owner or admin
	member, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify workspace access", err)
	}

	if member.Status == domain.WorkspaceStatusDeleted {
		return nil, domain.ErrUnauthorized
	}

	if member.Role != domain.WorkspaceRoleOwner && member.Role != domain.WorkspaceRoleAdmin {
		return nil, utils.NewAppError(http.StatusForbidden, "only workspace owner or admin can create projects", domain.ErrUnauthorized)
	}

	// Verify workspace is active and not expired
	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	if err := s.ensureWritableForUser(ctx, ws, userID); err != nil {
		return nil, err
	}

	if ws.Status == domain.WorkspaceStatusInactive || ws.Status == domain.WorkspaceStatusExpired {
		return nil, utils.NewAppError(http.StatusForbidden, "workspace is inactive or expired; project creation is disabled", domain.ErrForbidden)
	}

	projectID, err := uuid.NewV7()
	if err != nil {
		projectID = uuid.Must(uuid.NewRandom())
	}

	now := time.Now().UTC()
	project := &domain.Project{
		ID:          projectID.String(),
		WorkspaceID: workspaceID,
		Name:        name,
		Description: description,
		Status:      domain.ProjectStatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := s.projectRepo.CreateProject(ctx, project); err != nil {
		log.Error().Err(err).Str("workspace_id", workspaceID).Str("user_id", userID).Msg("Failed to create project")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create project", err)
	}

	log.Info().Str("project_id", project.ID).Str("workspace_id", workspaceID).Str("user_id", userID).Msg("Project created successfully")
	return project, nil
}

func (s *projectService) UpdateProject(ctx context.Context, projectID, userID, name, description string) (*domain.Project, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)
	name = strings.TrimSpace(name)

	if projectID == "" || userID == "" || name == "" {
		return nil, domain.ErrInvalidInput
	}

	project, err := s.projectRepo.GetProjectByID(ctx, projectID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get project", err)
	}

	// Check user role: Workspace Owner OR Project Admin
	wsMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, project.WorkspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify workspace access", err)
	}

	// Verify workspace is active and not expired
	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, project.WorkspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrWorkspaceNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	if err := s.ensureWritableForUser(ctx, ws, userID); err != nil {
		return nil, err
	}

	if ws.Status == domain.WorkspaceStatusInactive || ws.Status == domain.WorkspaceStatusExpired {
		return nil, utils.NewAppError(http.StatusForbidden, "workspace is inactive or expired; project operations are disabled", domain.ErrForbidden)
	}

	canEdit := false
	if wsMember.Role == domain.WorkspaceRoleOwner {
		canEdit = true
	} else {
		// Check project_users for project admin role
		pu, err := s.projectRepo.GetProjectUser(ctx, project.ID, userID)
		if err == nil && pu != nil && pu.Role == domain.ProjectRoleAdmin {
			canEdit = true
		}
	}

	if !canEdit {
		return nil, utils.NewAppError(http.StatusForbidden, "only workspace owner or project admin can update this project", domain.ErrUnauthorized)
	}

	project.Name = name
	project.Description = description
	project.UpdatedAt = time.Now().UTC()

	if err := s.projectRepo.UpdateProject(ctx, project); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to update project")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update project", err)
	}

	log.Info().Str("project_id", projectID).Str("user_id", userID).Msg("Project updated successfully")
	return project, nil
}

func (s *projectService) DeleteProject(ctx context.Context, projectID, userID string) error {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" {
		return domain.ErrInvalidInput
	}

	project, err := s.projectRepo.GetProjectByID(ctx, projectID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to get project", err)
	}

	// Check user role: Workspace Owner OR Project Admin
	wsMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, project.WorkspaceID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to verify workspace access", err)
	}

	// Verify workspace is active and not expired
	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, project.WorkspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrWorkspaceNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}

	if err := s.ensureWritableForUser(ctx, ws, userID); err != nil {
		return err
	}

	if ws.Status == domain.WorkspaceStatusInactive || ws.Status == domain.WorkspaceStatusExpired {
		return utils.NewAppError(http.StatusForbidden, "workspace is inactive or expired; project operations are disabled", domain.ErrForbidden)
	}

	canDelete := false
	if wsMember.Role == domain.WorkspaceRoleOwner {
		canDelete = true
	} else {
		pu, err := s.projectRepo.GetProjectUser(ctx, project.ID, userID)
		if err == nil && pu != nil && pu.Role == domain.ProjectRoleAdmin {
			canDelete = true
		}
	}

	if !canDelete {
		return utils.NewAppError(http.StatusForbidden, "only workspace owner or project admin can delete this project", domain.ErrUnauthorized)
	}

	if err := s.projectRepo.DeleteProject(ctx, projectID); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to delete project")
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete project", err)
	}

	log.Info().Str("project_id", projectID).Str("user_id", userID).Msg("Project deleted successfully")
	return nil
}

func (s *projectService) GetUserProjectAccess(ctx context.Context, workspaceID, currentUserID, targetUserID string) (*domain.UserProjectAccessResult, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	currentUserID = strings.TrimSpace(currentUserID)
	targetUserID = strings.TrimSpace(targetUserID)

	if workspaceID == "" || currentUserID == "" || targetUserID == "" {
		return nil, domain.ErrInvalidInput
	}

	// 1. Verify current user workspace membership
	currentMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, currentUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
	}

	// 2. Verify target user workspace membership
	targetMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, targetUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify target user", err)
	}

	// 3. Determine if current user can manage target user overall
	canManageOverall := false
	if currentMember.Role == domain.WorkspaceRoleOwner {
		canManageOverall = true
	} else if currentMember.Role == domain.WorkspaceRoleAdmin {
		// Admin can only manage Members (not Owner or other Admins)
		if targetMember.Role == domain.WorkspaceRoleMember {
			canManageOverall = true
		}
	}

	// 4. Fetch all projects in the workspace
	allProjects, err := s.projectRepo.ListWorkspaceProjects(ctx, workspaceID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list projects", err)
	}

	// 5. Fetch target user's existing project access
	targetPUs, err := s.projectRepo.ListUserProjectUsersInWorkspace(ctx, workspaceID, targetUserID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list target project access", err)
	}

	targetPUMap := make(map[string]domain.ProjectRole)
	for _, pu := range targetPUs {
		targetPUMap[pu.ProjectID] = pu.Role
	}

	// 6. If admin, check which projects admin has 'admin' role in
	adminRoleMap := make(map[string]domain.ProjectRole)
	if currentMember.Role == domain.WorkspaceRoleAdmin {
		adminPUs, err := s.projectRepo.ListUserProjectUsersInWorkspace(ctx, workspaceID, currentUserID)
		if err == nil {
			for _, pu := range adminPUs {
				adminRoleMap[pu.ProjectID] = pu.Role
			}
		}
	}

	var resultProjects []*domain.MemberProjectAccess
	for _, p := range allProjects {
		hasAccess := false
		var role domain.ProjectRole = domain.ProjectRoleMember

		if targetMember.Role == domain.WorkspaceRoleOwner {
			hasAccess = true
			role = domain.ProjectRoleOwner
		} else if existingRole, exists := targetPUMap[p.ID]; exists {
			hasAccess = true
			role = existingRole
		}

		canManageThisProject := false
		if currentMember.Role == domain.WorkspaceRoleOwner {
			canManageThisProject = true
		} else if currentMember.Role == domain.WorkspaceRoleAdmin && targetMember.Role == domain.WorkspaceRoleMember {
			// Admin can only manage projects where they have 'admin' role
			if adminRoleMap[p.ID] == domain.ProjectRoleAdmin {
				canManageThisProject = true
			}
		}

		resultProjects = append(resultProjects, &domain.MemberProjectAccess{
			ProjectID:          p.ID,
			ProjectName:        p.Name,
			ProjectDescription: p.Description,
			HasAccess:          hasAccess,
			Role:               role,
			CanManage:          canManageThisProject,
		})
	}

	return &domain.UserProjectAccessResult{
		TargetUserID:   targetUserID,
		TargetUserName: "",
		TargetUserRole: string(targetMember.Role),
		Projects:       resultProjects,
		CanManage:      canManageOverall,
	}, nil
}

func (s *projectService) SetUserProjectAccess(
	ctx context.Context,
	workspaceID, currentUserID, targetUserID string,
	assignments []domain.ProjectAccessAssignment,
) ([]*domain.MemberProjectAccess, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	currentUserID = strings.TrimSpace(currentUserID)
	targetUserID = strings.TrimSpace(targetUserID)

	if workspaceID == "" || currentUserID == "" || targetUserID == "" {
		return nil, domain.ErrInvalidInput
	}

	// 1. Verify current user workspace membership & role
	currentMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, currentUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
	}

	if currentMember.Role != domain.WorkspaceRoleOwner && currentMember.Role != domain.WorkspaceRoleAdmin {
		return nil, utils.NewAppError(http.StatusForbidden, "only workspace owners and admins can manage project access", domain.ErrUnauthorized)
	}

	if err := s.ensureWorkspaceWritable(ctx, workspaceID); err != nil {
		return nil, err
	}

	// 2. Verify target user workspace membership & role
	targetMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, targetUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify target user", err)
	}

	// Admin can ONLY manage Members (cannot modify Owner or other Admins)
	if currentMember.Role == domain.WorkspaceRoleAdmin {
		if targetMember.Role != domain.WorkspaceRoleMember {
			return nil, utils.NewAppError(http.StatusForbidden, "admins can only manage project access for workspace members", domain.ErrUnauthorized)
		}
	}

	// If current user is Admin, fetch their project roles to verify they are admin on assigned projects
	adminRoleMap := make(map[string]domain.ProjectRole)
	if currentMember.Role == domain.WorkspaceRoleAdmin {
		adminPUs, err := s.projectRepo.ListUserProjectUsersInWorkspace(ctx, workspaceID, currentUserID)
		if err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify admin project permissions", err)
		}
		for _, pu := range adminPUs {
			adminRoleMap[pu.ProjectID] = pu.Role
		}
	}

	// 3. Process each assignment
	for _, a := range assignments {
		if currentMember.Role == domain.WorkspaceRoleAdmin {
			if adminRoleMap[a.ProjectID] != domain.ProjectRoleAdmin {
				return nil, utils.NewAppError(http.StatusForbidden, "admin does not have admin permission on project: "+a.ProjectID, domain.ErrUnauthorized)
			}
		}

		if a.HasAccess {
			role := a.Role
			if role == "" {
				role = domain.ProjectRoleMember
			}
			pu := &domain.ProjectUser{
				ProjectID: a.ProjectID,
				UserID:    targetUserID,
				Role:      role,
			}
			if err := s.projectRepo.UpsertProjectUser(ctx, pu); err != nil {
				log.Error().Err(err).Str("project_id", a.ProjectID).Str("user_id", targetUserID).Msg("Failed to upsert project user")
				return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update project access", err)
			}
		} else {
			if err := s.projectRepo.DeleteProjectUser(ctx, a.ProjectID, targetUserID); err != nil {
				log.Error().Err(err).Str("project_id", a.ProjectID).Str("user_id", targetUserID).Msg("Failed to delete project user")
				return nil, utils.NewAppError(http.StatusInternalServerError, "failed to revoke project access", err)
			}
		}
	}

	// 4. Return updated access state
	res, err := s.GetUserProjectAccess(ctx, workspaceID, currentUserID, targetUserID)
	if err != nil {
		return nil, err
	}

	log.Info().Str("workspace_id", workspaceID).Str("target_user_id", targetUserID).Int("assignments_count", len(assignments)).Msg("User project access updated successfully")
	return res.Projects, nil
}

func (s *projectService) GetProjectMembers(ctx context.Context, workspaceID, projectID, currentUserID string) (*domain.ProjectMembersResult, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	projectID = strings.TrimSpace(projectID)
	currentUserID = strings.TrimSpace(currentUserID)

	if workspaceID == "" || projectID == "" || currentUserID == "" {
		return nil, domain.ErrInvalidInput
	}

	// 1. Verify project exists & belongs to workspace
	project, err := s.projectRepo.GetProjectByID(ctx, projectID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get project", err)
	}
	if project.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}

	// 2. Verify current user membership
	currentMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, currentUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
	}

	// 3. Determine if current user can manage this project
	canManage := false
	if currentMember.Role == domain.WorkspaceRoleOwner {
		canManage = true
	} else if currentMember.Role == domain.WorkspaceRoleAdmin {
		pu, err := s.projectRepo.GetProjectUser(ctx, projectID, currentUserID)
		if err == nil && pu != nil && pu.Role == domain.ProjectRoleAdmin {
			canManage = true
		}
	}

	// 4. Fetch all workspace members
	teams, err := s.workspaceRepo.GetWorkspaceTeams(ctx, workspaceID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get workspace teams", err)
	}

	// 5. Fetch project users
	projectUsers, err := s.projectRepo.ListProjectUsers(ctx, projectID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list project users", err)
	}

	puMap := make(map[string]domain.ProjectRole)
	for _, pu := range projectUsers {
		puMap[pu.UserID] = pu.Role
	}

	var details []*domain.ProjectMemberDetail
	for _, m := range teams {
		detail := &domain.ProjectMemberDetail{
			UserID:        m.UserID,
			Name:          m.Name,
			Email:         m.Email,
			WorkspaceRole: m.Role,
		}

		if m.Role == domain.WorkspaceRoleOwner {
			detail.HasAccess = true
			detail.ProjectRole = domain.ProjectRoleOwner
			detail.CanManage = false
		} else {
			if pRole, exists := puMap[m.UserID]; exists {
				detail.HasAccess = true
				detail.ProjectRole = pRole
			} else {
				detail.HasAccess = false
				detail.ProjectRole = domain.ProjectRoleMember
			}

			if !canManage {
				detail.CanManage = false
			} else if currentMember.Role == domain.WorkspaceRoleOwner {
				detail.CanManage = true
			} else if currentMember.Role == domain.WorkspaceRoleAdmin {
				// Project Admin can only manage workspace members
				detail.CanManage = (m.Role == domain.WorkspaceRoleMember)
			}
		}

		details = append(details, detail)
	}

	return &domain.ProjectMembersResult{
		ProjectID:   project.ID,
		ProjectName: project.Name,
		CanManage:   canManage,
		Members:     details,
	}, nil
}

func (s *projectService) SetProjectMembers(ctx context.Context, workspaceID, projectID, currentUserID string, assignments []domain.ProjectMemberAssignment) ([]*domain.ProjectMemberDetail, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	projectID = strings.TrimSpace(projectID)
	currentUserID = strings.TrimSpace(currentUserID)

	if workspaceID == "" || projectID == "" || currentUserID == "" {
		return nil, domain.ErrInvalidInput
	}

	// 1. Verify project exists & belongs to workspace
	project, err := s.projectRepo.GetProjectByID(ctx, projectID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get project", err)
	}
	if project.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}

	// 2. Verify current user caller permissions
	currentMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, currentUserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrUnauthorized
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to verify permissions", err)
	}

	if currentMember.Role != domain.WorkspaceRoleOwner && currentMember.Role != domain.WorkspaceRoleAdmin {
		return nil, utils.NewAppError(http.StatusForbidden, "only workspace owners or project admins can manage project members", domain.ErrUnauthorized)
	}

	if err := s.ensureWorkspaceWritable(ctx, workspaceID); err != nil {
		return nil, err
	}

	if currentMember.Role == domain.WorkspaceRoleAdmin {
		pu, err := s.projectRepo.GetProjectUser(ctx, projectID, currentUserID)
		if err != nil || pu == nil || pu.Role != domain.ProjectRoleAdmin {
			return nil, utils.NewAppError(http.StatusForbidden, "admin user does not have admin permission on this project", domain.ErrUnauthorized)
		}
	}

	// 3. Process each assignment
	for _, a := range assignments {
		targetMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, workspaceID, a.UserID)
		if err != nil {
			continue
		}

		// Owner cannot be modified
		if targetMember.Role == domain.WorkspaceRoleOwner {
			continue
		}

		// If caller is Admin, target must be Member
		if currentMember.Role == domain.WorkspaceRoleAdmin {
			if targetMember.Role != domain.WorkspaceRoleMember {
				return nil, utils.NewAppError(http.StatusForbidden, "admins can only manage project access for workspace members", domain.ErrUnauthorized)
			}
		}

		if a.HasAccess {
			role := a.Role
			if role == "" {
				role = domain.ProjectRoleMember
			}
			pu := &domain.ProjectUser{
				ProjectID: projectID,
				UserID:    a.UserID,
				Role:      role,
			}
			if err := s.projectRepo.UpsertProjectUser(ctx, pu); err != nil {
				log.Error().Err(err).Str("project_id", projectID).Str("user_id", a.UserID).Msg("Failed to upsert project member")
				return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update project member", err)
			}
		} else {
			if err := s.projectRepo.DeleteProjectUser(ctx, projectID, a.UserID); err != nil {
				log.Error().Err(err).Str("project_id", projectID).Str("user_id", a.UserID).Msg("Failed to delete project member")
				return nil, utils.NewAppError(http.StatusInternalServerError, "failed to remove project member", err)
			}
		}
	}

	// 4. Return updated member details
	res, err := s.GetProjectMembers(ctx, workspaceID, projectID, currentUserID)
	if err != nil {
		return nil, err
	}

	log.Info().Str("workspace_id", workspaceID).Str("project_id", projectID).Int("assignments_count", len(assignments)).Msg("Project members updated successfully")
	return res.Members, nil
}

func (s *projectService) verifyProjectAccess(ctx context.Context, projectID, userID string) (*domain.Project, error) {
	project, err := s.projectRepo.GetProjectByID(ctx, projectID)
	if err != nil {
		return nil, utils.NewAppError(http.StatusNotFound, "project not found", domain.ErrNotFound)
	}

	wsMember, err := s.workspaceRepo.GetWorkspaceUser(ctx, project.WorkspaceID, userID)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}

	if wsMember.Role == domain.WorkspaceRoleOwner || wsMember.Role == domain.WorkspaceRoleAdmin {
		return project, nil
	}

	// Check if member has access to this project
	pu, err := s.projectRepo.GetProjectUser(ctx, projectID, userID)
	if err != nil || pu == nil {
		return nil, domain.ErrUnauthorized
	}

	return project, nil
}

// verifyProjectWritable verifies project access and rejects the call when the workspace is expired (read-only).
func (s *projectService) verifyProjectWritable(ctx context.Context, projectID, userID string) (*domain.Project, error) {
	project, err := s.verifyProjectAccess(ctx, projectID, userID)
	if err != nil {
		return nil, err
	}
	if err := s.ensureWritableForUserID(ctx, project.WorkspaceID, userID); err != nil {
		return nil, err
	}
	return project, nil
}

// ensureWritableForUser checks the user's Pro subscription status when userRepo is configured,
// falling back to workspace-level expiry only when userRepo is nil.
func (s *projectService) ensureWritableForUser(ctx context.Context, ws *domain.Workspace, userID string) error {
	if s.userRepo != nil && userID != "" {
		user, err := s.userRepo.FindByID(ctx, userID)
		if err != nil {
			if errors.Is(err, domain.ErrUserNotFound) {
				return domain.ErrUserNotFound
			}
			return utils.NewAppError(http.StatusInternalServerError, "failed to verify user", err)
		}
		return user.EnsureProActive()
	}
	return ws.EnsureWritable()
}

func (s *projectService) ensureWritableForUserID(ctx context.Context, workspaceID, userID string) error {
	if s.userRepo != nil && userID != "" {
		user, err := s.userRepo.FindByID(ctx, userID)
		if err != nil {
			if errors.Is(err, domain.ErrUserNotFound) {
				return domain.ErrUserNotFound
			}
			return utils.NewAppError(http.StatusInternalServerError, "failed to verify user", err)
		}
		return user.EnsureProActive()
	}
	return s.ensureWorkspaceWritable(ctx, workspaceID)
}

// ensureWorkspaceWritable returns domain.ErrWorkspaceExpired when the workspace subscription has expired.
func (s *projectService) ensureWorkspaceWritable(ctx context.Context, workspaceID string) error {
	ws, err := s.workspaceRepo.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrWorkspaceNotFound
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to get workspace", err)
	}
	return ws.EnsureWritable()
}

// GetProjectWorkspaceID returns the workspace ID of a project the user can access.
func (s *projectService) GetProjectWorkspaceID(ctx context.Context, projectID, userID string) (string, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)
	if projectID == "" || userID == "" {
		return "", domain.ErrInvalidInput
	}
	project, err := s.verifyProjectAccess(ctx, projectID, userID)
	if err != nil {
		return "", err
	}
	return project.WorkspaceID, nil
}

func (s *projectService) PullEnvironments(ctx context.Context, projectID, userID string) ([]*domain.Environment, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	if _, err := s.verifyProjectAccess(ctx, projectID, userID); err != nil {
		return nil, err
	}

	if s.readCache != nil {
		if cached, ok := s.readCache.GetEnvironments(ctx, projectID); ok {
			return cached, nil
		}
	}

	envs, err := s.projectRepo.GetEnvironmentsByProject(ctx, projectID)
	if err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to pull environments")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to retrieve environments", err)
	}
	if s.readCache != nil {
		s.readCache.SetEnvironments(ctx, projectID, envs)
	}

	return envs, nil
}

func (s *projectService) UpsertEnvironment(ctx context.Context, projectID, userID string, env *domain.Environment) (*domain.Environment, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" || env == nil {
		return nil, domain.ErrInvalidInput
	}

	proj, err := s.verifyProjectWritable(ctx, projectID, userID)
	if err != nil {
		return nil, err
	}

	if _, err := uuid.Parse(env.ID); err != nil {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		env.ID = id.String()
	}

	now := time.Now().UTC()
	for _, v := range env.Values {
		if _, err := uuid.Parse(v.ID); err != nil {
			vid, err := uuid.NewV7()
			if err != nil {
				vid = uuid.Must(uuid.NewRandom())
			}
			v.ID = vid.String()
		}
		v.EnvID = env.ID
		v.CreatedAt = now
		v.UpdatedAt = now
	}

	env.ProjectID = projectID
	env.CreatedAt = now
	env.UpdatedAt = now

	if s.writeBehind != nil {
		if err := s.writeBehind.EnqueueEnvironments(ctx, projectID, proj.WorkspaceID, userID, []*domain.Environment{env}); err == nil {
			return env, nil
		} else {
			log.Warn().Err(err).Str("project_id", projectID).Str("env_id", env.ID).Msg("Write-behind enqueue failed, falling back to direct DB upsert")
		}
	}

	if err := s.projectRepo.UpsertEnvironment(ctx, env); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Str("env_id", env.ID).Msg("Failed to upsert environment")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to save environment", err)
	}
	if s.readCache != nil {
		s.readCache.InvalidateProject(ctx, projectID)
	}

	saved, err := s.projectRepo.GetEnvironmentByID(ctx, env.ID)
	if err != nil {
		return env, nil
	}

	log.Info().Str("project_id", projectID).Str("env_id", env.ID).Msg("Environment upserted successfully")
	return saved, nil
}

func (s *projectService) DeleteEnvironment(ctx context.Context, projectID, envID, userID string) error {
	projectID = strings.TrimSpace(projectID)
	envID = strings.TrimSpace(envID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || envID == "" || userID == "" {
		return domain.ErrInvalidInput
	}

	if _, err := s.verifyProjectWritable(ctx, projectID, userID); err != nil {
		return err
	}

	if _, err := uuid.Parse(envID); err != nil {
		log.Warn().Str("project_id", projectID).Str("env_id", envID).Msg("Skipping delete for non-UUID environment id")
		return nil
	}

	if s.writeBehind != nil {
		if err := s.writeBehind.Flush(ctx); err != nil {
			log.Warn().Err(err).Str("project_id", projectID).Msg("Failed to flush write-behind buffer before DeleteEnvironment")
		}
	}

	if err := s.projectRepo.DeleteEnvironment(ctx, projectID, envID); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Str("env_id", envID).Msg("Failed to delete environment")
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete environment", err)
	}
	if s.readCache != nil {
		s.readCache.InvalidateProject(ctx, projectID)
	}

	log.Info().Str("project_id", projectID).Str("env_id", envID).Msg("Environment deleted successfully")
	return nil
}

func (s *projectService) SyncEnvironments(ctx context.Context, projectID, userID string, envs []*domain.Environment) ([]*domain.Environment, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	proj, err := s.verifyProjectWritable(ctx, projectID, userID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	for _, env := range envs {
		if _, err := uuid.Parse(env.ID); err != nil {
			id, err := uuid.NewV7()
			if err != nil {
				id = uuid.Must(uuid.NewRandom())
			}
			env.ID = id.String()
		}
		env.ProjectID = projectID
		env.CreatedAt = now
		env.UpdatedAt = now
		for _, v := range env.Values {
			if _, err := uuid.Parse(v.ID); err != nil {
				vid, err := uuid.NewV7()
				if err != nil {
					vid = uuid.Must(uuid.NewRandom())
				}
				v.ID = vid.String()
			}
			v.EnvID = env.ID
			v.CreatedAt = now
			v.UpdatedAt = now
		}
	}

	if s.writeBehind != nil {
		if err := s.writeBehind.EnqueueEnvironments(ctx, projectID, proj.WorkspaceID, userID, envs); err == nil {
			return envs, nil
		} else {
			log.Warn().Err(err).Str("project_id", projectID).Msg("Write-behind enqueue failed, falling back to direct DB sync environments")
		}
	}

	if err := s.projectRepo.SyncEnvironments(ctx, projectID, envs); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to sync environments")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to sync environments", err)
	}
	if s.readCache != nil {
		s.readCache.InvalidateProject(ctx, projectID)
	}

	return s.projectRepo.GetEnvironmentsByProject(ctx, projectID)
}

func (s *projectService) PullFolders(ctx context.Context, projectID, userID string) ([]*domain.Folder, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	if _, err := s.verifyProjectAccess(ctx, projectID, userID); err != nil {
		return nil, err
	}

	if s.readCache != nil {
		if cached, ok := s.readCache.GetFolders(ctx, projectID); ok {
			return cached, nil
		}
	}

	folders, err := s.projectRepo.GetFoldersByProject(ctx, projectID)
	if err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to get folders for project")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get folders", err)
	}
	if s.readCache != nil {
		s.readCache.SetFolders(ctx, projectID, folders)
	}

	return folders, nil
}

func (s *projectService) UpsertFolder(ctx context.Context, projectID, userID string, folder *domain.Folder) (*domain.Folder, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" || folder == nil {
		return nil, domain.ErrInvalidInput
	}

	proj, err := s.verifyProjectWritable(ctx, projectID, userID)
	if err != nil {
		return nil, err
	}

	fID := strings.TrimPrefix(folder.ID, "folder-")
	if _, err := uuid.Parse(fID); err != nil {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		folder.ID = id.String()
	} else {
		folder.ID = fID
	}
	if folder.ParentID != nil {
		pID := strings.TrimPrefix(*folder.ParentID, "folder-")
		if _, err := uuid.Parse(pID); err == nil {
			folder.ParentID = &pID
		} else {
			folder.ParentID = nil
		}
	}
	folder.ProjectID = projectID
	now := time.Now().UTC()
	folder.CreatedAt = now
	folder.UpdatedAt = now

	if s.writeBehind != nil {
		if err := s.writeBehind.EnqueueFolders(ctx, projectID, proj.WorkspaceID, userID, []*domain.Folder{folder}); err == nil {
			return folder, nil
		} else {
			log.Warn().Err(err).Str("project_id", projectID).Str("folder_id", folder.ID).Msg("Write-behind enqueue failed, falling back to direct DB upsert folder")
		}
	}

	if err := s.projectRepo.UpsertFolder(ctx, folder); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Str("folder_id", folder.ID).Msg("Failed to upsert folder")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to upsert folder", err)
	}
	if s.readCache != nil {
		s.readCache.InvalidateProject(ctx, projectID)
	}

	return s.projectRepo.GetFolderByID(ctx, folder.ID)
}

func (s *projectService) DeleteFolder(ctx context.Context, projectID, folderID, userID string) error {
	projectID = strings.TrimSpace(projectID)
	folderID = strings.TrimPrefix(strings.TrimSpace(folderID), "folder-")
	userID = strings.TrimSpace(userID)

	if projectID == "" || folderID == "" || userID == "" {
		return domain.ErrInvalidInput
	}

	if _, err := s.verifyProjectWritable(ctx, projectID, userID); err != nil {
		return err
	}

	if s.writeBehind != nil {
		if err := s.writeBehind.Flush(ctx); err != nil {
			log.Warn().Err(err).Str("project_id", projectID).Msg("Failed to flush write-behind buffer before DeleteFolder")
		}
	}

	if err := s.projectRepo.DeleteFolder(ctx, projectID, folderID); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Str("folder_id", folderID).Msg("Failed to delete folder")
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete folder", err)
	}
	if s.readCache != nil {
		s.readCache.InvalidateProject(ctx, projectID)
	}

	log.Info().Str("project_id", projectID).Str("folder_id", folderID).Msg("Folder deleted successfully")
	return nil
}

func (s *projectService) SyncFolders(ctx context.Context, projectID, userID string, folders []*domain.Folder) ([]*domain.Folder, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	proj, err := s.verifyProjectWritable(ctx, projectID, userID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	for _, folder := range folders {
		fID := strings.TrimPrefix(folder.ID, "folder-")
		if _, err := uuid.Parse(fID); err != nil {
			id, err := uuid.NewV7()
			if err != nil {
				id = uuid.Must(uuid.NewRandom())
			}
			folder.ID = id.String()
		} else {
			folder.ID = fID
		}
		if folder.ParentID != nil {
			pID := strings.TrimPrefix(*folder.ParentID, "folder-")
			if _, err := uuid.Parse(pID); err == nil {
				folder.ParentID = &pID
			} else {
				folder.ParentID = nil
			}
		}
		folder.ProjectID = projectID
		folder.CreatedAt = now
		folder.UpdatedAt = now
	}

	if s.writeBehind != nil {
		if err := s.writeBehind.EnqueueFolders(ctx, projectID, proj.WorkspaceID, userID, folders); err == nil {
			return folders, nil
		} else {
			log.Warn().Err(err).Str("project_id", projectID).Msg("Write-behind enqueue failed, falling back to direct DB sync folders")
		}
	}

	if err := s.projectRepo.SyncFolders(ctx, projectID, folders); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to sync folders")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to sync folders", err)
	}
	if s.readCache != nil {
		s.readCache.InvalidateProject(ctx, projectID)
	}

	return s.projectRepo.GetFoldersByProject(ctx, projectID)
}

func (s *projectService) PullRequests(ctx context.Context, projectID, userID string) ([]*domain.Request, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	if _, err := s.verifyProjectAccess(ctx, projectID, userID); err != nil {
		return nil, err
	}

	if s.readCache != nil {
		if cached, ok := s.readCache.GetRequests(ctx, projectID); ok {
			return cached, nil
		}
	}

	reqs, err := s.projectRepo.GetRequestsByProject(ctx, projectID)
	if err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to get requests for project")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get requests", err)
	}
	if s.readCache != nil {
		s.readCache.SetRequests(ctx, projectID, reqs)
	}

	return reqs, nil
}

func (s *projectService) UpsertRequest(ctx context.Context, projectID, userID string, req *domain.Request) (*domain.Request, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" || req == nil {
		return nil, domain.ErrInvalidInput
	}

	proj, err := s.verifyProjectWritable(ctx, projectID, userID)
	if err != nil {
		return nil, err
	}

	rID := strings.TrimPrefix(req.ID, "req-")
	if _, err := uuid.Parse(rID); err != nil {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		req.ID = id.String()
	} else {
		req.ID = rID
	}
	if req.FolderID != nil {
		fID := strings.TrimPrefix(*req.FolderID, "folder-")
		if _, err := uuid.Parse(fID); err == nil {
			req.FolderID = &fID
		} else {
			req.FolderID = nil
		}
	}
	req.ProjectID = projectID

	reqType := strings.ToLower(strings.TrimSpace(string(req.Type)))
	if reqType != "rest" && reqType != "graphql" && reqType != "grpc" && reqType != "websocket" {
		reqType = "rest"
	}
	req.Type = domain.RequestType(reqType)
	now := time.Now().UTC()
	req.CreatedAt = now
	req.UpdatedAt = now

	if s.writeBehind != nil {
		if err := s.writeBehind.EnqueueRequests(ctx, projectID, proj.WorkspaceID, userID, []*domain.Request{req}); err == nil {
			return req, nil
		} else {
			log.Warn().Err(err).Str("project_id", projectID).Str("request_id", req.ID).Msg("Write-behind enqueue failed, falling back to direct DB upsert request")
		}
	}

	if err := s.projectRepo.UpsertRequest(ctx, req); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Str("request_id", req.ID).Msg("Failed to upsert request")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to upsert request", err)
	}
	if s.readCache != nil {
		s.readCache.InvalidateProject(ctx, projectID)
	}

	return s.projectRepo.GetRequestByID(ctx, req.ID)
}

func (s *projectService) DeleteRequest(ctx context.Context, projectID, requestID, userID string) error {
	projectID = strings.TrimSpace(projectID)
	requestID = strings.TrimPrefix(strings.TrimSpace(requestID), "req-")
	userID = strings.TrimSpace(userID)

	if projectID == "" || requestID == "" || userID == "" {
		return domain.ErrInvalidInput
	}

	if _, err := s.verifyProjectWritable(ctx, projectID, userID); err != nil {
		return err
	}

	if s.writeBehind != nil {
		if err := s.writeBehind.Flush(ctx); err != nil {
			log.Warn().Err(err).Str("project_id", projectID).Msg("Failed to flush write-behind buffer before DeleteRequest")
		}
	}

	if err := s.projectRepo.DeleteRequest(ctx, projectID, requestID); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Str("request_id", requestID).Msg("Failed to delete request")
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete request", err)
	}
	if s.readCache != nil {
		s.readCache.InvalidateProject(ctx, projectID)
	}

	log.Info().Str("project_id", projectID).Str("request_id", requestID).Msg("Request deleted successfully")
	return nil
}

func (s *projectService) SyncRequests(ctx context.Context, projectID, userID string, requests []*domain.Request) ([]*domain.Request, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	proj, err := s.verifyProjectWritable(ctx, projectID, userID)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	for _, req := range requests {
		rID := strings.TrimPrefix(req.ID, "req-")
		if _, err := uuid.Parse(rID); err != nil {
			id, err := uuid.NewV7()
			if err != nil {
				id = uuid.Must(uuid.NewRandom())
			}
			req.ID = id.String()
		} else {
			req.ID = rID
		}
		if req.FolderID != nil {
			fID := strings.TrimPrefix(*req.FolderID, "folder-")
			if _, err := uuid.Parse(fID); err == nil {
				req.FolderID = &fID
			} else {
				req.FolderID = nil
			}
		}
		req.ProjectID = projectID
		req.CreatedAt = now
		req.UpdatedAt = now
	}

	if s.writeBehind != nil {
		if err := s.writeBehind.EnqueueRequests(ctx, projectID, proj.WorkspaceID, userID, requests); err == nil {
			return requests, nil
		} else {
			log.Warn().Err(err).Str("project_id", projectID).Msg("Write-behind enqueue failed, falling back to direct DB sync requests")
		}
	}

	if err := s.projectRepo.SyncRequests(ctx, projectID, requests); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to sync requests")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to sync requests", err)
	}
	if s.readCache != nil {
		s.readCache.InvalidateProject(ctx, projectID)
	}

	return s.projectRepo.GetRequestsByProject(ctx, projectID)
}

func (s *projectService) PullTestSuites(ctx context.Context, projectID, userID string) ([]*domain.TestSuite, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	if _, err := s.verifyProjectAccess(ctx, projectID, userID); err != nil {
		return nil, err
	}

	suites, err := s.projectRepo.GetTestSuitesByProject(ctx, projectID)
	if err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to get test suites for project")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to get test suites", err)
	}
	return suites, nil
}

func (s *projectService) UpsertTestSuite(ctx context.Context, projectID, userID string, suite *domain.TestSuite) (*domain.TestSuite, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" || suite == nil {
		return nil, domain.ErrInvalidInput
	}

	if _, err := s.verifyProjectWritable(ctx, projectID, userID); err != nil {
		return nil, err
	}

	sID := strings.TrimPrefix(suite.ID, "suite-")
	if _, err := uuid.Parse(sID); err != nil {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		suite.ID = id.String()
	} else {
		suite.ID = sID
	}
	suite.ProjectID = projectID

	if err := s.projectRepo.UpsertTestSuite(ctx, suite); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Str("test_suite_id", suite.ID).Msg("Failed to upsert test suite")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to upsert test suite", err)
	}

	return s.projectRepo.GetTestSuiteByID(ctx, suite.ID)
}

func (s *projectService) DeleteTestSuite(ctx context.Context, projectID, testSuiteID, userID string) error {
	projectID = strings.TrimSpace(projectID)
	testSuiteID = strings.TrimPrefix(strings.TrimSpace(testSuiteID), "suite-")
	userID = strings.TrimSpace(userID)

	if projectID == "" || testSuiteID == "" || userID == "" {
		return domain.ErrInvalidInput
	}

	if _, err := s.verifyProjectWritable(ctx, projectID, userID); err != nil {
		return err
	}

	if err := s.projectRepo.DeleteTestSuite(ctx, projectID, testSuiteID); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Str("test_suite_id", testSuiteID).Msg("Failed to delete test suite")
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete test suite", err)
	}
	return nil
}

func (s *projectService) SyncTestSuites(ctx context.Context, projectID, userID string, suites []*domain.TestSuite) ([]*domain.TestSuite, error) {
	projectID = strings.TrimSpace(projectID)
	userID = strings.TrimSpace(userID)

	if projectID == "" || userID == "" {
		return nil, domain.ErrInvalidInput
	}

	if _, err := s.verifyProjectWritable(ctx, projectID, userID); err != nil {
		return nil, err
	}

	for _, suite := range suites {
		sID := strings.TrimPrefix(suite.ID, "suite-")
		if _, err := uuid.Parse(sID); err != nil {
			id, err := uuid.NewV7()
			if err != nil {
				id = uuid.Must(uuid.NewRandom())
			}
			suite.ID = id.String()
		} else {
			suite.ID = sID
		}
		suite.ProjectID = projectID
	}

	if err := s.projectRepo.SyncTestSuites(ctx, projectID, suites); err != nil {
		log.Error().Err(err).Str("project_id", projectID).Msg("Failed to sync test suites")
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to sync test suites", err)
	}

	return s.projectRepo.GetTestSuitesByProject(ctx, projectID)
}



