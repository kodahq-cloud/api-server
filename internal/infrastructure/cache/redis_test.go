package cache_test

import (
	"context"
	"testing"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/cache"
	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func setupTestRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})
	return mr, client
}

func TestRedisClientAndStore(t *testing.T) {
	mr, client := setupTestRedis(t)
	defer mr.Close()
	defer client.Close()

	store := cache.NewRedisStore(client)
	ctx := context.Background()

	// Test OTP
	err := store.SetOTP(ctx, "test@example.com", "encrypted_otp_123", 10*time.Minute)
	if err != nil {
		t.Fatalf("failed to set OTP: %v", err)
	}

	otp, err := store.GetOTP(ctx, "test@example.com")
	if err != nil || otp != "encrypted_otp_123" {
		t.Errorf("expected OTP 'encrypted_otp_123', got '%s', err: %v", otp, err)
	}

	err = store.DeleteOTP(ctx, "test@example.com")
	if err != nil {
		t.Fatalf("failed to delete OTP: %v", err)
	}

	otp, err = store.GetOTP(ctx, "test@example.com")
	if err != nil || otp != "" {
		t.Errorf("expected empty OTP after delete, got '%s'", otp)
	}

	// Test OTP Cooldown
	err = store.SetOTPCooldown(ctx, "test@example.com", 3*time.Minute)
	if err != nil {
		t.Fatalf("failed to set cooldown: %v", err)
	}

	cooldown, err := store.GetOTPCooldown(ctx, "test@example.com")
	if err != nil || cooldown <= 0 {
		t.Errorf("expected positive cooldown duration, got %v", cooldown)
	}

	// Test Failed Login Attempts & Reset
	count, err := store.IncrementFailedLoginAttempts(ctx, "test@example.com", 5*time.Minute)
	if err != nil || count != 1 {
		t.Errorf("expected count=1, got %d, err: %v", count, err)
	}
	count, _ = store.IncrementFailedLoginAttempts(ctx, "test@example.com", 5*time.Minute)
	if count != 2 {
		t.Errorf("expected count=2, got %d", count)
	}

	err = store.ResetFailedLoginAttempts(ctx, "test@example.com")
	if err != nil {
		t.Errorf("failed to reset attempts: %v", err)
	}

	// Test Login Lockout
	unlockAt := time.Now().Add(5 * time.Minute).Truncate(time.Second)
	err = store.SetLoginLockout(ctx, "test@example.com", unlockAt, 5*time.Minute)
	if err != nil {
		t.Fatalf("failed to set lockout: %v", err)
	}

	gotLockout, err := store.GetLoginLockout(ctx, "test@example.com")
	if err != nil || gotLockout == nil {
		t.Fatalf("expected non-nil lockout time, got %v", gotLockout)
	}

	// Test Refresh Token
	err = store.SetRefreshToken(ctx, "tok-1", "usr-1", 24*time.Hour)
	if err != nil {
		t.Fatalf("failed to set refresh token: %v", err)
	}

	usrID, err := store.GetRefreshToken(ctx, "tok-1")
	if err != nil || usrID != "usr-1" {
		t.Errorf("expected 'usr-1', got '%s'", usrID)
	}

	err = store.DeleteRefreshToken(ctx, "tok-1")
	if err != nil {
		t.Fatalf("failed to delete refresh token: %v", err)
	}
}

func TestNewRedisClient(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()

	cfg := &config.Config{
		RedisHost: mr.Host(),
		RedisPort: mr.Port(),
	}

	client := cache.NewRedisClient(cfg)
	if client == nil {
		t.Fatal("expected non-nil redis client")
	}
	defer client.Close()

	err := client.Ping(context.Background()).Err()
	if err != nil {
		t.Errorf("failed to ping redis server: %v", err)
	}
}
