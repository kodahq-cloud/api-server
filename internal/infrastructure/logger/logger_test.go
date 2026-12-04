package logger_test

import (
	"testing"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/logger"

	"github.com/rs/zerolog"
)

func TestInitLogger(t *testing.T) {
	devLogger := logger.InitLogger("development")
	if zerolog.GlobalLevel() != zerolog.DebugLevel {
		t.Errorf("expected global level debug for dev, got %v", zerolog.GlobalLevel())
	}
	devLogger.Debug().Msg("test dev log")

	prodLogger := logger.InitLogger("production")
	if zerolog.GlobalLevel() != zerolog.InfoLevel {
		t.Errorf("expected global level info for prod, got %v", zerolog.GlobalLevel())
	}
	prodLogger.Info().Msg("test prod log")
}
