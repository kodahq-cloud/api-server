package migration

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"testing/fstest"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/rs/zerolog/log"
)

// Migrations are grouped per module so each product owns its own SQL:
//
//	platform/  global services (users, auth, invoices, vouchers, plans, ...)
//	koda_api/  Koda API product (workspaces, projects, requests, ...)
//	koda_db/   (future) Koda DB product
//
// All modules share ONE version sequence and one schema_migrations table, so
// versions (YYYYMMDDNN) must stay globally unique across folders.
//
//go:embed platform/*.sql koda_api/*.sql
var embedded embed.FS

// ModuleDirs lists module migration folders. Add "koda_db" here (and to the
// go:embed directive above) when Koda DB gets its own tables.
var ModuleDirs = []string{"platform", "koda_api"}

// MigrationFS is the merged, flat view of every module's migrations.
var MigrationFS fs.FS = mustMerge(embedded, ModuleDirs)

func mustMerge(src fs.FS, dirs []string) fs.FS {
	merged := fstest.MapFS{}
	for _, dir := range dirs {
		entries, err := fs.ReadDir(src, dir)
		if err != nil {
			panic(fmt.Errorf("read migration dir %s: %w", dir, err))
		}
		for _, e := range entries {
			if _, dup := merged[e.Name()]; dup {
				panic(fmt.Errorf("duplicate migration file %s across modules", e.Name()))
			}
			b, err := fs.ReadFile(src, dir+"/"+e.Name())
			if err != nil {
				panic(fmt.Errorf("read migration %s/%s: %w", dir, e.Name(), err))
			}
			merged[e.Name()] = &fstest.MapFile{Data: b}
		}
	}
	return merged
}

// RunMigrations executes database migrations using embedded SQL scripts (alias to MigrateUp)
func RunMigrations(dbURL string) error {
	return MigrateUp(dbURL)
}

func getMigrateInstance(dbURL string) (*migrate.Migrate, error) {
	driver, err := iofs.New(MigrationFS, ".")
	if err != nil {
		return nil, fmt.Errorf("failed to create migration iofs driver: %w", err)
	}

	m, err := migrate.NewWithSourceInstance("iofs", driver, dbURL)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize migrate instance: %w", err)
	}
	return m, nil
}

// MigrateUp applies all up migrations
func MigrateUp(dbURL string) error {
	m, err := getMigrateInstance(dbURL)
	if err != nil {
		return err
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("failed to run database migrations: %w", err)
	}

	log.Info().Msg("Database migrations (UP) executed successfully")
	return nil
}

// MigrateDown rolls back migrations. If steps > 0, it rolls back that many steps, otherwise rolls back all.
func MigrateDown(dbURL string, steps int) error {
	m, err := getMigrateInstance(dbURL)
	if err != nil {
		return err
	}
	defer m.Close()

	if steps > 0 {
		if err := m.Steps(-steps); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return fmt.Errorf("failed to rollback database migrations: %w", err)
		}
	} else {
		if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return fmt.Errorf("failed to rollback database migrations: %w", err)
		}
	}

	log.Info().Int("steps", steps).Msg("Database migrations (DOWN) executed successfully")
	return nil
}

// MigrateReset rolls back all database migrations and reapplies them
func MigrateReset(dbURL string) error {
	if err := MigrateDown(dbURL, 0); err != nil {
		return fmt.Errorf("failed to rollback database migrations during reset: %w", err)
	}
	if err := MigrateUp(dbURL); err != nil {
		return fmt.Errorf("failed to reapply database migrations during reset: %w", err)
	}

	log.Info().Msg("Database migrations (RESET) executed successfully")
	return nil
}

// MigrateForce sets the version in the database without running migrations (useful for repairing dirty/orphaned migration states)
func MigrateForce(dbURL string, version int) error {
	m, err := getMigrateInstance(dbURL)
	if err != nil {
		return err
	}
	defer m.Close()

	if err := m.Force(version); err != nil {
		return fmt.Errorf("failed to force database migration version to %d: %w", version, err)
	}

	log.Info().Int("version", version).Msg("Database migration version forced successfully")
	return nil
}


