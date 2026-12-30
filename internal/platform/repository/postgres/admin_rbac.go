package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

func (r *adminRepository) ListAdminRoles(ctx context.Context) ([]domain.AdminRole, error) {
	var roles []domain.AdminRole
	query := `
		SELECT
			r.id, r.name, r.slug, r.description, r.permissions, r.is_system,
			r.created_at, r.updated_at,
			COUNT(a.id) AS admin_count
		FROM admin_roles r
		LEFT JOIN admins a ON a.role_id = r.id
		GROUP BY r.id
		ORDER BY r.is_system DESC, r.name ASC
	`
	if err := r.db.SelectContext(ctx, &roles, query); err != nil {
		return nil, fmt.Errorf("failed to list admin roles: %w", err)
	}
	if roles == nil {
		roles = []domain.AdminRole{}
	}
	return roles, nil
}

func (r *adminRepository) GetAdminRoleByID(ctx context.Context, id string) (*domain.AdminRole, error) {
	var role domain.AdminRole
	query := `
		SELECT
			r.id, r.name, r.slug, r.description, r.permissions, r.is_system,
			r.created_at, r.updated_at,
			COUNT(a.id) AS admin_count
		FROM admin_roles r
		LEFT JOIN admins a ON a.role_id = r.id
		WHERE r.id = $1
		GROUP BY r.id
	`
	if err := r.db.GetContext(ctx, &role, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get admin role: %w", err)
	}
	return &role, nil
}

func (r *adminRepository) CreateAdminRole(ctx context.Context, role domain.AdminRole) (*domain.AdminRole, error) {
	now := time.Now().UTC()
	if strings.TrimSpace(role.ID) == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		role.ID = id.String()
	}
	role.CreatedAt = now
	role.UpdatedAt = now
	if role.Permissions == nil {
		role.Permissions = domain.StringList{}
	}

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO admin_roles (id, name, slug, description, permissions, is_system, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, role.ID, role.Name, role.Slug, role.Description, role.Permissions, role.IsSystem, role.CreatedAt, role.UpdatedAt)
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "duplicate key") || strings.Contains(lower, "unique constraint") {
			return nil, domain.ErrConflict
		}
		return nil, fmt.Errorf("failed to create admin role: %w", err)
	}
	return r.GetAdminRoleByID(ctx, role.ID)
}

func (r *adminRepository) UpdateAdminRole(ctx context.Context, role domain.AdminRole) (*domain.AdminRole, error) {
	if role.Permissions == nil {
		role.Permissions = domain.StringList{}
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE admin_roles
		SET name = $2, description = $3, permissions = $4, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, role.ID, role.Name, role.Description, role.Permissions)
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "duplicate key") || strings.Contains(lower, "unique constraint") {
			return nil, domain.ErrConflict
		}
		return nil, fmt.Errorf("failed to update admin role: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return nil, domain.ErrNotFound
	}
	return r.GetAdminRoleByID(ctx, role.ID)
}

func (r *adminRepository) DeleteAdminRole(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM admin_roles WHERE id = $1 AND is_system = FALSE`, id)
	if err != nil {
		return fmt.Errorf("failed to delete admin role: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *adminRepository) CountAdminsByRoleID(ctx context.Context, roleID string) (int, error) {
	var count int
	if err := r.db.GetContext(ctx, &count, `SELECT COUNT(*) FROM admins WHERE role_id = $1`, roleID); err != nil {
		return 0, fmt.Errorf("failed to count admins by role: %w", err)
	}
	return count, nil
}

func (r *adminRepository) ListAdmins(ctx context.Context, filter domain.AdminListFilter) ([]domain.Admin, int, error) {
	whereParts := make([]string, 0, 3)
	args := make([]any, 0, 3)
	argIdx := 1

	if search := strings.TrimSpace(filter.Search); search != "" {
		pattern := "%" + search + "%"
		whereParts = append(whereParts, fmt.Sprintf("(a.name ILIKE $%d OR a.email ILIKE $%d)", argIdx, argIdx))
		args = append(args, pattern)
		argIdx++
	}
	if roleID := strings.TrimSpace(filter.RoleID); roleID != "" {
		whereParts = append(whereParts, fmt.Sprintf("a.role_id = $%d", argIdx))
		args = append(args, roleID)
		argIdx++
	}
	if filter.IsActive != nil {
		whereParts = append(whereParts, fmt.Sprintf("a.is_active = $%d", argIdx))
		args = append(args, *filter.IsActive)
		argIdx++
	}

	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int
	if err := r.db.GetContext(ctx, &total, "SELECT COUNT(*) FROM admins a"+whereClause, args...); err != nil {
		return nil, 0, fmt.Errorf("failed to count admins: %w", err)
	}

	offset := (filter.Page - 1) * filter.Limit
	queryArgs := append(append([]any{}, args...), filter.Limit, offset)
	query := fmt.Sprintf(`
		SELECT
			a.id, a.name, a.email, a.password, a.role, a.role_id,
			COALESCE(r.name, a.role) AS role_name,
			COALESCE(r.permissions, '[]'::jsonb) AS permissions,
			a.is_active, a.last_login_at, a.created_at, a.updated_at
		FROM admins a
		LEFT JOIN admin_roles r ON r.id = a.role_id
		%s
		ORDER BY a.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, argIdx, argIdx+1)

	var items []domain.Admin
	if err := r.db.SelectContext(ctx, &items, query, queryArgs...); err != nil {
		return nil, 0, fmt.Errorf("failed to list admins: %w", err)
	}
	if items == nil {
		items = []domain.Admin{}
	}
	return items, total, nil
}

func (r *adminRepository) CreateAdmin(ctx context.Context, admin domain.Admin) (*domain.Admin, error) {
	now := time.Now().UTC()
	if strings.TrimSpace(admin.ID) == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		admin.ID = id.String()
	}
	admin.CreatedAt = now
	admin.UpdatedAt = now

	_, err := r.db.ExecContext(ctx, `
		INSERT INTO admins (id, name, email, password, role, role_id, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, admin.ID, admin.Name, admin.Email, admin.Password, admin.Role, admin.RoleID, admin.IsActive, admin.CreatedAt, admin.UpdatedAt)
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "duplicate key") || strings.Contains(lower, "unique constraint") {
			return nil, domain.ErrConflict
		}
		return nil, fmt.Errorf("failed to create admin: %w", err)
	}
	return r.GetAdminByID(ctx, admin.ID)
}

func (r *adminRepository) UpdateAdmin(ctx context.Context, admin domain.Admin, updatePassword bool) (*domain.Admin, error) {
	var err error
	if updatePassword {
		_, err = r.db.ExecContext(ctx, `
			UPDATE admins
			SET name = $2, email = $3, password = $4, role = $5, role_id = $6, is_active = $7, updated_at = CURRENT_TIMESTAMP
			WHERE id = $1
		`, admin.ID, admin.Name, admin.Email, admin.Password, admin.Role, admin.RoleID, admin.IsActive)
	} else {
		_, err = r.db.ExecContext(ctx, `
			UPDATE admins
			SET name = $2, email = $3, role = $4, role_id = $5, is_active = $6, updated_at = CURRENT_TIMESTAMP
			WHERE id = $1
		`, admin.ID, admin.Name, admin.Email, admin.Role, admin.RoleID, admin.IsActive)
	}
	if err != nil {
		lower := strings.ToLower(err.Error())
		if strings.Contains(lower, "duplicate key") || strings.Contains(lower, "unique constraint") {
			return nil, domain.ErrConflict
		}
		return nil, fmt.Errorf("failed to update admin: %w", err)
	}
	return r.GetAdminByID(ctx, admin.ID)
}

func (r *adminRepository) DeleteAdmin(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM admins WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete admin: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *adminRepository) CountActiveSuperAdmins(ctx context.Context) (int, error) {
	var count int
	query := `
		SELECT COUNT(*)
		FROM admins a
		JOIN admin_roles r ON r.id = a.role_id
		WHERE a.is_active = TRUE
		  AND (r.slug = 'superadmin' OR r.permissions @> '["*"]'::jsonb)
	`
	if err := r.db.GetContext(ctx, &count, query); err != nil {
		return 0, fmt.Errorf("failed to count active super admins: %w", err)
	}
	return count, nil
}
