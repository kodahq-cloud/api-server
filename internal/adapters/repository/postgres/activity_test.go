package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/adapters/repository/postgres"
	"github.com/kodahq-cloud/api-server/internal/domain"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func newActivityMock(t *testing.T) (sqlmock.Sqlmock, func(), *sqlx.DB) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("failed to create sqlmock: %v", err)
	}
	return mock, func() { db.Close() }, sqlx.NewDb(db, "sqlmock")
}

func TestActivityRepository_Insert(t *testing.T) {
	mock, closeDB, db := newActivityMock(t)
	defer closeDB()
	repo := postgres.NewActivityRepository(db)
	ctx := context.Background()
	at := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)

	// Empty input is a no-op without touching the database.
	if err := repo.InsertProjectActivities(ctx, nil); err != nil {
		t.Fatalf("empty insert failed: %v", err)
	}

	mock.ExpectExec(`INSERT INTO project_activities \(id,workspace_id,project_id,entity_type,entity_id,action,entity_name,details,actor_id,actor_name,occurred_at\) VALUES \(\$1,\$2,\$3,\$4,\$5,\$6,\$7,\$8,\$9,\$10,\$11\),\(\$12,\$13,\$14,\$15,\$16,\$17,\$18,\$19,\$20,\$21,\$22\) ON CONFLICT \(id\) DO NOTHING`).
		WithArgs(
			"a1", "ws-1", "proj-1", "request", "e1", "updated", "name1", "details1", "usr-1", "Olivia", at,
			"a2", "ws-1", "proj-1", "collection", nil, "imported", "", "", "usr-1", "Olivia", at,
		).
		WillReturnResult(sqlmock.NewResult(0, 2))

	err := repo.InsertProjectActivities(ctx, []*domain.ProjectActivity{
		{ID: "a1", WorkspaceID: "ws-1", ProjectID: "proj-1", EntityType: domain.ActivityEntityRequest, EntityID: "e1", Action: domain.ActivityActionUpdated, EntityName: "name1", Details: "details1", ActorID: "usr-1", ActorName: "Olivia", OccurredAt: at},
		{ID: "a2", WorkspaceID: "ws-1", ProjectID: "proj-1", EntityType: domain.ActivityEntityCollection, Action: domain.ActivityActionImported, ActorID: "usr-1", ActorName: "Olivia", OccurredAt: at},
	})
	if err != nil {
		t.Fatalf("insert failed: %v", err)
	}

	mock.ExpectExec(`INSERT INTO project_activities`).WillReturnError(errors.New("db down"))
	if err := repo.InsertProjectActivities(ctx, []*domain.ProjectActivity{{ID: "a3", WorkspaceID: "ws-1", ProjectID: "proj-1", EntityType: domain.ActivityEntityFolder, Action: domain.ActivityActionDeleted, ActorID: "usr-1", ActorName: "O", OccurredAt: at}}); err == nil {
		t.Fatal("expected the database error to be returned")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func activityRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "workspace_id", "project_id", "entity_type", "entity_id", "action", "entity_name", "details", "actor_id", "actor_name", "occurred_at", "created_at"})
}

func TestActivityRepository_List(t *testing.T) {
	mock, closeDB, db := newActivityMock(t)
	defer closeDB()
	repo := postgres.NewActivityRepository(db)
	ctx := context.Background()
	cutoff := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	at := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)

	// Without a cursor: filtered by project and cutoff, ordered by (created_at, id).
	mock.ExpectQuery(`SELECT id, workspace_id, project_id, entity_type, COALESCE\(entity_id::text, ''\) AS entity_id, action, COALESCE\(entity_name, ''\) AS entity_name, COALESCE\(details, ''\) AS details, actor_id, actor_name, occurred_at, created_at FROM project_activities WHERE project_id = \$1 AND occurred_at >= \$2 ORDER BY created_at ASC, id ASC LIMIT 3`).
		WithArgs("proj-1", cutoff).
		WillReturnRows(activityRows().AddRow("a1", "ws-1", "proj-1", "request", "", "created", "n", "d", "usr-1", "Olivia", at, at))

	got, err := repo.ListProjectActivities(ctx, "proj-1", cutoff, nil, 3)
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if len(got) != 1 || got[0].ID != "a1" || got[0].EntityType != domain.ActivityEntityRequest || got[0].Action != domain.ActivityActionCreated || got[0].ActorName != "Olivia" {
		t.Fatalf("unexpected rows: %+v", got)
	}

	// With a cursor: keyset condition on (created_at, id).
	after := &domain.ActivityCursor{CreatedAt: at, ID: "0192f0c0-0000-7000-8000-000000000001"}
	mock.ExpectQuery(`WHERE project_id = \$1 AND occurred_at >= \$2 AND \(created_at, id\) > \(\$3, \$4::uuid\) ORDER BY created_at ASC, id ASC LIMIT 10`).
		WithArgs("proj-1", cutoff, at, after.ID).
		WillReturnRows(activityRows())
	got, err = repo.ListProjectActivities(ctx, "proj-1", cutoff, after, 10)
	if err != nil || len(got) != 0 {
		t.Fatalf("expected an empty page, got %v err=%v", got, err)
	}

	mock.ExpectQuery(`SELECT`).WillReturnError(errors.New("db down"))
	if _, err := repo.ListProjectActivities(ctx, "proj-1", cutoff, nil, 10); err == nil {
		t.Fatal("expected the database error to be returned")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestActivityRepository_Purge(t *testing.T) {
	mock, closeDB, db := newActivityMock(t)
	defer closeDB()
	repo := postgres.NewActivityRepository(db)
	ctx := context.Background()

	pro := domain.ActivityRetentionPro.Seconds()
	free := domain.ActivityRetentionFree.Seconds()

	// Runs in batches until a batch is not full: 2 + 2 + 1 rows with a batch size of 2.
	mock.ExpectExec(`DELETE FROM project_activities WHERE id IN`).
		WithArgs(nil, sqlmock.AnyArg(), pro, free, 2).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(`DELETE FROM project_activities WHERE id IN`).
		WithArgs(nil, sqlmock.AnyArg(), pro, free, 2).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(`DELETE FROM project_activities WHERE id IN`).
		WithArgs(nil, sqlmock.AnyArg(), pro, free, 2).WillReturnResult(sqlmock.NewResult(0, 1))

	n, err := repo.PurgeExpiredProjectActivities(ctx, "", 2)
	if err != nil || n != 5 {
		t.Fatalf("expected 5 purged rows, got %d err=%v", n, err)
	}

	// A single workspace is targeted by ID.
	mock.ExpectExec(`DELETE FROM project_activities WHERE id IN`).
		WithArgs("ws-1", sqlmock.AnyArg(), pro, free, 1000).WillReturnResult(sqlmock.NewResult(0, 0))
	if n, err := repo.PurgeExpiredProjectActivities(ctx, "ws-1", 0); err != nil || n != 0 {
		t.Fatalf("expected 0 purged rows, got %d err=%v", n, err)
	}

	mock.ExpectExec(`DELETE FROM project_activities`).WillReturnError(errors.New("db down"))
	if _, err := repo.PurgeExpiredProjectActivities(ctx, "", 10); err == nil {
		t.Fatal("expected the database error to be returned")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}
