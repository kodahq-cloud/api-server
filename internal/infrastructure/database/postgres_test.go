package database_test

import (
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/database"
)

func TestNewPostgresDB_ErrorOnInvalidConfig(t *testing.T) {
	cfg := &config.Config{
		DBHost:            "127.0.0.1",
		DBPort:            "59997", // Unreachable port
		DBUser:            "invalid",
		DBPassword:        "invalid",
		DBName:            "invalid",
		DBSSLMode:         "disable",
		DBMaxOpenConns:    5,
		DBMaxIdleConns:    5,
		DBConnMaxLifetime: 1 * time.Minute,
		DBConnMaxIdleTime: 1 * time.Minute,
	}

	_, err := database.NewPostgresDB(cfg)
	if err == nil {
		t.Error("expected error connecting to unreachable postgres port, got nil")
	}
}
