package ports

import (
	"context"
	"time"
)

// CacheStore defines driven port for caching OTP codes, rate limits, and login lockout state
type CacheStore interface {
	SetOTP(ctx context.Context, email, encryptedOTP string, expiration time.Duration) error
	GetOTP(ctx context.Context, email string) (string, error)
	DeleteOTP(ctx context.Context, email string) error

	SetOTPCooldown(ctx context.Context, email string, expiration time.Duration) error
	GetOTPCooldown(ctx context.Context, email string) (time.Duration, error)

	IncrementFailedLoginAttempts(ctx context.Context, email string, window time.Duration) (int, error)
	ResetFailedLoginAttempts(ctx context.Context, email string) error

	SetLoginLockout(ctx context.Context, email string, unlockAt time.Time, expiration time.Duration) error
	GetLoginLockout(ctx context.Context, email string) (*time.Time, error)

	SetRefreshToken(ctx context.Context, tokenID, userID string, expiration time.Duration) error
	GetRefreshToken(ctx context.Context, tokenID string) (string, error)
	DeleteRefreshToken(ctx context.Context, tokenID string) error

	SetAdminTokensValidAfter(ctx context.Context, adminID string, validAfter time.Time, expiration time.Duration) error
	GetAdminTokensValidAfter(ctx context.Context, adminID string) (*time.Time, error)
}
