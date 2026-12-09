package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"

	"github.com/spf13/viper"
)

func TestLoadConfig(t *testing.T) {
	// Test loading from directory with a temporary .env file
	tmpDir := t.TempDir()
	envContent := []byte(`
APP_ENV=test
PORT=9090
DB_HOST=127.0.0.1
DB_PORT=5433
DB_USER=testuser
DB_PASSWORD=testpass
DB_NAME=testdb
DB_SSLMODE=require
TOKEN_SYMMETRIC_KEY=12345678901234567890123456789012
SMTP_USER=smtp_user_test
SMTP_PASS=smtp_pass_test
`)
	err := os.WriteFile(filepath.Join(tmpDir, ".env"), envContent, 0644)
	if err != nil {
		t.Fatalf("failed to write temp .env: %v", err)
	}

	cfg, err := config.LoadConfig(tmpDir)
	if err != nil {
		t.Fatalf("expected no error loading config, got: %v", err)
	}

	if cfg.Port != "9090" || cfg.DBUser != "testuser" || cfg.DBName != "testdb" {
		t.Errorf("unexpected config values: %+v", cfg)
	}
	if cfg.SMTPUsername != "smtp_user_test" || cfg.SMTPPassword != "smtp_pass_test" {
		t.Errorf("expected SMTPUser/Pass to map to SMTPUsername/Password")
	}

	dsn := cfg.DSN()
	if dsn == "" {
		t.Error("expected non-empty DSN")
	}

	migURL := cfg.MigrationURL()
	if migURL == "" {
		t.Error("expected non-empty MigrationURL")
	}
}

func TestLoadConfig_DefaultsWhenFileNotFound(t *testing.T) {
	viper.Reset()
	emptyDir := t.TempDir()
	cfg, err := config.LoadConfig(emptyDir)
	if err != nil {
		t.Fatalf("expected fallback to defaults when .env not found, got: %v", err)
	}

	if cfg.Port != "8080" {
		t.Errorf("expected default port 8080, got %s", cfg.Port)
	}
	if !cfg.DuitkuSandbox {
		t.Errorf("expected default DuitkuSandbox to be true")
	}
	if cfg.DuitkuBaseURL() != "https://sandbox.duitku.com" {
		t.Errorf("expected sandbox base url, got %s", cfg.DuitkuBaseURL())
	}

	if cfg.MaxUserSessions != 3 {
		t.Errorf("expected default MaxUserSessions to be 3, got %d", cfg.MaxUserSessions)
	}

	cfg.DuitkuSandbox = false
	if cfg.DuitkuBaseURL() != "https://passport.duitku.com" {
		t.Errorf("expected production base url, got %s", cfg.DuitkuBaseURL())
	}

	if got := cfg.AllowedDuitkuPaymentMethods(); len(got) != 0 {
		t.Errorf("expected empty allowed payment methods by default, got %v", got)
	}

	cfg.DuitkuEnabledPaymentMethods = " sp , NQ , ,gq "
	allowed := cfg.AllowedDuitkuPaymentMethods()
	if len(allowed) != 3 {
		t.Fatalf("expected 3 allowed payment methods, got %d", len(allowed))
	}
	for _, code := range []string{"SP", "NQ", "GQ"} {
		if _, ok := allowed[code]; !ok {
			t.Errorf("expected %s to be allowed", code)
		}
	}
}

