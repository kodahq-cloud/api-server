package migration_test

import (
	"io/fs"
	"strings"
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
	if len(entries) != 50 {
		t.Errorf("expected 50 merged migration files, got %d", len(entries))
	}

	seen := make(map[string]string)
	for _, entry := range entries {
		name := entry.Name()
		parts := strings.SplitN(name, "_", 2)
		if len(parts) < 2 {
			t.Errorf("unexpected migration filename format: %s", name)
			continue
		}
		dir := "unknown"
		if strings.HasSuffix(name, ".up.sql") {
			dir = "up"
		} else if strings.HasSuffix(name, ".down.sql") {
			dir = "down"
		}
		key := parts[0] + ":" + dir
		if prev, exists := seen[key]; exists {
			t.Errorf("duplicate migration version %s: %s and %s", parts[0], prev, name)
		}
		seen[key] = name
	}
}
