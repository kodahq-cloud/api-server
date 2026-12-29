package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"

	"github.com/google/uuid"
	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

type workspaceRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewWorkspaceRepository(db *sqlx.DB) ports.WorkspaceRepository {
	return &workspaceRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func (r *workspaceRepository) CreateWorkspace(ctx context.Context, ws *domain.Workspace) error {
	if ws.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		ws.ID = id.String()
	}

	createdAt := ws.CreatedAt.UTC()
	updatedAt := ws.UpdatedAt.UTC()
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	if updatedAt.IsZero() {
		updatedAt = createdAt
	}

	query, args, err := r.builder.
		Insert("api.workspaces").
		Columns("id", "name", "current_period_start", "subscription_end_at", "status", "deleted_at", "created_at", "updated_at").
		Values(ws.ID, ws.Name, ws.CurrentPeriodStart, ws.SubscriptionEndAt, ws.Status, ws.DeletedAt, createdAt, updatedAt).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build insert workspace query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to insert workspace: %w", err)
	}

	return nil
}

func (r *workspaceRepository) GetWorkspaceByID(ctx context.Context, id string) (*domain.Workspace, error) {
	query, args, err := r.builder.
		Select("id", "name", "current_period_start", "subscription_end_at", "status", "deleted_at", "created_at", "updated_at").
		From("api.workspaces").
		Where(sq.Eq{"id": id}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select workspace query: %w", err)
	}

	var ws domain.Workspace
	if err := r.db.GetContext(ctx, &ws, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get workspace by id: %w", err)
	}

	return &ws, nil
}

func (r *workspaceRepository) UpdateWorkspace(ctx context.Context, ws *domain.Workspace) error {
	updatedAt := ws.UpdatedAt.UTC()
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	query, args, err := r.builder.
		Update("api.workspaces").
		Set("name", ws.Name).
		Set("current_period_start", ws.CurrentPeriodStart).
		Set("subscription_end_at", ws.SubscriptionEndAt).
		Set("status", ws.Status).
		Set("deleted_at", ws.DeletedAt).
		Set("updated_at", updatedAt).
		Where(sq.Eq{"id": ws.ID}).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build update workspace query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to update workspace: %w", err)
	}

	return nil
}

func (r *workspaceRepository) HardDeleteExpiredWorkspaces(ctx context.Context, cutoff time.Time) (int64, error) {
	query := `
		DELETE FROM api.workspaces
		WHERE status = 'deleted' AND deleted_at IS NOT NULL AND deleted_at < $1
	`
	res, err := r.db.ExecContext(ctx, query, cutoff.UTC())
	if err != nil {
		return 0, fmt.Errorf("failed to hard delete expired workspaces: %w", err)
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("failed to get rows affected: %w", err)
	}
	return rowsAffected, nil
}

func (r *workspaceRepository) CountUserActiveWorkspaces(ctx context.Context, userID string) (int, error) {
	query := `
		SELECT COUNT(*)
		FROM api.workspaces w
		JOIN api.workspace_users wu ON w.id = wu.workspace_id
		WHERE wu.user_id = $1
		  AND w.status != 'deleted'
		  AND w.deleted_at IS NULL
		  AND wu.status = 'active'
	`
	var count int
	if err := r.db.GetContext(ctx, &count, query, userID); err != nil {
		return 0, fmt.Errorf("failed to count user active workspaces: %w", err)
	}
	return count, nil
}

func (r *workspaceRepository) ListTrashedWorkspaces(ctx context.Context, userID string, cutoff time.Time) ([]*domain.WorkspaceWithUser, error) {
	query := `
		SELECT
			w.id, w.name, w.current_period_start, w.subscription_end_at, w.status, w.deleted_at, w.created_at, w.updated_at,
			wu.role, wu.dek_encrypted, wu.status AS member_status
		FROM api.workspaces w
		JOIN api.workspace_users wu ON w.id = wu.workspace_id
		WHERE wu.user_id = $1
		  AND wu.role = 'owner'
		  AND wu.status = 'active'
		  AND w.status = 'deleted'
		  AND w.deleted_at IS NOT NULL
		  AND w.deleted_at >= $2
		ORDER BY w.deleted_at DESC
	`
	var list []*domain.WorkspaceWithUser
	if err := r.db.SelectContext(ctx, &list, query, userID, cutoff.UTC()); err != nil {
		return nil, fmt.Errorf("failed to list trashed workspaces: %w", err)
	}
	return list, nil
}

func (r *workspaceRepository) CreateWorkspaceUser(ctx context.Context, member *domain.WorkspaceUser) error {
	if member.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		member.ID = id.String()
	}

	createdAt := member.CreatedAt.UTC()
	updatedAt := member.UpdatedAt.UTC()
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	if updatedAt.IsZero() {
		updatedAt = createdAt
	}

	query, args, err := r.builder.
		Insert("api.workspace_users").
		Columns("id", "workspace_id", "user_id", "role", "invite_key", "dek_encrypted", "status", "created_at", "updated_at").
		Values(member.ID, member.WorkspaceID, member.UserID, member.Role, member.InviteKey, member.DEKEncrypted, member.Status, createdAt, updatedAt).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build insert workspace user query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to insert workspace user: %w", err)
	}

	return nil
}

func (r *workspaceRepository) UpdateWorkspaceUser(ctx context.Context, member *domain.WorkspaceUser) error {
	updatedAt := member.UpdatedAt.UTC()
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	query, args, err := r.builder.
		Update("api.workspace_users").
		Set("role", member.Role).
		Set("status", member.Status).
		Set("updated_at", updatedAt).
		Where(sq.Eq{"workspace_id": member.WorkspaceID, "user_id": member.UserID}).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build update workspace user query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to update workspace user: %w", err)
	}

	return nil
}

func (r *workspaceRepository) GetWorkspaceUser(ctx context.Context, workspaceID, userID string) (*domain.WorkspaceUser, error) {
	query, args, err := r.builder.
		Select("id", "workspace_id", "user_id", "role", "invite_key", "dek_encrypted", "status", "created_at", "updated_at").
		From("api.workspace_users").
		Where(sq.Eq{"workspace_id": workspaceID, "user_id": userID}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select workspace user query: %w", err)
	}

	var member domain.WorkspaceUser
	if err := r.db.GetContext(ctx, &member, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get workspace user: %w", err)
	}

	return &member, nil
}

func (r *workspaceRepository) ListUserWorkspaces(ctx context.Context, userID string, lastSync *time.Time) ([]*domain.WorkspaceWithUser, error) {
	var query string
	var args []any

	if lastSync != nil && !lastSync.IsZero() {
		query = `
			SELECT 
				w.id, w.name, w.current_period_start, w.subscription_end_at, w.status, w.deleted_at, w.created_at, w.updated_at,
				wu.role, wu.dek_encrypted, wu.status AS member_status
			FROM api.workspaces w
			JOIN api.workspace_users wu ON w.id = wu.workspace_id
			WHERE wu.user_id = $1 
			  AND ((w.status = 'active' AND wu.status = 'active') OR (w.status = 'inactive' AND wu.role = 'owner'))
			  AND (w.updated_at > $2 OR wu.updated_at > $2)
			ORDER BY w.created_at ASC
		`
		args = []any{userID, (*lastSync).UTC()}
	} else {
		query = `
			SELECT 
				w.id, w.name, w.current_period_start, w.subscription_end_at, w.status, w.deleted_at, w.created_at, w.updated_at,
				wu.role, wu.dek_encrypted, wu.status AS member_status
			FROM api.workspaces w
			JOIN api.workspace_users wu ON w.id = wu.workspace_id
			WHERE wu.user_id = $1 
			  AND ((w.status = 'active' AND wu.status = 'active') OR (w.status = 'inactive' AND wu.role = 'owner'))
			ORDER BY w.created_at ASC
		`
		args = []any{userID}
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query user workspaces: %w", err)
	}
	defer rows.Close()

	var result []*domain.WorkspaceWithUser
	for rows.Next() {
		var item domain.WorkspaceWithUser
		if err := rows.Scan(
			&item.ID,
			&item.Name,
			&item.CurrentPeriodStart,
			&item.SubscriptionEndAt,
			&item.Status,
			&item.DeletedAt,
			&item.CreatedAt,
			&item.UpdatedAt,
			&item.Role,
			&item.DEKEncrypted,
			&item.MemberStatus,
		); err != nil {
			return nil, fmt.Errorf("failed to scan workspace item: %w", err)
		}
		result = append(result, &item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row error: %w", err)
	}

	return result, nil
}

func (r *workspaceRepository) GetWorkspaceTeams(ctx context.Context, workspaceID string) ([]*domain.TeamMember, error) {
	query := `
		SELECT 
			wu.id,
			wu.user_id,
			u.name,
			u.email,
			wu.role,
			wu.status,
			wu.updated_at
		FROM api.workspaces w
		JOIN api.workspace_users wu ON w.id = wu.workspace_id AND wu.status != 'deleted'
		JOIN users u ON u.id = wu.user_id
		WHERE w.id = $1 AND w.status != 'deleted'
		ORDER BY 
			CASE wu.role 
				WHEN 'owner' THEN 1 
				WHEN 'admin' THEN 2 
				ELSE 3 
			END, 
			u.name ASC
	`

	rows, err := r.db.QueryContext(ctx, query, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to query workspace teams: %w", err)
	}
	defer rows.Close()

	var members []*domain.TeamMember
	now := time.Now().UTC()
	for rows.Next() {
		var m domain.TeamMember
		var updatedAt time.Time
		if err := rows.Scan(
			&m.ID,
			&m.UserID,
			&m.Name,
			&m.Email,
			&m.Role,
			&m.Status,
			&updatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan workspace team member: %w", err)
		}

		if m.Status == domain.WorkspaceStatusPending {
			expiresAt := updatedAt.Add(domain.InvitationExpiryDuration)
			m.ExpiresAtUnix = expiresAt.Unix()
			m.IsExpired = now.After(expiresAt)
		}

		members = append(members, &m)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row error: %w", err)
	}

	// Fetch projects access for members in this workspace
	projectQuery := `
		SELECT 
			pu.user_id,
			p.name
		FROM api.project_users pu
		JOIN api.projects p ON p.id = pu.project_id
		WHERE p.workspace_id = $1 AND p.status != 'deleted'
		ORDER BY p.name ASC
	`
	projRows, err := r.db.QueryContext(ctx, projectQuery, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to query project access for workspace teams: %w", err)
	}
	defer projRows.Close()

	userProjects := make(map[string][]string)
	for projRows.Next() {
		var uID, pName string
		if err := projRows.Scan(&uID, &pName); err != nil {
			return nil, fmt.Errorf("failed to scan user project row: %w", err)
		}
		userProjects[uID] = append(userProjects[uID], pName)
	}
	if err := projRows.Err(); err != nil {
		return nil, fmt.Errorf("proj row error: %w", err)
	}

	for _, m := range members {
		if m.Role == domain.WorkspaceRoleOwner {
			m.Projects = []string{"*"}
		} else {
			if projs, exists := userProjects[m.UserID]; exists {
				m.Projects = projs
			} else {
				m.Projects = []string{}
			}
		}
	}

	return members, nil
}

func (r *workspaceRepository) GetActiveWorkspaceUserCount(ctx context.Context, workspaceID string) (int, error) {
	query, args, err := r.builder.
		Select("COUNT(*)").
		From("api.workspace_users").
		Where(sq.Eq{"workspace_id": workspaceID, "status": "active"}).
		ToSql()

	if err != nil {
		return 0, fmt.Errorf("failed to build count workspace users query: %w", err)
	}

	var count int
	if err := r.db.GetContext(ctx, &count, query, args...); err != nil {
		return 0, fmt.Errorf("failed to get active workspace user count: %w", err)
	}

	return count, nil
}

func (r *workspaceRepository) DeleteWorkspaceUser(ctx context.Context, id string) error {
	query, args, err := r.builder.
		Delete("api.workspace_users").
		Where(sq.Eq{"id": id}).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build delete workspace user query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to delete workspace user: %w", err)
	}

	return nil
}

func (r *workspaceRepository) GetWorkspaceUserByID(ctx context.Context, id string) (*domain.WorkspaceUser, error) {
	query, args, err := r.builder.
		Select("id", "workspace_id", "user_id", "role", "invite_key", "dek_encrypted", "status", "created_at", "updated_at").
		From("api.workspace_users").
		Where(sq.Eq{"id": id}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select workspace user by id query: %w", err)
	}

	var member domain.WorkspaceUser
	if err := r.db.GetContext(ctx, &member, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get workspace user by id: %w", err)
	}

	return &member, nil
}

func (r *workspaceRepository) GetPendingInvitations(ctx context.Context, userID string) ([]*domain.WorkspaceInvitation, error) {
	query := `
		SELECT 
			wu.id,
			wu.workspace_id,
			w.name AS workspace_name,
			COALESCE(owner_user.name, 'Admin') AS inviter_name,
			wu.role,
			wu.dek_encrypted,
			COALESCE(wu.invite_key, '') AS invite_key,
			wu.created_at,
			wu.updated_at
		FROM api.workspace_users wu
		JOIN api.workspaces w ON wu.workspace_id = w.id
		LEFT JOIN api.workspace_users owner_wu ON w.id = owner_wu.workspace_id AND owner_wu.role = 'owner'
		LEFT JOIN users owner_user ON owner_wu.user_id = owner_user.id
		WHERE wu.user_id = $1 AND wu.status = 'pending' AND w.status != 'deleted'
		ORDER BY wu.created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query pending invitations: %w", err)
	}
	defer rows.Close()

	var invitations []*domain.WorkspaceInvitation
	now := time.Now().UTC()
	for rows.Next() {
		var inv domain.WorkspaceInvitation
		var updatedAt time.Time
		if err := rows.Scan(
			&inv.ID,
			&inv.WorkspaceID,
			&inv.WorkspaceName,
			&inv.InviterName,
			&inv.Role,
			&inv.DEKEncrypted,
			&inv.InviteKey,
			&inv.CreatedAt,
			&updatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan invitation: %w", err)
		}

		expiresAt := updatedAt.Add(domain.InvitationExpiryDuration)
		inv.ExpiresAtUnix = expiresAt.Unix()
		inv.IsExpired = now.After(expiresAt)

		invitations = append(invitations, &inv)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("invitation rows error: %w", err)
	}

	return invitations, nil
}

func (r *workspaceRepository) GetUserResourceAccess(ctx context.Context, workspaceID, targetUserID, resourceType string) ([]*domain.ResourceAccessItem, error) {
	b := r.builder.
		Select("resource_type", "resource_id", "has_access", "role").
		From("api.workspace_resource_access").
		Where(sq.Eq{"workspace_id": workspaceID, "user_id": targetUserID})
	if resourceType != "" {
		b = b.Where(sq.Eq{"resource_type": resourceType})
	}
	query, args, err := b.ToSql()
	if err != nil {
		return nil, fmt.Errorf("failed to build select resource access query: %w", err)
	}

	var items []*domain.ResourceAccessItem
	if err := r.db.SelectContext(ctx, &items, query, args...); err != nil {
		return nil, fmt.Errorf("failed to query resource access: %w", err)
	}
	if items == nil {
		items = []*domain.ResourceAccessItem{}
	}
	return items, nil
}

func (r *workspaceRepository) SetUserResourceAccess(ctx context.Context, workspaceID, targetUserID string, items []*domain.ResourceAccessItem) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	for _, it := range items {
		if it == nil || it.ResourceType == "" || it.ResourceID == "" {
			continue
		}
		role := it.Role
		if role == "" {
			role = "member"
		}
		id, idErr := uuid.NewV7()
		if idErr != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO api.workspace_resource_access (id, workspace_id, user_id, resource_type, resource_id, has_access, role, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
			ON CONFLICT (workspace_id, user_id, resource_type, resource_id)
			DO UPDATE SET has_access = EXCLUDED.has_access, role = EXCLUDED.role, updated_at = EXCLUDED.updated_at
		`, id.String(), workspaceID, targetUserID, it.ResourceType, it.ResourceID, it.HasAccess, role, now)
		if err != nil {
			return fmt.Errorf("failed to upsert resource access: %w", err)
		}
	}

	return tx.Commit()
}
