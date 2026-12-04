package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/kodahq-cloud/api-server/database/migration"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/logger"

	"github.com/rs/zerolog/log"
)

func main() {
	steps := flag.Int("steps", 1, "Number of migration steps to rollback (for down command)")
	version := flag.Int("version", 0, "Specific migration version to force (for force command)")
	flag.Parse()

	action := "up"
	if flag.NArg() > 0 {
		action = flag.Arg(0)
	}

	cfg, err := config.LoadConfig(".")
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to load server configuration")
	}

	logger.InitLogger(cfg.AppEnv)

	switch action {
	case "up":
		fmt.Println("Running server database migrations (UP)...")
		if err := migration.MigrateUp(cfg.MigrationURL()); err != nil {
			log.Fatal().Err(err).Msg("Server database migration (UP) failed")
		}
		fmt.Println("Server database migrations (UP) completed successfully.")
	case "down":
		fmt.Printf("Running server database migrations (DOWN, steps=%d)...\n", *steps)
		if err := migration.MigrateDown(cfg.MigrationURL(), *steps); err != nil {
			log.Fatal().Err(err).Msg("Server database migration (DOWN) failed")
		}
		fmt.Println("Server database migrations (DOWN) completed successfully.")
	case "reset":
		fmt.Println("Resetting server database migrations (DOWN all -> UP)...")
		if err := migration.MigrateReset(cfg.MigrationURL()); err != nil {
			log.Fatal().Err(err).Msg("Server database migration (RESET) failed")
		}
		fmt.Println("Server database migrations (RESET) completed successfully.")
	case "force":
		if *version <= 0 {
			log.Fatal().Msg("Please specify a valid migration version using -version=<version>")
		}
		fmt.Printf("Forcing server database migration version to %d...\n", *version)
		if err := migration.MigrateForce(cfg.MigrationURL(), *version); err != nil {
			log.Fatal().Err(err).Msg("Server database migration (FORCE) failed")
		}
		fmt.Println("Server database migration version forced successfully.")
	default:
		fmt.Fprintf(os.Stderr, "Unknown migration action: '%s'. Valid actions are 'up', 'down', 'reset', or 'force'.\n", action)
		os.Exit(1)
	}
}
