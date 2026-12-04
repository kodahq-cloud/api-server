package migration

import (
	"embed"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/rs/zerolog/log"
)

//go:embed *.sql
var MigrationFS embed.FS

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


