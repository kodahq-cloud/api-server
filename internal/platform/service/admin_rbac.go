package service

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/security"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

var nonSlugCharRe = regexp.MustCompile(`[^a-z0-9_-]+`)

func slugifyRoleName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "-", "_")
	s = nonSlugCharRe.ReplaceAllString(s, "")
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	return strings.Trim(s, "_-")
}

func (s *adminService) ResolveAdminAccess(ctx context.Context, adminID string) (bool, []string, error) {
	admin, err := s.repo.GetAdminByID(ctx, adminID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return false, nil, nil
		}
		return false, nil, err
	}
	if !admin.IsActive {
		return false, nil, nil
	}
	perms := []string(admin.Permissions)
	// Safety fallback if legacy superadmin row has no role_id yet
	if len(perms) == 0 && strings.EqualFold(admin.Role, "superadmin") {
		perms = []string{domain.AdminPermAll}
	}
	return true, perms, nil
}

func (s *adminService) ListAdminRoles(ctx context.Context) ([]domain.AdminRole, error) {
	return s.repo.ListAdminRoles(ctx)
}

func (s *adminService) CreateAdminRole(ctx context.Context, actorID string, req domain.AdminRoleCreateRequest) (*domain.AdminRole, error) {
	name := strings.TrimSpace(req.Name)
	if len(name) < 2 {
		return nil, utils.NewAppError(http.StatusBadRequest, "role name must be at least 2 characters")
	}

	slug := slugifyRoleName(req.Slug)
	if slug == "" {
		slug = slugifyRoleName(name)
	}
	if len(slug) < 2 {
		return nil, utils.NewAppError(http.StatusBadRequest, "role slug must be at least 2 characters")
	}

	sanitized := domain.SanitizeAdminPermissions(req.Permissions)

	// Prevent privilege escalation: only someone with "*" can grant "*"
	if domain.HasPermission(sanitized, domain.AdminPermAll) && len(sanitized) == 1 && sanitized[0] == domain.AdminPermAll {
		_, actorPerms, err := s.ResolveAdminAccess(ctx, actorID)
		if err != nil {
			return nil, err
		}
		if !domain.HasPermission(actorPerms, domain.AdminPermAll) {
			return nil, utils.NewAppError(http.StatusForbidden, "only superadmin can grant wildcard (*) permission")
		}
	}

	created, err := s.repo.CreateAdminRole(ctx, domain.AdminRole{
		Name:        name,
		Slug:        slug,
		Description: strings.TrimSpace(req.Description),
		Permissions: domain.StringList(sanitized),
		IsSystem:    false,
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "role name or slug already exists")
		}
		return nil, err
	}
	return created, nil
}

func (s *adminService) UpdateAdminRole(ctx context.Context, actorID, roleID string, req domain.AdminRoleUpdateRequest) (*domain.AdminRole, error) {
	existing, err := s.repo.GetAdminRoleByID(ctx, roleID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "role not found")
		}
		return nil, err
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if len(name) < 2 {
			return nil, utils.NewAppError(http.StatusBadRequest, "role name must be at least 2 characters")
		}
		existing.Name = name
	}
	if req.Description != nil {
		existing.Description = strings.TrimSpace(*req.Description)
	}
	if req.HasPerms {
		sanitized := domain.SanitizeAdminPermissions(req.Permissions)
		if existing.Slug == "superadmin" && !(len(sanitized) == 1 && sanitized[0] == domain.AdminPermAll) {
			return nil, utils.NewAppError(http.StatusBadRequest, "superadmin role must retain full (*) permissions")
		}
		if len(sanitized) == 1 && sanitized[0] == domain.AdminPermAll {
			_, actorPerms, err := s.ResolveAdminAccess(ctx, actorID)
			if err != nil {
				return nil, err
			}
			if !domain.HasPermission(actorPerms, domain.AdminPermAll) {
				return nil, utils.NewAppError(http.StatusForbidden, "only superadmin can assign wildcard (*) permission")
			}
		}
		existing.Permissions = domain.StringList(sanitized)
	}

	updated, err := s.repo.UpdateAdminRole(ctx, *existing)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "role name already exists")
		}
		return nil, err
	}
	return updated, nil
}

func (s *adminService) DeleteAdminRole(ctx context.Context, roleID string) error {
	existing, err := s.repo.GetAdminRoleByID(ctx, roleID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return utils.NewAppError(http.StatusNotFound, "role not found")
		}
		return err
	}
	if existing.IsSystem {
		return utils.NewAppError(http.StatusBadRequest, "system roles cannot be deleted")
	}
	count, err := s.repo.CountAdminsByRoleID(ctx, roleID)
	if err != nil {
		return err
	}
	if count > 0 {
		return utils.NewAppError(http.StatusConflict, "cannot delete role that is currently assigned to administrators")
	}
	return s.repo.DeleteAdminRole(ctx, roleID)
}

func (s *adminService) ListAdmins(ctx context.Context, filter domain.AdminListFilter) (*domain.AdminListResponse, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}

	items, total, err := s.repo.ListAdmins(ctx, filter)
	if err != nil {
		return nil, err
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + filter.Limit - 1) / filter.Limit
	}
	return &domain.AdminListResponse{
		Items:      items,
		Total:      total,
		Page:       filter.Page,
		Limit:      filter.Limit,
		TotalPages: totalPages,
	}, nil
}

func (s *adminService) CreateAdmin(ctx context.Context, actorID string, req domain.AdminCreateRequest) (*domain.Admin, error) {
	role, err := s.repo.GetAdminRoleByID(ctx, strings.TrimSpace(req.RoleID))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusBadRequest, "selected role does not exist")
		}
		return nil, err
	}

	// Prevent privilege escalation: only superadmin can create a superadmin
	if role.Slug == "superadmin" || (len(role.Permissions) == 1 && role.Permissions[0] == domain.AdminPermAll) {
		_, actorPerms, err := s.ResolveAdminAccess(ctx, actorID)
		if err != nil {
			return nil, err
		}
		if !(len(actorPerms) == 1 && actorPerms[0] == domain.AdminPermAll) {
			return nil, utils.NewAppError(http.StatusForbidden, "only superadmin can assign the superadmin role")
		}
	}

	hashed, err := security.HashPassword(req.Password)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to hash password", err)
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	roleID := role.ID
	created, err := s.repo.CreateAdmin(ctx, domain.Admin{
		Name:     strings.TrimSpace(req.Name),
		Email:    strings.ToLower(strings.TrimSpace(req.Email)),
		Password: hashed,
		Role:     role.Slug,
		RoleID:   &roleID,
		IsActive: isActive,
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "an administrator with this email already exists")
		}
		return nil, err
	}
	return created, nil
}

func (s *adminService) UpdateAdmin(ctx context.Context, actorID, targetID string, req domain.AdminUpdateRequest) (*domain.Admin, error) {
	existing, err := s.repo.GetAdminByID(ctx, targetID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "administrator not found")
		}
		return nil, err
	}

	wasSuper := existing.Role == "superadmin" || (len(existing.Permissions) == 1 && existing.Permissions[0] == domain.AdminPermAll)

	if req.Name != nil {
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.Email != nil {
		existing.Email = strings.ToLower(strings.TrimSpace(*req.Email))
	}
	if req.RoleID != nil && strings.TrimSpace(*req.RoleID) != "" {
		role, err := s.repo.GetAdminRoleByID(ctx, strings.TrimSpace(*req.RoleID))
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil, utils.NewAppError(http.StatusBadRequest, "selected role does not exist")
			}
			return nil, err
		}
		newIsSuper := role.Slug == "superadmin" || (len(role.Permissions) == 1 && role.Permissions[0] == domain.AdminPermAll)
		if (wasSuper || newIsSuper) && actorID != "" {
			_, actorPerms, err := s.ResolveAdminAccess(ctx, actorID)
			if err != nil {
				return nil, err
			}
			if !(len(actorPerms) == 1 && actorPerms[0] == domain.AdminPermAll) {
				return nil, utils.NewAppError(http.StatusForbidden, "only superadmin can modify or assign the superadmin role")
			}
		}
		roleID := role.ID
		existing.RoleID = &roleID
		existing.Role = role.Slug
	}
	if req.IsActive != nil {
		if actorID == targetID && !*req.IsActive {
			return nil, utils.NewAppError(http.StatusBadRequest, "you cannot deactivate your own account")
		}
		existing.IsActive = *req.IsActive
	}

	nowIsSuper := existing.Role == "superadmin"
	if wasSuper && (!nowIsSuper || !existing.IsActive) {
		count, err := s.repo.CountActiveSuperAdmins(ctx)
		if err != nil {
			return nil, err
		}
		if count <= 1 {
			return nil, utils.NewAppError(http.StatusBadRequest, "cannot deactivate or downgrade the last active superadmin")
		}
	}

	updatePassword := false
	if req.Password != nil && strings.TrimSpace(*req.Password) != "" {
		hashed, err := security.HashPassword(*req.Password)
		if err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to hash password", err)
		}
		existing.Password = hashed
		updatePassword = true
	}

	updated, err := s.repo.UpdateAdmin(ctx, *existing, updatePassword)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "an administrator with this email already exists")
		}
		return nil, err
	}
	return updated, nil
}

func (s *adminService) DeleteAdmin(ctx context.Context, actorID, targetID string) error {
	if actorID == targetID {
		return utils.NewAppError(http.StatusBadRequest, "you cannot delete your own account")
	}
	_, totalAdmins, err := s.repo.ListAdmins(ctx, domain.AdminListFilter{Page: 1, Limit: 1})
	if err != nil {
		return err
	}
	if totalAdmins <= 1 {
		return utils.NewAppError(http.StatusBadRequest, "cannot delete the last remaining administrator")
	}
	existing, err := s.repo.GetAdminByID(ctx, targetID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return utils.NewAppError(http.StatusNotFound, "administrator not found")
		}
		return err
	}
	if existing.IsActive && (existing.Role == "superadmin" || (len(existing.Permissions) == 1 && existing.Permissions[0] == domain.AdminPermAll)) {
		count, err := s.repo.CountActiveSuperAdmins(ctx)
		if err != nil {
			return err
		}
		if count <= 1 {
			return utils.NewAppError(http.StatusBadRequest, "cannot delete the last active superadmin")
		}
	}
	return s.repo.DeleteAdmin(ctx, targetID)
}
