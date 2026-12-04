package main

import (
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
)

func TestInitializeServer_DBError(t *testing.T) {
	cfg := &config.Config{
		DBHost:            "127.0.0.1",
		DBPort:            "59995",
		DBUser:            "test",
		DBPassword:        "test",
		DBName:            "test",
		DBSSLMode:         "disable",
		DBMaxOpenConns:    5,
		DBMaxIdleConns:    5,
		DBConnMaxLifetime: 1 * time.Minute,
		DBConnMaxIdleTime: 1 * time.Minute,
	}

	_, err := InitializeServer(cfg)
	if err == nil {
		t.Error("expected error initializing server with unreachable db, got nil")
	}
}
