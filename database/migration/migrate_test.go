package migration_test

import (
	"io/fs"
	"testing"

	"github.com/kodahq-cloud/api-server/database/migration"
)

func TestRunMigrations_InvalidURL(t *testing.T) {
	err := migration.RunMigrations("postgres://invalid:invalid@127.0.0.1:59996/invaliddb?sslmode=disable")
	if err == nil {
		t.Error("expected error for unreachable postgres url, got nil")
	}

	err = migration.MigrateUp("postgres://invalid:invalid@127.0.0.1:59996/invaliddb?sslmode=disable")
	if err == nil {
		t.Error("expected error for unreachable postgres url on MigrateUp, got nil")
	}

	err = migration.MigrateDown("postgres://invalid:invalid@127.0.0.1:59996/invaliddb?sslmode=disable", 1)
	if err == nil {
		t.Error("expected error for unreachable postgres url on MigrateDown steps, got nil")
	}

	err = migration.MigrateDown("postgres://invalid:invalid@127.0.0.1:59996/invaliddb?sslmode=disable", 0)
	if err == nil {
		t.Error("expected error for unreachable postgres url on MigrateDown all, got nil")
	}

	err = migration.MigrateReset("postgres://invalid:invalid@127.0.0.1:59996/invaliddb?sslmode=disable")
	if err == nil {
		t.Error("expected error for unreachable postgres url on MigrateReset, got nil")
	}
}

func TestMergedMigrationFS(t *testing.T) {
	entries, err := fs.ReadDir(migration.MigrationFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 44 {
		t.Errorf("expected 44 merged migration files, got %d", len(entries))
	}
}
