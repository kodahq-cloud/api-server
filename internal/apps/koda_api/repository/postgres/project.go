package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"

	"github.com/google/uuid"
	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

type projectRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewProjectRepository(db *sqlx.DB) ports.ProjectRepository {
	return &projectRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func (r *projectRepository) CreateProject(ctx context.Context, project *domain.Project) error {
	if project.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		project.ID = id.String()
	}

	query, args, err := r.builder.
		Insert("api.projects").
		Columns("id", "workspace_id", "name", "description", "status", "created_at", "updated_at").
		Values(project.ID, project.WorkspaceID, project.Name, project.Description, project.Status, project.CreatedAt, project.UpdatedAt).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build insert project query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to insert project: %w", err)
	}

	return nil
}

func (r *projectRepository) GetProjectByID(ctx context.Context, id string) (*domain.Project, error) {
	query, args, err := r.builder.
		Select("id", "workspace_id", "name", "COALESCE(description, '') as description", "status", "created_at", "updated_at").
		From("api.projects").
		Where(sq.Eq{"id": id}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select project query: %w", err)
	}

	var p domain.Project
	if err := r.db.GetContext(ctx, &p, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get project by id: %w", err)
	}

	return &p, nil
}

func (r *projectRepository) UpdateProject(ctx context.Context, project *domain.Project) error {
	query, args, err := r.builder.
		Update("api.projects").
		Set("name", project.Name).
		Set("description", project.Description).
		Set("status", project.Status).
		Set("updated_at", project.UpdatedAt).
		Where(sq.Eq{"id": project.ID}).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build update project query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to update project: %w", err)
	}

	return nil
}

func (r *projectRepository) DeleteProject(ctx context.Context, id string) error {
	query, args, err := r.builder.
		Update("api.projects").
		Set("status", "deleted").
		Set("updated_at", time.Now().UTC()).
		Where(sq.Eq{"id": id}).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build delete project query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to delete project: %w", err)
	}

	return nil
}

func (r *projectRepository) CreateProjectUser(ctx context.Context, pu *domain.ProjectUser) error {
	if pu.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		pu.ID = id.String()
	}

	query, args, err := r.builder.
		Insert("api.project_users").
		Columns("id", "project_id", "user_id", "role", "created_at", "updated_at").
		Values(pu.ID, pu.ProjectID, pu.UserID, pu.Role, pu.CreatedAt, pu.UpdatedAt).
		ToSql()

	if err != nil {
		return fmt.Errorf("failed to build insert project user query: %w", err)
	}

	_, err = r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to insert project user: %w", err)
	}

	return nil
}

func (r *projectRepository) GetProjectUser(ctx context.Context, projectID, userID string) (*domain.ProjectUser, error) {
	query, args, err := r.builder.
		Select("id", "project_id", "user_id", "role", "created_at", "updated_at").
		From("api.project_users").
		Where(sq.Eq{"project_id": projectID, "user_id": userID}).
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build select project user query: %w", err)
	}

	var pu domain.ProjectUser
	if err := r.db.GetContext(ctx, &pu, query, args...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get project user: %w", err)
	}

	return &pu, nil
}

func (r *projectRepository) ListProjectsForUserInWorkspace(ctx context.Context, workspaceID, userID string, isWorkspaceOwnerOrAdmin bool, lastSync *time.Time) ([]*domain.ProjectWithRole, error) {
	var query string
	var args []any

	if lastSync != nil && !lastSync.IsZero() {
		if isWorkspaceOwnerOrAdmin {
			query = `
				SELECT 
					p.id, p.workspace_id, p.name, COALESCE(p.description, '') as description,
					COALESCE(pu.role, 'owner') as role,
					p.status, p.created_at, p.updated_at
				FROM api.projects p
				LEFT JOIN api.project_users pu ON p.id = pu.project_id AND pu.user_id = $2
				WHERE p.workspace_id = $1 AND p.updated_at > $3
				ORDER BY p.created_at ASC
			`
		} else {
			query = `
				SELECT 
					p.id, p.workspace_id, p.name, COALESCE(p.description, '') as description,
					pu.role,
					p.status, p.created_at, p.updated_at
				FROM api.projects p
				JOIN api.project_users pu ON p.id = pu.project_id AND pu.user_id = $2
				WHERE p.workspace_id = $1 AND p.updated_at > $3
				ORDER BY p.created_at ASC
			`
		}
		args = []any{workspaceID, userID, *lastSync}
	} else {
		if isWorkspaceOwnerOrAdmin {
			query = `
				SELECT 
					p.id, p.workspace_id, p.name, COALESCE(p.description, '') as description,
					COALESCE(pu.role, 'owner') as role,
					p.status, p.created_at, p.updated_at
				FROM api.projects p
				LEFT JOIN api.project_users pu ON p.id = pu.project_id AND pu.user_id = $2
				WHERE p.workspace_id = $1 AND p.status != 'deleted'
				ORDER BY p.created_at ASC
			`
		} else {
			query = `
				SELECT 
					p.id, p.workspace_id, p.name, COALESCE(p.description, '') as description,
					pu.role,
					p.status, p.created_at, p.updated_at
				FROM api.projects p
				JOIN api.project_users pu ON p.id = pu.project_id AND pu.user_id = $2
				WHERE p.workspace_id = $1 AND p.status != 'deleted'
				ORDER BY p.created_at ASC
			`
		}
		args = []any{workspaceID, userID}
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query projects: %w", err)
	}
	defer rows.Close()

	var result []*domain.ProjectWithRole
	for rows.Next() {
		var item domain.ProjectWithRole
		if err := rows.Scan(
			&item.ID,
			&item.WorkspaceID,
			&item.Name,
			&item.Description,
			&item.Role,
			&item.Status,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan project row: %w", err)
		}
		result = append(result, &item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row error: %w", err)
	}

	return result, nil
}

func (r *projectRepository) ListWorkspaceProjects(ctx context.Context, workspaceID string) ([]*domain.Project, error) {
	query := `
		SELECT id, workspace_id, name, COALESCE(description, '') as description, status, created_at, updated_at
		FROM api.projects
		WHERE workspace_id = $1 AND status != 'deleted'
		ORDER BY created_at ASC
	`

	rows, err := r.db.QueryContext(ctx, query, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("failed to query workspace projects: %w", err)
	}
	defer rows.Close()

	var projects []*domain.Project
	for rows.Next() {
		var p domain.Project
		if err := rows.Scan(
			&p.ID,
			&p.WorkspaceID,
			&p.Name,
			&p.Description,
			&p.Status,
			&p.CreatedAt,
			&p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan project row: %w", err)
		}
		projects = append(projects, &p)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row error: %w", err)
	}

	return projects, nil
}

func (r *projectRepository) ListUserProjectUsersInWorkspace(ctx context.Context, workspaceID, userID string) ([]*domain.ProjectUser, error) {
	query := `
		SELECT pu.id, pu.project_id, pu.user_id, pu.role, pu.created_at, pu.updated_at
		FROM api.project_users pu
		JOIN api.projects p ON p.id = pu.project_id
		WHERE p.workspace_id = $1 AND pu.user_id = $2 AND p.status != 'deleted'
	`

	rows, err := r.db.QueryContext(ctx, query, workspaceID, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query user project access: %w", err)
	}
	defer rows.Close()

	var list []*domain.ProjectUser
	for rows.Next() {
		var pu domain.ProjectUser
		if err := rows.Scan(
			&pu.ID,
			&pu.ProjectID,
			&pu.UserID,
			&pu.Role,
			&pu.CreatedAt,
			&pu.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan project user: %w", err)
		}
		list = append(list, &pu)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row error: %w", err)
	}

	return list, nil
}

func (r *projectRepository) UpsertProjectUser(ctx context.Context, pu *domain.ProjectUser) error {
	if pu.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		pu.ID = id.String()
	}

	query := `
		INSERT INTO api.project_users (id, project_id, user_id, role, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (project_id, user_id)
		DO UPDATE SET role = EXCLUDED.role, updated_at = EXCLUDED.updated_at
	`

	now := time.Now().UTC()
	if pu.CreatedAt.IsZero() {
		pu.CreatedAt = now
	}
	pu.UpdatedAt = now

	_, err := r.db.ExecContext(ctx, query, pu.ID, pu.ProjectID, pu.UserID, pu.Role, pu.CreatedAt, pu.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to upsert project user: %w", err)
	}

	return nil
}

func (r *projectRepository) ListProjectUsers(ctx context.Context, projectID string) ([]*domain.ProjectUser, error) {
	query, args, err := r.builder.
		Select("id", "project_id", "user_id", "role", "created_at", "updated_at").
		From("api.project_users").
		Where(sq.Eq{"project_id": projectID}).
		OrderBy("created_at ASC").
		ToSql()

	if err != nil {
		return nil, fmt.Errorf("failed to build list project users query: %w", err)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query project users: %w", err)
	}
	defer rows.Close()

	var list []*domain.ProjectUser
	for rows.Next() {
		var pu domain.ProjectUser
		if err := rows.Scan(&pu.ID, &pu.ProjectID, &pu.UserID, &pu.Role, &pu.CreatedAt, &pu.UpdatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan project user: %w", err)
		}
		list = append(list, &pu)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row error: %w", err)
	}

	return list, nil
}

func (r *projectRepository) DeleteProjectUser(ctx context.Context, projectID, userID string) error {
	query := `DELETE FROM api.project_users WHERE project_id = $1 AND user_id = $2`
	_, err := r.db.ExecContext(ctx, query, projectID, userID)
	if err != nil {
		return fmt.Errorf("failed to delete project user: %w", err)
	}
	return nil
}

func (r *projectRepository) GetEnvironmentsByProject(ctx context.Context, projectID string) ([]*domain.Environment, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, project_id, name, color, created_at, updated_at
		FROM api.environments
		WHERE project_id = $1
		ORDER BY created_at ASC
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to query environments: %w", err)
	}
	defer rows.Close()

	var envs []*domain.Environment
	envMap := make(map[string]*domain.Environment)

	for rows.Next() {
		var env domain.Environment
		if err := rows.Scan(&env.ID, &env.ProjectID, &env.Name, &env.Color, &env.CreatedAt, &env.UpdatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan environment: %w", err)
		}
		env.Values = []*domain.EnvironmentValue{}
		envs = append(envs, &env)
		envMap[env.ID] = &env
	}

	if len(envs) == 0 {
		return envs, nil
	}

	// Fetch all environment values for these environments
	valRows, err := r.db.QueryContext(ctx, `
		SELECT ev.id, ev.env_id, ev.name, ev.value, ev.created_at, ev.updated_at
		FROM api.environment_values ev
		INNER JOIN api.environments e ON ev.env_id = e.id
		WHERE e.project_id = $1
		ORDER BY ev.created_at ASC
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to query environment values: %w", err)
	}
	defer valRows.Close()

	for valRows.Next() {
		var val domain.EnvironmentValue
		if err := valRows.Scan(&val.ID, &val.EnvID, &val.Name, &val.Value, &val.CreatedAt, &val.UpdatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan environment value: %w", err)
		}
		if parent, ok := envMap[val.EnvID]; ok {
			parent.Values = append(parent.Values, &val)
		}
	}

	return envs, nil
}

func (r *projectRepository) GetEnvironmentByID(ctx context.Context, id string) (*domain.Environment, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, project_id, name, color, created_at, updated_at
		FROM api.environments
		WHERE id = $1
	`, id)

	var env domain.Environment
	if err := row.Scan(&env.ID, &env.ProjectID, &env.Name, &env.Color, &env.CreatedAt, &env.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("environment not found")
		}
		return nil, fmt.Errorf("failed to get environment: %w", err)
	}

	valRows, err := r.db.QueryContext(ctx, `
		SELECT id, env_id, name, value, created_at, updated_at
		FROM api.environment_values
		WHERE env_id = $1
		ORDER BY created_at ASC
	`, id)
	if err != nil {
		return nil, fmt.Errorf("failed to query environment values: %w", err)
	}
	defer valRows.Close()

	env.Values = []*domain.EnvironmentValue{}
	for valRows.Next() {
		var val domain.EnvironmentValue
		if err := valRows.Scan(&val.ID, &val.EnvID, &val.Name, &val.Value, &val.CreatedAt, &val.UpdatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan environment value: %w", err)
		}
		env.Values = append(env.Values, &val)
	}

	return &env, nil
}

func (r *projectRepository) UpsertEnvironment(ctx context.Context, env *domain.Environment) error {
	if env.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		env.ID = id.String()
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	res, err := tx.ExecContext(ctx, `
		INSERT INTO api.environments (id, project_id, name, color, created_at, updated_at)
		VALUES ($1, $2, $3, $4, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			color = EXCLUDED.color,
			updated_at = CURRENT_TIMESTAMP
		WHERE environments.project_id = EXCLUDED.project_id
	`, env.ID, env.ProjectID, env.Name, env.Color)
	if err != nil {
		return fmt.Errorf("failed to upsert environment: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return fmt.Errorf("environment does not belong to project")
	}

	// Delete existing values for this environment and re-insert
	_, err = tx.ExecContext(ctx, `
		DELETE FROM api.environment_values
		WHERE env_id = $1
		  AND EXISTS (SELECT 1 FROM api.environments WHERE id = $1 AND project_id = $2)
	`, env.ID, env.ProjectID)
	if err != nil {
		return fmt.Errorf("failed to clean environment values: %w", err)
	}

	for _, val := range env.Values {
		if val.ID == "" {
			valID, err := uuid.NewV7()
			if err != nil {
				valID = uuid.Must(uuid.NewRandom())
			}
			val.ID = valID.String()
		}
		val.EnvID = env.ID

		_, err = tx.ExecContext(ctx, `
			INSERT INTO api.environment_values (id, env_id, name, value, created_at, updated_at)
			VALUES ($1, $2, $3, $4, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		`, val.ID, val.EnvID, val.Name, val.Value)
		if err != nil {
			return fmt.Errorf("failed to insert environment value: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (r *projectRepository) DeleteEnvironment(ctx context.Context, projectID, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM api.environments WHERE id = $1 AND project_id = $2`, id, projectID)
	if err != nil {
		return fmt.Errorf("failed to delete environment: %w", err)
	}
	return nil
}

func (r *projectRepository) SyncEnvironments(ctx context.Context, projectID string, envs []*domain.Environment) error {
	if len(envs) == 0 {
		return nil
	}

	// Deduplicate by ID (last wins) to avoid PostgreSQL "ON CONFLICT DO UPDATE command cannot affect row a second time".
	dedup := make(map[string]*domain.Environment, len(envs))
	order := make([]string, 0, len(envs))
	for _, env := range envs {
		if env.ID == "" {
			id, err := uuid.NewV7()
			if err != nil {
				id = uuid.Must(uuid.NewRandom())
			}
			env.ID = id.String()
		}
		env.ProjectID = projectID
		if _, exists := dedup[env.ID]; !exists {
			order = append(order, env.ID)
		}
		dedup[env.ID] = env
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	envInsert := r.builder.
		Insert("api.environments").
		Columns("id", "project_id", "name", "color", "created_at", "updated_at")
	envIDs := make([]string, 0, len(order))
	var allValues []*domain.EnvironmentValue

	for _, id := range order {
		env := dedup[id]
		envIDs = append(envIDs, env.ID)
		envInsert = envInsert.Values(
			env.ID, env.ProjectID, env.Name, env.Color,
			sq.Expr("CURRENT_TIMESTAMP"), sq.Expr("CURRENT_TIMESTAMP"),
		)
		for _, val := range env.Values {
			if val.ID == "" {
				valID, err := uuid.NewV7()
				if err != nil {
					valID = uuid.Must(uuid.NewRandom())
				}
				val.ID = valID.String()
			}
			val.EnvID = env.ID
			allValues = append(allValues, val)
		}
	}

	envQuery, envArgs, err := envInsert.Suffix(`
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			color = EXCLUDED.color,
			updated_at = CURRENT_TIMESTAMP
		WHERE environments.project_id = EXCLUDED.project_id
	`).ToSql()
	if err != nil {
		return fmt.Errorf("failed to build batch upsert environments query: %w", err)
	}
	if _, err := tx.ExecContext(ctx, envQuery, envArgs...); err != nil {
		return fmt.Errorf("failed to batch upsert environments in sync: %w", err)
	}

	ownedQuery, ownedArgs, err := r.builder.
		Select("id").
		From("api.environments").
		Where(sq.And{sq.Eq{"project_id": projectID}, sq.Eq{"id": envIDs}}).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build owned environments query for sync: %w", err)
	}
	ownedRows, err := tx.QueryContext(ctx, ownedQuery, ownedArgs...)
	if err != nil {
		return fmt.Errorf("failed to query owned environments for sync: %w", err)
	}
	ownedEnvSet := make(map[string]bool, len(envIDs))
	ownedEnvIDs := make([]string, 0, len(envIDs))
	for ownedRows.Next() {
		var ownedID string
		if scanErr := ownedRows.Scan(&ownedID); scanErr == nil {
			ownedEnvSet[ownedID] = true
			ownedEnvIDs = append(ownedEnvIDs, ownedID)
		}
	}
	ownedRows.Close()
	if err := ownedRows.Err(); err != nil {
		return fmt.Errorf("failed to iterate owned environments for sync: %w", err)
	}

	if len(ownedEnvIDs) > 0 {
		delQuery, delArgs, err := r.builder.Delete("api.environment_values").Where(sq.Eq{"env_id": ownedEnvIDs}).ToSql()
		if err != nil {
			return fmt.Errorf("failed to build clear values query for sync: %w", err)
		}
		if _, err := tx.ExecContext(ctx, delQuery, delArgs...); err != nil {
			return fmt.Errorf("failed to clear values for sync: %w", err)
		}
	}

	filteredValues := make([]*domain.EnvironmentValue, 0, len(allValues))
	for _, val := range allValues {
		if ownedEnvSet[val.EnvID] {
			filteredValues = append(filteredValues, val)
		}
	}
	allValues = filteredValues

	const maxValuesPerInsert = 1000
	for start := 0; start < len(allValues); start += maxValuesPerInsert {
		end := min(start+maxValuesPerInsert, len(allValues))
		valInsert := r.builder.
			Insert("api.environment_values").
			Columns("id", "env_id", "name", "value", "created_at", "updated_at")
		for _, val := range allValues[start:end] {
			valInsert = valInsert.Values(
				val.ID, val.EnvID, val.Name, val.Value,
				sq.Expr("CURRENT_TIMESTAMP"), sq.Expr("CURRENT_TIMESTAMP"),
			)
		}
		valQuery, valArgs, err := valInsert.ToSql()
		if err != nil {
			return fmt.Errorf("failed to build batch insert environment values query: %w", err)
		}
		if _, err := tx.ExecContext(ctx, valQuery, valArgs...); err != nil {
			return fmt.Errorf("failed to batch insert values in sync: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit sync transaction: %w", err)
	}

	return nil
}

func (r *projectRepository) GetFoldersByProject(ctx context.Context, projectID string) ([]*domain.Folder, error) {
	query := `
		SELECT id, parent_id, project_id, name, sort, created_at, updated_at
		FROM api.folders
		WHERE project_id = $1
		ORDER BY sort ASC, created_at ASC
	`
	rows, err := r.db.QueryContext(ctx, query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to query folders: %w", err)
	}
	defer rows.Close()

	var folders []*domain.Folder
	for rows.Next() {
		var item domain.Folder
		var parentID sql.NullString
		if err := rows.Scan(
			&item.ID,
			&parentID,
			&item.ProjectID,
			&item.Name,
			&item.Sort,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan folder: %w", err)
		}
		if parentID.Valid {
			pID := parentID.String
			item.ParentID = &pID
		}
		folders = append(folders, &item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row error: %w", err)
	}

	return folders, nil
}

func (r *projectRepository) GetFolderByID(ctx context.Context, id string) (*domain.Folder, error) {
	query := `
		SELECT id, parent_id, project_id, name, sort, created_at, updated_at
		FROM api.folders
		WHERE id = $1
	`
	row := r.db.QueryRowContext(ctx, query, id)

	var item domain.Folder
	var parentID sql.NullString
	if err := row.Scan(
		&item.ID,
		&parentID,
		&item.ProjectID,
		&item.Name,
		&item.Sort,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get folder by id: %w", err)
	}

	if parentID.Valid {
		pID := parentID.String
		item.ParentID = &pID
	}

	return &item, nil
}

func (r *projectRepository) UpsertFolder(ctx context.Context, folder *domain.Folder) error {
	if folder.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		folder.ID = id.String()
	}

	var parentID any = nil
	if folder.ParentID != nil && *folder.ParentID != "" {
		pID := strings.TrimPrefix(*folder.ParentID, "folder-")
		if _, err := uuid.Parse(pID); err == nil {
			var exists bool
			_ = r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM api.folders WHERE id = $1 AND project_id = $2)`, pID, folder.ProjectID).Scan(&exists)
			if exists {
				parentID = pID
			}
		}
	}

	query := `
		INSERT INTO api.folders (id, parent_id, project_id, name, sort, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT (id) DO UPDATE SET
			parent_id = EXCLUDED.parent_id,
			name = EXCLUDED.name,
			sort = EXCLUDED.sort,
			updated_at = CURRENT_TIMESTAMP
		WHERE folders.project_id = EXCLUDED.project_id
	`
	res, err := r.db.ExecContext(ctx, query, folder.ID, parentID, folder.ProjectID, folder.Name, folder.Sort)
	if err != nil {
		return fmt.Errorf("failed to upsert folder: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return fmt.Errorf("folder does not belong to project")
	}

	return nil
}

func (r *projectRepository) DeleteFolder(ctx context.Context, projectID, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM api.folders WHERE id = $1 AND project_id = $2`, id, projectID)
	if err != nil {
		return fmt.Errorf("failed to delete folder: %w", err)
	}
	return nil
}

func (r *projectRepository) SyncFolders(ctx context.Context, projectID string, folders []*domain.Folder) error {
	if len(folders) == 0 {
		return nil
	}

	dedup := make(map[string]*domain.Folder, len(folders))
	order := make([]string, 0, len(folders))
	for _, folder := range folders {
		if folder.ID == "" {
			id, err := uuid.NewV7()
			if err != nil {
				id = uuid.Must(uuid.NewRandom())
			}
			folder.ID = id.String()
		}
		folder.ProjectID = projectID
		if _, exists := dedup[folder.ID]; !exists {
			order = append(order, folder.ID)
		}
		dedup[folder.ID] = folder
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	const maxFoldersPerInsert = 500
	for start := 0; start < len(order); start += maxFoldersPerInsert {
		end := min(start+maxFoldersPerInsert, len(order))
		insert := r.builder.
			Insert("api.folders").
			Columns("id", "parent_id", "project_id", "name", "sort", "created_at", "updated_at")
		for _, id := range order[start:end] {
			folder := dedup[id]
			var parentID any = nil
			if folder.ParentID != nil && *folder.ParentID != "" {
				pID := strings.TrimPrefix(*folder.ParentID, "folder-")
				if _, err := uuid.Parse(pID); err == nil {
					parentID = pID
				}
			}
			insert = insert.Values(
				folder.ID, parentID, folder.ProjectID, folder.Name, folder.Sort,
				sq.Expr("CURRENT_TIMESTAMP"), sq.Expr("CURRENT_TIMESTAMP"),
			)
		}
		query, args, err := insert.Suffix(`
			ON CONFLICT (id) DO UPDATE SET
				parent_id = EXCLUDED.parent_id,
				name = EXCLUDED.name,
				sort = EXCLUDED.sort,
				updated_at = CURRENT_TIMESTAMP
			WHERE folders.project_id = EXCLUDED.project_id
		`).ToSql()
		if err != nil {
			return fmt.Errorf("failed to build batch upsert folders query: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("failed to batch upsert folders in sync: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit folder sync transaction: %w", err)
	}

	return nil
}

func (r *projectRepository) GetRequestsByProject(ctx context.Context, projectID string) ([]*domain.Request, error) {
	query := `
		SELECT id, folder_id, project_id, name, type, config, sort, created_at, updated_at
		FROM api.requests
		WHERE project_id = $1
		ORDER BY sort ASC, created_at ASC
	`
	rows, err := r.db.QueryContext(ctx, query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to query requests: %w", err)
	}
	defer rows.Close()

	var reqs []*domain.Request
	for rows.Next() {
		var item domain.Request
		var folderID, config sql.NullString
		if err := rows.Scan(
			&item.ID,
			&folderID,
			&item.ProjectID,
			&item.Name,
			&item.Type,
			&config,
			&item.Sort,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan request: %w", err)
		}
		if folderID.Valid {
			fID := folderID.String
			item.FolderID = &fID
		}
		if config.Valid {
			cfg := config.String
			item.Config = &cfg
		}
		reqs = append(reqs, &item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row error: %w", err)
	}

	return reqs, nil
}

func (r *projectRepository) GetRequestByID(ctx context.Context, id string) (*domain.Request, error) {
	query := `
		SELECT id, folder_id, project_id, name, type, config, sort, created_at, updated_at
		FROM api.requests
		WHERE id = $1
	`
	row := r.db.QueryRowContext(ctx, query, id)

	var item domain.Request
	var folderID, config sql.NullString
	if err := row.Scan(
		&item.ID,
		&folderID,
		&item.ProjectID,
		&item.Name,
		&item.Type,
		&config,
		&item.Sort,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get request by id: %w", err)
	}

	if folderID.Valid {
		fID := folderID.String
		item.FolderID = &fID
	}
	if config.Valid {
		cfg := config.String
		item.Config = &cfg
	}

	return &item, nil
}

func (r *projectRepository) UpsertRequest(ctx context.Context, req *domain.Request) error {
	if req.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		req.ID = id.String()
	}

	reqType := strings.ToLower(strings.TrimSpace(string(req.Type)))
	if reqType != "rest" && reqType != "graphql" && reqType != "grpc" && reqType != "websocket" {
		reqType = "rest"
	}
	req.Type = domain.RequestType(reqType)

	var folderID any = nil
	if req.FolderID != nil && *req.FolderID != "" {
		fID := strings.TrimPrefix(*req.FolderID, "folder-")
		if _, err := uuid.Parse(fID); err == nil {
			var exists bool
			_ = r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM api.folders WHERE id = $1 AND project_id = $2)`, fID, req.ProjectID).Scan(&exists)
			if exists {
				folderID = fID
			}
		}
	}

	query := `
		INSERT INTO api.requests (id, folder_id, project_id, name, type, config, sort, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT (id) DO UPDATE SET
			folder_id = EXCLUDED.folder_id,
			name = EXCLUDED.name,
			type = EXCLUDED.type,
			config = EXCLUDED.config,
			sort = EXCLUDED.sort,
			updated_at = CURRENT_TIMESTAMP
		WHERE requests.project_id = EXCLUDED.project_id
	`
	res, err := r.db.ExecContext(ctx, query, req.ID, folderID, req.ProjectID, req.Name, req.Type, req.Config, req.Sort)
	if err != nil {
		return fmt.Errorf("failed to upsert request: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return fmt.Errorf("request does not belong to project")
	}

	return nil
}

func (r *projectRepository) DeleteRequest(ctx context.Context, projectID, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM api.requests WHERE id = $1 AND project_id = $2`, id, projectID)
	if err != nil {
		return fmt.Errorf("failed to delete request: %w", err)
	}
	return nil
}

func (r *projectRepository) SyncRequests(ctx context.Context, projectID string, requests []*domain.Request) error {
	if len(requests) == 0 {
		return nil
	}

	dedup := make(map[string]*domain.Request, len(requests))
	order := make([]string, 0, len(requests))
	for _, req := range requests {
		if req.ID == "" {
			id, err := uuid.NewV7()
			if err != nil {
				id = uuid.Must(uuid.NewRandom())
			}
			req.ID = id.String()
		}
		req.ProjectID = projectID

		reqType := strings.ToLower(strings.TrimSpace(string(req.Type)))
		if reqType != "rest" && reqType != "graphql" && reqType != "grpc" && reqType != "websocket" {
			reqType = "rest"
		}
		req.Type = domain.RequestType(reqType)

		if _, exists := dedup[req.ID]; !exists {
			order = append(order, req.ID)
		}
		dedup[req.ID] = req
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	// 1. Prefetch all valid folder IDs for this project in 1 single query (eliminating N+1 query loop)
	validFolderIDs := make(map[string]bool)
	folderRows, err := tx.QueryContext(ctx, `SELECT id FROM api.folders WHERE project_id = $1`, projectID)
	if err == nil {
		for folderRows.Next() {
			var fID string
			if err := folderRows.Scan(&fID); err == nil {
				validFolderIDs[fID] = true
			}
		}
		folderRows.Close()
	}

	const maxRequestsPerInsert = 500
	for start := 0; start < len(order); start += maxRequestsPerInsert {
		end := min(start+maxRequestsPerInsert, len(order))
		insert := r.builder.
			Insert("api.requests").
			Columns("id", "folder_id", "project_id", "name", "type", "config", "sort", "created_at", "updated_at")
		for _, id := range order[start:end] {
			req := dedup[id]
			var folderID any = nil
			if req.FolderID != nil && *req.FolderID != "" {
				fID := strings.TrimPrefix(*req.FolderID, "folder-")
				if _, err := uuid.Parse(fID); err == nil {
					if validFolderIDs[fID] {
						folderID = fID
					}
				}
			}
			insert = insert.Values(
				req.ID, folderID, req.ProjectID, req.Name, req.Type, req.Config, req.Sort,
				sq.Expr("CURRENT_TIMESTAMP"), sq.Expr("CURRENT_TIMESTAMP"),
			)
		}
		query, args, err := insert.Suffix(`
			ON CONFLICT (id) DO UPDATE SET
				folder_id = EXCLUDED.folder_id,
				name = EXCLUDED.name,
				type = EXCLUDED.type,
				config = EXCLUDED.config,
				sort = EXCLUDED.sort,
				updated_at = CURRENT_TIMESTAMP
			WHERE requests.project_id = EXCLUDED.project_id
		`).ToSql()
		if err != nil {
			return fmt.Errorf("failed to build batch upsert requests query: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("failed to batch upsert requests in sync: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit request sync transaction: %w", err)
	}

	return nil
}

func (r *projectRepository) GetTestSuitesByProject(ctx context.Context, projectID string) ([]*domain.TestSuite, error) {
	query := `
		SELECT id, project_id, name, config, sort, created_at, updated_at
		FROM api.test_suites
		WHERE project_id = $1
		ORDER BY sort ASC, created_at ASC
	`
	rows, err := r.db.QueryContext(ctx, query, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get test suites by project: %w", err)
	}
	defer rows.Close()

	var suites []*domain.TestSuite
	for rows.Next() {
		var item domain.TestSuite
		var config sql.NullString
		if err := rows.Scan(
			&item.ID,
			&item.ProjectID,
			&item.Name,
			&config,
			&item.Sort,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan test suite: %w", err)
		}
		if config.Valid {
			cfg := config.String
			item.Config = &cfg
		}
		suites = append(suites, &item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("row error: %w", err)
	}

	return suites, nil
}

func (r *projectRepository) GetTestSuiteByID(ctx context.Context, id string) (*domain.TestSuite, error) {
	query := `
		SELECT id, project_id, name, config, sort, created_at, updated_at
		FROM api.test_suites
		WHERE id = $1
	`
	row := r.db.QueryRowContext(ctx, query, id)

	var item domain.TestSuite
	var config sql.NullString
	if err := row.Scan(
		&item.ID,
		&item.ProjectID,
		&item.Name,
		&config,
		&item.Sort,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get test suite by id: %w", err)
	}

	if config.Valid {
		cfg := config.String
		item.Config = &cfg
	}

	return &item, nil
}

func (r *projectRepository) UpsertTestSuite(ctx context.Context, suite *domain.TestSuite) error {
	if suite.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		suite.ID = id.String()
	}

	query := `
		INSERT INTO api.test_suites (id, project_id, name, config, sort, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			config = EXCLUDED.config,
			sort = EXCLUDED.sort,
			updated_at = CURRENT_TIMESTAMP
		WHERE test_suites.project_id = EXCLUDED.project_id
	`
	res, err := r.db.ExecContext(ctx, query, suite.ID, suite.ProjectID, suite.Name, suite.Config, suite.Sort)
	if err != nil {
		return fmt.Errorf("failed to upsert test suite: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return fmt.Errorf("test suite does not belong to project")
	}

	return nil
}

func (r *projectRepository) DeleteTestSuite(ctx context.Context, projectID, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM api.test_suites WHERE id = $1 AND project_id = $2`, id, projectID)
	if err != nil {
		return fmt.Errorf("failed to delete test suite: %w", err)
	}
	return nil
}

func (r *projectRepository) SyncTestSuites(ctx context.Context, projectID string, suites []*domain.TestSuite) error {
	if len(suites) == 0 {
		return nil
	}

	dedup := make(map[string]*domain.TestSuite, len(suites))
	order := make([]string, 0, len(suites))
	for _, suite := range suites {
		if suite.ID == "" {
			id, err := uuid.NewV7()
			if err != nil {
				id = uuid.Must(uuid.NewRandom())
			}
			suite.ID = id.String()
		}
		suite.ProjectID = projectID
		if _, exists := dedup[suite.ID]; !exists {
			order = append(order, suite.ID)
		}
		dedup[suite.ID] = suite
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	const maxSuitesPerInsert = 500
	for start := 0; start < len(order); start += maxSuitesPerInsert {
		end := min(start+maxSuitesPerInsert, len(order))
		insert := r.builder.
			Insert("api.test_suites").
			Columns("id", "project_id", "name", "config", "sort", "created_at", "updated_at")
		for _, id := range order[start:end] {
			suite := dedup[id]
			insert = insert.Values(
				suite.ID, suite.ProjectID, suite.Name, suite.Config, suite.Sort,
				sq.Expr("CURRENT_TIMESTAMP"), sq.Expr("CURRENT_TIMESTAMP"),
			)
		}
		query, args, err := insert.Suffix(`
			ON CONFLICT (id) DO UPDATE SET
				name = EXCLUDED.name,
				config = EXCLUDED.config,
				sort = EXCLUDED.sort,
				updated_at = CURRENT_TIMESTAMP
			WHERE test_suites.project_id = EXCLUDED.project_id
		`).ToSql()
		if err != nil {
			return fmt.Errorf("failed to build batch upsert test suites query: %w", err)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("failed to batch upsert test suites in sync: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit test suite sync transaction: %w", err)
	}

	return nil
}


