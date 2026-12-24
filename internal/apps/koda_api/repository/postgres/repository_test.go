package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/repository/postgres"
	platformdomain "github.com/kodahq-cloud/api-server/internal/platform/domain"
)

func TestWorkspaceRepository_All(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	sqlxDB := sqlx.NewDb(db, "sqlmock")
	repo := postgres.NewWorkspaceRepository(sqlxDB)
	ctx := context.Background()
	now := time.Now().UTC()

	// 1. CreateWorkspace (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO api.workspaces (id,name,current_period_start,subscription_end_at,status,deleted_at,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`)).
		WithArgs("ws-1", "My Workspace", nil, nil, domain.WorkspaceStatusActive, nil, now, now).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.CreateWorkspace(ctx, &domain.Workspace{
		ID:        "ws-1",
		Name:      "My Workspace",
		Status:    domain.WorkspaceStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	// Auto-generate Workspace ID
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO api.workspaces`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	_ = repo.CreateWorkspace(ctx, &domain.Workspace{Name: "Auto WS"})

	// 2. GetWorkspaceByID (Found, Not Found, DB Error)
	rows := sqlmock.NewRows([]string{"id", "name", "current_period_start", "subscription_end_at", "status", "deleted_at", "created_at", "updated_at"}).
		AddRow("ws-1", "My Workspace", nil, nil, domain.WorkspaceStatusActive, nil, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, current_period_start, subscription_end_at, status, deleted_at, created_at, updated_at FROM api.workspaces WHERE id = $1`)).
		WithArgs("ws-1").
		WillReturnRows(rows)

	ws, err := repo.GetWorkspaceByID(ctx, "ws-1")
	if err != nil || ws == nil || ws.Name != "My Workspace" {
		t.Errorf("GetWorkspaceByID failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, current_period_start, subscription_end_at, status, deleted_at, created_at, updated_at FROM api.workspaces WHERE id = $1`)).
		WithArgs("non-existent").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetWorkspaceByID(ctx, "non-existent")
	if !errors.Is(err, platformdomain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, current_period_start, subscription_end_at, status, deleted_at, created_at, updated_at FROM api.workspaces WHERE id = $1`)).
		WithArgs("ws-err").
		WillReturnError(errors.New("db error"))
	_, _ = repo.GetWorkspaceByID(ctx, "ws-err")

	// 3. UpdateWorkspace (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE api.workspaces SET name = $1, current_period_start = $2, subscription_end_at = $3, status = $4, deleted_at = $5, updated_at = $6 WHERE id = $7`)).
		WithArgs("Renamed Workspace", nil, nil, domain.WorkspaceStatusActive, nil, now, "ws-1").
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.UpdateWorkspace(ctx, &domain.Workspace{
		ID:        "ws-1",
		Name:      "Renamed Workspace",
		Status:    domain.WorkspaceStatusActive,
		UpdatedAt: now,
	})
	if err != nil {
		t.Errorf("UpdateWorkspace failed: %v", err)
	}

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE api.workspaces`)).
		WillReturnError(errors.New("update ws error"))
	_ = repo.UpdateWorkspace(ctx, &domain.Workspace{ID: "ws-err"})

	// 4. CreateWorkspaceUser (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO api.workspace_users (id,workspace_id,user_id,role,invite_key,dek_encrypted,status,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`)).
		WithArgs("wm-1", "ws-1", "usr-1", domain.WorkspaceRoleOwner, "inv-1", "enc-dek", domain.WorkspaceStatusActive, now, now).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{
		ID:           "wm-1",
		WorkspaceID:  "ws-1",
		UserID:       "usr-1",
		Role:         domain.WorkspaceRoleOwner,
		InviteKey:    "inv-1",
		DEKEncrypted: "enc-dek",
		Status:       domain.WorkspaceStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		t.Errorf("CreateWorkspaceUser failed: %v", err)
	}

	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO api.workspace_users`)).
		WillReturnError(errors.New("create user error"))
	_ = repo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wm-err"})

	// Auto-generate WorkspaceUser ID
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO api.workspace_users`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	_ = repo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{WorkspaceID: "ws-1", UserID: "usr-1"})

	// 5. GetWorkspaceUser (Found, Not Found, DB Error)
	memberRows := sqlmock.NewRows([]string{"id", "workspace_id", "user_id", "role", "invite_key", "dek_encrypted", "status", "created_at", "updated_at"}).
		AddRow("wm-1", "ws-1", "usr-1", domain.WorkspaceRoleOwner, "inv-1", "enc-dek", domain.WorkspaceStatusActive, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, user_id, role, invite_key, dek_encrypted, status, created_at, updated_at FROM api.workspace_users WHERE user_id = $1 AND workspace_id = $2`)).
		WithArgs("usr-1", "ws-1").
		WillReturnRows(memberRows)

	m, err := repo.GetWorkspaceUser(ctx, "ws-1", "usr-1")
	if err != nil || m == nil || m.Role != domain.WorkspaceRoleOwner {
		t.Errorf("GetWorkspaceUser failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, user_id, role, invite_key, dek_encrypted, status, created_at, updated_at FROM api.workspace_users WHERE user_id = $1 AND workspace_id = $2`)).
		WithArgs("usr-2", "ws-1").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetWorkspaceUser(ctx, "ws-1", "usr-2")
	if !errors.Is(err, platformdomain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, user_id, role, invite_key, dek_encrypted, status, created_at, updated_at FROM api.workspace_users WHERE user_id = $1 AND workspace_id = $2`)).
		WithArgs("usr-3", "ws-1").
		WillReturnError(errors.New("get member err"))
	_, _ = repo.GetWorkspaceUser(ctx, "ws-1", "usr-3")

	// 6. ListUserWorkspaces (Success & Error & Delta)
	listRows := sqlmock.NewRows([]string{"id", "name", "current_period_start", "subscription_end_at", "status", "deleted_at", "created_at", "updated_at", "role", "dek_encrypted", "member_status"}).
		AddRow("ws-1", "My Workspace", nil, nil, domain.WorkspaceStatusActive, nil, now, now, domain.WorkspaceRoleOwner, "enc-dek", domain.WorkspaceStatusActive)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
				w.id, w.name, w.current_period_start, w.subscription_end_at, w.status, w.deleted_at, w.created_at, w.updated_at,
				wu.role, wu.dek_encrypted, wu.status AS member_status
			FROM api.workspaces w
			JOIN api.workspace_users wu ON w.id = wu.workspace_id
			WHERE wu.user_id = $1 
			  AND ((w.status = 'active' AND wu.status = 'active') OR (w.status = 'inactive' AND wu.role = 'owner'))
			ORDER BY w.created_at ASC`)).
		WithArgs("usr-1").
		WillReturnRows(listRows)

	workspaces, err := repo.ListUserWorkspaces(ctx, "usr-1", nil)
	if err != nil || len(workspaces) != 1 {
		t.Errorf("ListUserWorkspaces failed: %v", err)
	}

	// 6b. ListUserWorkspaces with lastSync
	deltaRows := sqlmock.NewRows([]string{"id", "name", "current_period_start", "subscription_end_at", "status", "deleted_at", "created_at", "updated_at", "role", "dek_encrypted", "member_status"}).
		AddRow("ws-1", "My Workspace", nil, nil, domain.WorkspaceStatusActive, nil, now, now, domain.WorkspaceRoleOwner, "enc-dek", domain.WorkspaceStatusActive)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
				w.id, w.name, w.current_period_start, w.subscription_end_at, w.status, w.deleted_at, w.created_at, w.updated_at,
				wu.role, wu.dek_encrypted, wu.status AS member_status
			FROM api.workspaces w
			JOIN api.workspace_users wu ON w.id = wu.workspace_id
			WHERE wu.user_id = $1 
			  AND ((w.status = 'active' AND wu.status = 'active') OR (w.status = 'inactive' AND wu.role = 'owner'))
			  AND (w.updated_at > $2 OR wu.updated_at > $2)
			ORDER BY w.created_at ASC`)).
		WithArgs("usr-1", now).
		WillReturnRows(deltaRows)

	deltaWorkspaces, err := repo.ListUserWorkspaces(ctx, "usr-1", &now)
	if err != nil || len(deltaWorkspaces) != 1 {
		t.Errorf("ListUserWorkspaces delta failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
				w.id, w.name, w.current_period_start, w.subscription_end_at, w.status, w.deleted_at, w.created_at, w.updated_at,
				wu.role, wu.dek_encrypted, wu.status AS member_status
			FROM api.workspaces w
			JOIN api.workspace_users wu ON w.id = wu.workspace_id
			WHERE wu.user_id = $1 
			  AND ((w.status = 'active' AND wu.status = 'active') OR (w.status = 'inactive' AND wu.role = 'owner'))
			ORDER BY w.created_at ASC`)).
		WithArgs("usr-err").
		WillReturnError(errors.New("list err"))
	_, _ = repo.ListUserWorkspaces(ctx, "usr-err", nil)

	// 7. GetWorkspaceTeams (Success & Owner & Project Mapping)
	teamsRows := sqlmock.NewRows([]string{"id", "user_id", "name", "email", "role", "status", "updated_at"}).
		AddRow("wu-1", "usr-1", "Owner User", "owner@example.com", domain.WorkspaceRoleOwner, domain.WorkspaceStatusActive, now).
		AddRow("wu-2", "usr-2", "Member User", "member@example.com", domain.WorkspaceRoleMember, domain.WorkspaceStatusActive, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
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
		WHERE w.id = $1 AND w.status != 'deleted'`)).
		WithArgs("ws-1").
		WillReturnRows(teamsRows)

	projRows := sqlmock.NewRows([]string{"user_id", "name"}).
		AddRow("usr-2", "Project A").
		AddRow("usr-2", "Project B")

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
			pu.user_id,
			p.name
		FROM api.project_users pu
		JOIN api.projects p ON p.id = pu.project_id
		WHERE p.workspace_id = $1 AND p.status != 'deleted'
		ORDER BY p.name ASC`)).
		WithArgs("ws-1").
		WillReturnRows(projRows)

	teams, err := repo.GetWorkspaceTeams(ctx, "ws-1")
	if err != nil {
		t.Fatalf("GetWorkspaceTeams failed: %v", err)
	}
	if len(teams) != 2 {
		t.Fatalf("expected 2 team members, got %d", len(teams))
	}
	// Verify owner projects
	if len(teams[0].Projects) != 1 || teams[0].Projects[0] != "*" {
		t.Errorf("expected owner projects ['*'], got %v", teams[0].Projects)
	}
	// Verify member projects
	if len(teams[1].Projects) != 2 || teams[1].Projects[0] != "Project A" || teams[1].Projects[1] != "Project B" {
		t.Errorf("expected member projects ['Project A', 'Project B'], got %v", teams[1].Projects)
	}

	// 7b. GetWorkspaceTeams Error in first query
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
			wu.id,
			wu.user_id,
			u.name,
			u.email,
			wu.role,
			wu.status,
			wu.updated_at`)).
		WithArgs("ws-err").
		WillReturnError(errors.New("db error"))
	_, err = repo.GetWorkspaceTeams(ctx, "ws-err")
	if err == nil {
		t.Errorf("expected error on failed teams query")
	}

	// 7c. GetWorkspaceTeams Error in project query
	teamsRows2 := sqlmock.NewRows([]string{"id", "user_id", "name", "email", "role", "status", "updated_at"}).
		AddRow("wu-1", "usr-1", "Owner User", "owner@example.com", domain.WorkspaceRoleOwner, domain.WorkspaceStatusActive, now)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
			wu.id,
			wu.user_id,
			u.name,
			u.email,
			wu.role,
			wu.status,
			wu.updated_at`)).
		WithArgs("ws-2").
		WillReturnRows(teamsRows2)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
			pu.user_id,
			p.name`)).
		WithArgs("ws-2").
		WillReturnError(errors.New("proj db err"))
	_, err = repo.GetWorkspaceTeams(ctx, "ws-2")
	if err == nil {
		t.Errorf("expected error on failed project query")
	}
}

func TestProjectRepository_All(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	sqlxDB := sqlx.NewDb(db, "sqlmock")
	repo := postgres.NewProjectRepository(sqlxDB)
	ctx := context.Background()
	now := time.Now().UTC()

	// 1. CreateProject (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO api.projects (id,workspace_id,name,description,status,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`)).
		WithArgs("p-1", "ws-1", "API Project", "Project Desc", domain.ProjectStatusActive, now, now).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.CreateProject(ctx, &domain.Project{
		ID:          "p-1",
		WorkspaceID: "ws-1",
		Name:        "API Project",
		Description: "Project Desc",
		Status:      domain.ProjectStatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Errorf("CreateProject failed: %v", err)
	}

	// Auto-generate Project ID
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO api.projects`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	_ = repo.CreateProject(ctx, &domain.Project{WorkspaceID: "ws-1", Name: "Auto Proj"})

	// 2. GetProjectByID (Found, Not Found, DB Error)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "name", "description", "status", "created_at", "updated_at"}).
		AddRow("p-1", "ws-1", "API Project", "Project Desc", domain.ProjectStatusActive, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, name, COALESCE(description, '') as description, status, created_at, updated_at FROM api.projects WHERE id = $1`)).
		WithArgs("p-1").
		WillReturnRows(rows)

	p, err := repo.GetProjectByID(ctx, "p-1")
	if err != nil || p == nil || p.Name != "API Project" {
		t.Errorf("GetProjectByID failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, name, COALESCE(description, '') as description, status, created_at, updated_at FROM api.projects WHERE id = $1`)).
		WithArgs("missing-project").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetProjectByID(ctx, "missing-project")
	if !errors.Is(err, platformdomain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, name, COALESCE(description, '') as description, status, created_at, updated_at FROM api.projects WHERE id = $1`)).
		WithArgs("p-err").
		WillReturnError(errors.New("get proj err"))
	_, _ = repo.GetProjectByID(ctx, "p-err")

	// 3. UpdateProject (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE api.projects SET name = $1, description = $2, status = $3, updated_at = $4 WHERE id = $5`)).
		WithArgs("Updated Name", "Updated Desc", domain.ProjectStatusActive, now, "p-1").
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.UpdateProject(ctx, &domain.Project{
		ID:          "p-1",
		Name:        "Updated Name",
		Description: "Updated Desc",
		Status:      domain.ProjectStatusActive,
		UpdatedAt:   now,
	})
	if err != nil {
		t.Errorf("UpdateProject failed: %v", err)
	}

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE api.projects`)).
		WillReturnError(errors.New("update proj err"))
	_ = repo.UpdateProject(ctx, &domain.Project{ID: "p-err"})

	// 4. CreateProjectUser (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO api.project_users (id,project_id,user_id,role,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6)`)).
		WithArgs("pu-1", "p-1", "usr-1", domain.ProjectRoleAdmin, now, now).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.CreateProjectUser(ctx, &domain.ProjectUser{
		ID:        "pu-1",
		ProjectID: "p-1",
		UserID:    "usr-1",
		Role:      domain.ProjectRoleAdmin,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Errorf("CreateProjectUser failed: %v", err)
	}

	// Auto-generate ProjectUser ID
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO api.project_users`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	_ = repo.CreateProjectUser(ctx, &domain.ProjectUser{ProjectID: "p-1", UserID: "usr-1"})

	// 5. GetProjectUser (Found, Not Found, DB Error)
	puRows := sqlmock.NewRows([]string{"id", "project_id", "user_id", "role", "created_at", "updated_at"}).
		AddRow("pu-1", "p-1", "usr-1", domain.ProjectRoleAdmin, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, project_id, user_id, role, created_at, updated_at FROM api.project_users WHERE project_id = $1 AND user_id = $2`)).
		WithArgs("p-1", "usr-1").
		WillReturnRows(puRows)

	pu, err := repo.GetProjectUser(ctx, "p-1", "usr-1")
	if err != nil || pu == nil || pu.Role != domain.ProjectRoleAdmin {
		t.Errorf("GetProjectUser failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, project_id, user_id, role, created_at, updated_at FROM api.project_users WHERE project_id = $1 AND user_id = $2`)).
		WithArgs("p-1", "usr-unknown").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetProjectUser(ctx, "p-1", "usr-unknown")
	if !errors.Is(err, platformdomain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, project_id, user_id, role, created_at, updated_at FROM api.project_users WHERE project_id = $1 AND user_id = $2`)).
		WithArgs("p-1", "usr-err").
		WillReturnError(errors.New("get pu err"))
	_, _ = repo.GetProjectUser(ctx, "p-1", "usr-err")

	// 6. ListProjectsForUserInWorkspace (Owner / Admin mode)
	pRows := sqlmock.NewRows([]string{"id", "workspace_id", "name", "description", "role", "status", "created_at", "updated_at"}).
		AddRow("p-1", "ws-1", "API Project", "Desc", domain.ProjectRoleOwner, domain.ProjectStatusActive, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
				p.id, p.workspace_id, p.name, COALESCE(p.description, '') as description,
				COALESCE(pu.role, 'owner') as role,
				p.status, p.created_at, p.updated_at
			FROM api.projects p
			LEFT JOIN api.project_users pu ON p.id = pu.project_id AND pu.user_id = $2
			WHERE p.workspace_id = $1 AND p.status != 'deleted'
			ORDER BY p.created_at ASC`)).
		WithArgs("ws-1", "usr-1").
		WillReturnRows(pRows)

	projects, err := repo.ListProjectsForUserInWorkspace(ctx, "ws-1", "usr-1", true, nil)
	if err != nil || len(projects) != 1 {
		t.Errorf("ListProjectsForUserInWorkspace owner failed: %v", err)
	}

	// 6b. ListProjectsForUserInWorkspace (Owner with lastSync)
	pDeltaRows := sqlmock.NewRows([]string{"id", "workspace_id", "name", "description", "role", "status", "created_at", "updated_at"}).
		AddRow("p-1", "ws-1", "API Project", "Desc", domain.ProjectRoleOwner, domain.ProjectStatusActive, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
				p.id, p.workspace_id, p.name, COALESCE(p.description, '') as description,
				COALESCE(pu.role, 'owner') as role,
				p.status, p.created_at, p.updated_at
			FROM api.projects p
			LEFT JOIN api.project_users pu ON p.id = pu.project_id AND pu.user_id = $2
			WHERE p.workspace_id = $1 AND p.updated_at > $3
			ORDER BY p.created_at ASC`)).
		WithArgs("ws-1", "usr-1", now).
		WillReturnRows(pDeltaRows)

	deltaProjects, err := repo.ListProjectsForUserInWorkspace(ctx, "ws-1", "usr-1", true, &now)
	if err != nil || len(deltaProjects) != 1 {
		t.Errorf("ListProjectsForUserInWorkspace owner delta failed: %v", err)
	}

	// 7. ListProjectsForUserInWorkspace (Regular Member mode)
	pRows2 := sqlmock.NewRows([]string{"id", "workspace_id", "name", "description", "role", "status", "created_at", "updated_at"}).
		AddRow("p-1", "ws-1", "API Project", "Desc", domain.ProjectRoleMember, domain.ProjectStatusActive, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
				p.id, p.workspace_id, p.name, COALESCE(p.description, '') as description,
				pu.role,
				p.status, p.created_at, p.updated_at
			FROM api.projects p
			JOIN api.project_users pu ON p.id = pu.project_id AND pu.user_id = $2
			WHERE p.workspace_id = $1 AND p.status != 'deleted'
			ORDER BY p.created_at ASC`)).
		WithArgs("ws-1", "usr-1").
		WillReturnRows(pRows2)

	projects, err = repo.ListProjectsForUserInWorkspace(ctx, "ws-1", "usr-1", false, nil)
	if err != nil || len(projects) != 1 {
		t.Errorf("ListProjectsForUserInWorkspace member failed: %v", err)
	}

	// 7b. ListProjectsForUserInWorkspace (Regular Member mode with lastSync)
	pDeltaMemberRows := sqlmock.NewRows([]string{"id", "workspace_id", "name", "description", "role", "status", "created_at", "updated_at"}).
		AddRow("p-1", "ws-1", "API Project", "Desc", domain.ProjectRoleMember, domain.ProjectStatusActive, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
				p.id, p.workspace_id, p.name, COALESCE(p.description, '') as description,
				pu.role,
				p.status, p.created_at, p.updated_at
			FROM api.projects p
			JOIN api.project_users pu ON p.id = pu.project_id AND pu.user_id = $2
			WHERE p.workspace_id = $1 AND p.updated_at > $3
			ORDER BY p.created_at ASC`)).
		WithArgs("ws-1", "usr-1", now).
		WillReturnRows(pDeltaMemberRows)

	deltaMemberProjects, err := repo.ListProjectsForUserInWorkspace(ctx, "ws-1", "usr-1", false, &now)
	if err != nil || len(deltaMemberProjects) != 1 {
		t.Errorf("ListProjectsForUserInWorkspace member delta failed: %v", err)
	}

	// 8. ListProjectsForUserInWorkspace (DB Error)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).
		WillReturnError(errors.New("query list err"))
	_, _ = repo.ListProjectsForUserInWorkspace(ctx, "ws-err", "usr-err", false, nil)
}
