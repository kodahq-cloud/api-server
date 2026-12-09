package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/adapters/repository/postgres"
	"github.com/kodahq-cloud/api-server/internal/domain"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func TestUserRepository_All(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	defer db.Close()

	sqlxDB := sqlx.NewDb(db, "sqlmock")
	repo := postgres.NewUserRepository(sqlxDB)
	ctx := context.Background()
	now := time.Now().UTC()

	// 1. Create (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO users (id,name,email,email_verified,password,public_key,encrypted_private_key,status,timezone,language,theme,plan,current_period_start,subscription_end_at,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`)).
		WithArgs("usr-1", "John", "john@example.com", false, "pwd", "pub", "priv", domain.UserStatusActive, "UTC", "en", "system", domain.SubscriptionPlanFree, nil, nil, now, now).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.Create(ctx, &domain.User{
		ID:                  "usr-1",
		Name:                "John",
		Email:               "john@example.com",
		EmailVerified:       false,
		Password:            "pwd",
		PublicKey:           "pub",
		EncryptedPrivateKey: "priv",
		Status:              domain.UserStatusActive,
		Timezone:            "UTC",
		Language:            "en",
		Theme:               "system",
		CreatedAt:           now,
		UpdatedAt:           now,
	})
	// Auto-generate ID branch
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO users`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	_ = repo.Create(ctx, &domain.User{Name: "No ID"})

	// 2. Update (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE users SET name = $1, email = $2, email_verified = $3, password = $4, public_key = $5, encrypted_private_key = $6, updated_at = $7, status = $8, timezone = $9, language = $10, theme = $11, current_period_start = $12, subscription_end_at = $13 WHERE id = $14`)).
		WithArgs("John Updated", "john@example.com", true, "pwd", "pub", "priv", now, domain.UserStatusActive, "Asia/Jakarta", "id", "dark", nil, nil, "usr-1").
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.Update(ctx, &domain.User{
		ID:                  "usr-1",
		Name:                "John Updated",
		Email:               "john@example.com",
		EmailVerified:       true,
		Password:            "pwd",
		PublicKey:           "pub",
		EncryptedPrivateKey: "priv",
		Status:              domain.UserStatusActive,
		Timezone:            "Asia/Jakarta",
		Language:            "id",
		Theme:               "dark",
		UpdatedAt:           now,
	})
	if err != nil {
		t.Errorf("Update failed: %v", err)
	}

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE users`)).
		WillReturnError(errors.New("db update error"))
	_ = repo.Update(ctx, &domain.User{ID: "usr-err"})

	// 3. FindByID (Found, Not Found, DB Error)
	rows := sqlmock.NewRows([]string{"id", "name", "email", "email_verified", "password", "public_key", "encrypted_private_key", "status", "timezone", "language", "theme", "plan", "current_period_start", "subscription_end_at", "created_at", "updated_at"}).
		AddRow("usr-1", "John", "john@example.com", true, "pwd", "pub", "priv", domain.UserStatusActive, "UTC", "en", "system", "free", nil, nil, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE id = $1`)).
		WithArgs("usr-1").
		WillReturnRows(rows)

	u, err := repo.FindByID(ctx, "usr-1")
	if err != nil || u == nil || u.Name != "John" {
		t.Errorf("FindByID failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE id = $1`)).
		WithArgs("non-existent").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.FindByID(ctx, "non-existent")
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE id = $1`)).
		WithArgs("error-id").
		WillReturnError(errors.New("conn lost"))
	_, _ = repo.FindByID(ctx, "error-id")

	// 4. FindByEmail (Found, Not Found, DB Error)
	rowsEmail := sqlmock.NewRows([]string{"id", "name", "email", "email_verified", "password", "public_key", "encrypted_private_key", "status", "timezone", "language", "theme", "plan", "current_period_start", "subscription_end_at", "created_at", "updated_at"}).
		AddRow("usr-1", "John", "john@example.com", true, "pwd", "pub", "priv", domain.UserStatusActive, "UTC", "en", "system", "free", nil, nil, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE email = $1`)).
		WithArgs("john@example.com").
		WillReturnRows(rowsEmail)

	u, err = repo.FindByEmail(ctx, "john@example.com")
	if err != nil || u == nil || u.Email != "john@example.com" {
		t.Errorf("FindByEmail failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE email = $1`)).
		WithArgs("notfound@example.com").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.FindByEmail(ctx, "notfound@example.com")
	if !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users WHERE email = $1`)).
		WithArgs("err@example.com").
		WillReturnError(errors.New("query error"))
	_, _ = repo.FindByEmail(ctx, "err@example.com")

	// 5. List (Success & Error)
	rowsList := sqlmock.NewRows([]string{"id", "name", "email", "email_verified", "password", "public_key", "encrypted_private_key", "status", "timezone", "language", "theme", "plan", "current_period_start", "subscription_end_at", "created_at", "updated_at"}).
		AddRow("usr-1", "John", "john@example.com", true, "pwd", "pub", "priv", domain.UserStatusActive, "UTC", "en", "system", "free", nil, nil, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, COALESCE(timezone, 'UTC') as timezone, COALESCE(language, 'en') as language, COALESCE(theme, 'system') as theme, COALESCE(plan, 'free') as plan, current_period_start, subscription_end_at, created_at, updated_at FROM users ORDER BY created_at DESC LIMIT 10 OFFSET 0`)).
		WillReturnRows(rowsList)

	users, err := repo.List(ctx, 10, 0)
	if err != nil || len(users) != 1 {
		t.Errorf("List failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, email, email_verified, password, public_key, encrypted_private_key, status, created_at, updated_at FROM users ORDER BY created_at DESC LIMIT 10 OFFSET 0`)).
		WillReturnError(errors.New("list error"))
	_, _ = repo.List(ctx, 10, 0)
}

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
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO workspaces (id,name,type,seats,current_period_start,subscription_end_at,status,is_default,deleted_at,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`)).
		WithArgs("ws-1", "My Workspace", domain.WorkspaceTypeFree, 2, nil, nil, domain.WorkspaceStatusActive, false, nil, now, now).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.CreateWorkspace(ctx, &domain.Workspace{
		ID:        "ws-1",
		Name:      "My Workspace",
		Type:      domain.WorkspaceTypeFree,
		Seats:     2,
		Status:    domain.WorkspaceStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	})
	// Auto-generate Workspace ID
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO workspaces`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	_ = repo.CreateWorkspace(ctx, &domain.Workspace{Name: "Auto WS"})

	// 2. GetWorkspaceByID (Found, Not Found, DB Error)
	rows := sqlmock.NewRows([]string{"id", "name", "type", "seats", "current_period_start", "subscription_end_at", "status", "is_default", "deleted_at", "created_at", "updated_at"}).
		AddRow("ws-1", "My Workspace", "free", 2, nil, nil, domain.WorkspaceStatusActive, false, nil, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, type, seats, current_period_start, subscription_end_at, status, COALESCE(is_default, FALSE) as is_default, deleted_at, created_at, updated_at FROM workspaces WHERE id = $1`)).
		WithArgs("ws-1").
		WillReturnRows(rows)

	ws, err := repo.GetWorkspaceByID(ctx, "ws-1")
	if err != nil || ws == nil || ws.Name != "My Workspace" {
		t.Errorf("GetWorkspaceByID failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, type, seats, current_period_start, subscription_end_at, status, COALESCE(is_default, FALSE) as is_default, deleted_at, created_at, updated_at FROM workspaces WHERE id = $1`)).
		WithArgs("non-existent").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetWorkspaceByID(ctx, "non-existent")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name, type, seats, current_period_start, subscription_end_at, status, COALESCE(is_default, FALSE) as is_default, deleted_at, created_at, updated_at FROM workspaces WHERE id = $1`)).
		WithArgs("ws-err").
		WillReturnError(errors.New("db error"))
	_, _ = repo.GetWorkspaceByID(ctx, "ws-err")

	// 3. UpdateWorkspace (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE workspaces SET name = $1, type = $2, seats = $3, current_period_start = $4, subscription_end_at = $5, status = $6, is_default = $7, deleted_at = $8, updated_at = $9 WHERE id = $10`)).
		WithArgs("Renamed Workspace", domain.WorkspaceTypeFree, 2, nil, nil, domain.WorkspaceStatusActive, false, nil, now, "ws-1").
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.UpdateWorkspace(ctx, &domain.Workspace{
		ID:        "ws-1",
		Name:      "Renamed Workspace",
		Type:      domain.WorkspaceTypeFree,
		Seats:     2,
		Status:    domain.WorkspaceStatusActive,
		UpdatedAt: now,
	})
	if err != nil {
		t.Errorf("UpdateWorkspace failed: %v", err)
	}

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE workspaces`)).
		WillReturnError(errors.New("update ws error"))
	_ = repo.UpdateWorkspace(ctx, &domain.Workspace{ID: "ws-err"})

	// 4. CreateWorkspaceUser (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO workspace_users (id,workspace_id,user_id,role,invite_key,dek_encrypted,status,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`)).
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

	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO workspace_users`)).
		WillReturnError(errors.New("create user error"))
	_ = repo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{ID: "wm-err"})

	// Auto-generate WorkspaceUser ID
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO workspace_users`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	_ = repo.CreateWorkspaceUser(ctx, &domain.WorkspaceUser{WorkspaceID: "ws-1", UserID: "usr-1"})

	// 5. GetWorkspaceUser (Found, Not Found, DB Error)
	memberRows := sqlmock.NewRows([]string{"id", "workspace_id", "user_id", "role", "invite_key", "dek_encrypted", "status", "created_at", "updated_at"}).
		AddRow("wm-1", "ws-1", "usr-1", domain.WorkspaceRoleOwner, "inv-1", "enc-dek", domain.WorkspaceStatusActive, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, user_id, role, invite_key, dek_encrypted, status, created_at, updated_at FROM workspace_users WHERE user_id = $1 AND workspace_id = $2`)).
		WithArgs("usr-1", "ws-1").
		WillReturnRows(memberRows)

	m, err := repo.GetWorkspaceUser(ctx, "ws-1", "usr-1")
	if err != nil || m == nil || m.Role != domain.WorkspaceRoleOwner {
		t.Errorf("GetWorkspaceUser failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, user_id, role, invite_key, dek_encrypted, status, created_at, updated_at FROM workspace_users WHERE user_id = $1 AND workspace_id = $2`)).
		WithArgs("usr-2", "ws-1").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetWorkspaceUser(ctx, "ws-1", "usr-2")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, user_id, role, invite_key, dek_encrypted, status, created_at, updated_at FROM workspace_users WHERE user_id = $1 AND workspace_id = $2`)).
		WithArgs("usr-3", "ws-1").
		WillReturnError(errors.New("get member err"))
	_, _ = repo.GetWorkspaceUser(ctx, "ws-1", "usr-3")

	// 6. ListUserWorkspaces (Success & Error & Delta)
	listRows := sqlmock.NewRows([]string{"id", "name", "type", "seats", "current_period_start", "subscription_end_at", "status", "is_default", "deleted_at", "created_at", "updated_at", "role", "dek_encrypted", "member_status"}).
		AddRow("ws-1", "My Workspace", "free", 2, nil, nil, domain.WorkspaceStatusActive, false, nil, now, now, domain.WorkspaceRoleOwner, "enc-dek", domain.WorkspaceStatusActive)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
				w.id, w.name, w.type, w.seats, w.current_period_start, w.subscription_end_at, w.status, COALESCE(w.is_default, FALSE) as is_default, w.deleted_at, w.created_at, w.updated_at,
				wu.role, wu.dek_encrypted, wu.status AS member_status
			FROM workspaces w
			JOIN workspace_users wu ON w.id = wu.workspace_id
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
	deltaRows := sqlmock.NewRows([]string{"id", "name", "type", "seats", "current_period_start", "subscription_end_at", "status", "is_default", "deleted_at", "created_at", "updated_at", "role", "dek_encrypted", "member_status"}).
		AddRow("ws-1", "My Workspace", "free", 2, nil, nil, domain.WorkspaceStatusActive, false, nil, now, now, domain.WorkspaceRoleOwner, "enc-dek", domain.WorkspaceStatusActive)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT 
				w.id, w.name, w.type, w.seats, w.current_period_start, w.subscription_end_at, w.status, COALESCE(w.is_default, FALSE) as is_default, w.deleted_at, w.created_at, w.updated_at,
				wu.role, wu.dek_encrypted, wu.status AS member_status
			FROM workspaces w
			JOIN workspace_users wu ON w.id = wu.workspace_id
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
				w.id, w.name, w.type, w.seats, w.current_period_start, w.subscription_end_at, w.status, COALESCE(w.is_default, FALSE) as is_default, w.deleted_at, w.created_at, w.updated_at,
				wu.role, wu.dek_encrypted, wu.status AS member_status
			FROM workspaces w
			JOIN workspace_users wu ON w.id = wu.workspace_id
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
		FROM workspaces w
		JOIN workspace_users wu ON w.id = wu.workspace_id AND wu.status != 'deleted'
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
		FROM project_users pu
		JOIN projects p ON p.id = pu.project_id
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
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO projects (id,workspace_id,name,description,status,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`)).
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
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO projects`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	_ = repo.CreateProject(ctx, &domain.Project{WorkspaceID: "ws-1", Name: "Auto Proj"})

	// 2. GetProjectByID (Found, Not Found, DB Error)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "name", "description", "status", "created_at", "updated_at"}).
		AddRow("p-1", "ws-1", "API Project", "Project Desc", domain.ProjectStatusActive, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, name, COALESCE(description, '') as description, status, created_at, updated_at FROM projects WHERE id = $1`)).
		WithArgs("p-1").
		WillReturnRows(rows)

	p, err := repo.GetProjectByID(ctx, "p-1")
	if err != nil || p == nil || p.Name != "API Project" {
		t.Errorf("GetProjectByID failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, name, COALESCE(description, '') as description, status, created_at, updated_at FROM projects WHERE id = $1`)).
		WithArgs("missing-project").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetProjectByID(ctx, "missing-project")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, workspace_id, name, COALESCE(description, '') as description, status, created_at, updated_at FROM projects WHERE id = $1`)).
		WithArgs("p-err").
		WillReturnError(errors.New("get proj err"))
	_, _ = repo.GetProjectByID(ctx, "p-err")

	// 3. UpdateProject (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE projects SET name = $1, description = $2, status = $3, updated_at = $4 WHERE id = $5`)).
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

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE projects`)).
		WillReturnError(errors.New("update proj err"))
	_ = repo.UpdateProject(ctx, &domain.Project{ID: "p-err"})

	// 4. CreateProjectUser (Success & Error)
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO project_users (id,project_id,user_id,role,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6)`)).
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
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO project_users`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	_ = repo.CreateProjectUser(ctx, &domain.ProjectUser{ProjectID: "p-1", UserID: "usr-1"})

	// 5. GetProjectUser (Found, Not Found, DB Error)
	puRows := sqlmock.NewRows([]string{"id", "project_id", "user_id", "role", "created_at", "updated_at"}).
		AddRow("pu-1", "p-1", "usr-1", domain.ProjectRoleAdmin, now, now)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, project_id, user_id, role, created_at, updated_at FROM project_users WHERE project_id = $1 AND user_id = $2`)).
		WithArgs("p-1", "usr-1").
		WillReturnRows(puRows)

	pu, err := repo.GetProjectUser(ctx, "p-1", "usr-1")
	if err != nil || pu == nil || pu.Role != domain.ProjectRoleAdmin {
		t.Errorf("GetProjectUser failed: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, project_id, user_id, role, created_at, updated_at FROM project_users WHERE project_id = $1 AND user_id = $2`)).
		WithArgs("p-1", "usr-unknown").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetProjectUser(ctx, "p-1", "usr-unknown")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, project_id, user_id, role, created_at, updated_at FROM project_users WHERE project_id = $1 AND user_id = $2`)).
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
			FROM projects p
			LEFT JOIN project_users pu ON p.id = pu.project_id AND pu.user_id = $2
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
			FROM projects p
			LEFT JOIN project_users pu ON p.id = pu.project_id AND pu.user_id = $2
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
			FROM projects p
			JOIN project_users pu ON p.id = pu.project_id AND pu.user_id = $2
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
			FROM projects p
			JOIN project_users pu ON p.id = pu.project_id AND pu.user_id = $2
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
