package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"
)

type redisStore struct {
	client *redis.Client
}

// NewRedisClient initializes and returns a go-redis Client instance
func NewRedisClient(cfg *config.Config) *redis.Client {
	addr := fmt.Sprintf("%s:%s", cfg.RedisHost, cfg.RedisPort)
	poolSize := cfg.RedisPoolSize
	if poolSize <= 0 {
		poolSize = 100
	}
	minIdle := cfg.RedisMinIdleConns
	if minIdle <= 0 {
		minIdle = 20
	}
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     cfg.RedisPassword,
		DB:           cfg.RedisDB,
		PoolSize:     poolSize,
		MinIdleConns: minIdle,
	})

	log.Info().Str("addr", addr).Int("pool_size", poolSize).Int("min_idle", minIdle).Msg("Redis client initialized")
	return client
}

// NewRedisStore creates a CacheStore implementation backed by Redis
func NewRedisStore(client *redis.Client) ports.CacheStore {
	return &redisStore{client: client}
}

func (r *redisStore) SetOTP(ctx context.Context, email, encryptedOTP string, expiration time.Duration) error {
	key := fmt.Sprintf("otp:%s", email)
	return r.client.Set(ctx, key, encryptedOTP, expiration).Err()
}

func (r *redisStore) GetOTP(ctx context.Context, email string) (string, error) {
	key := fmt.Sprintf("otp:%s", email)
	val, err := r.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return "", nil
	}
	return val, err
}

func (r *redisStore) DeleteOTP(ctx context.Context, email string) error {
	key := fmt.Sprintf("otp:%s", email)
	return r.client.Del(ctx, key).Err()
}

func (r *redisStore) SetOTPCooldown(ctx context.Context, email string, expiration time.Duration) error {
	key := fmt.Sprintf("otp_cooldown:%s", email)
	return r.client.Set(ctx, key, "1", expiration).Err()
}

func (r *redisStore) GetOTPCooldown(ctx context.Context, email string) (time.Duration, error) {
	key := fmt.Sprintf("otp_cooldown:%s", email)
	ttl, err := r.client.TTL(ctx, key).Result()
	if err != nil || ttl <= 0 {
		return 0, nil
	}
	return ttl, nil
}

func (r *redisStore) IncrementFailedLoginAttempts(ctx context.Context, email string, window time.Duration) (int, error) {
	key := fmt.Sprintf("login_attempts:%s", email)
	count, err := r.client.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if count == 1 {
		_ = r.client.Expire(ctx, key, window)
	}
	return int(count), nil
}

func (r *redisStore) ResetFailedLoginAttempts(ctx context.Context, email string) error {
	key := fmt.Sprintf("login_attempts:%s", email)
	return r.client.Del(ctx, key).Err()
}

func (r *redisStore) SetLoginLockout(ctx context.Context, email string, unlockAt time.Time, expiration time.Duration) error {
	key := fmt.Sprintf("login_lockout:%s", email)
	val := unlockAt.Format(time.RFC3339)
	return r.client.Set(ctx, key, val, expiration).Err()
}

func (r *redisStore) GetLoginLockout(ctx context.Context, email string) (*time.Time, error) {
	key := fmt.Sprintf("login_lockout:%s", email)
	val, err := r.client.Get(ctx, key).Result()
	if err == redis.Nil || val == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	t, err := time.Parse(time.RFC3339, val)
	if err != nil {
		return nil, nil
	}
	return &t, nil
}

func hashTokenKeyPart(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func refreshTokenRedisKey(ctx context.Context, tokenID string) string {
	if strings.HasPrefix(tokenID, "admin:") {
		rawID := strings.TrimPrefix(tokenID, "admin:")
		return fmt.Sprintf("refresh_token:admin:%s", hashTokenKeyPart(rawID))
	}
	product := domain.ProductFromContext(ctx)
	return fmt.Sprintf("refresh_token:%s:%s", product, tokenID)
}

func (r *redisStore) SetRefreshToken(ctx context.Context, tokenID, userID string, expiration time.Duration) error {
	key := refreshTokenRedisKey(ctx, tokenID)
	return r.client.Set(ctx, key, userID, expiration).Err()
}

func (r *redisStore) GetRefreshToken(ctx context.Context, tokenID string) (string, error) {
	key := refreshTokenRedisKey(ctx, tokenID)
	val, err := r.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return "", nil
	}
	return val, err
}

func (r *redisStore) DeleteRefreshToken(ctx context.Context, tokenID string) error {
	key := refreshTokenRedisKey(ctx, tokenID)
	return r.client.Del(ctx, key).Err()
}

func (r *redisStore) SetAdminTokensValidAfter(ctx context.Context, adminID string, validAfter time.Time, expiration time.Duration) error {
	key := fmt.Sprintf("admin_tokens_valid_after:%s", hashTokenKeyPart(adminID))
	val := strconv.FormatInt(validAfter.UTC().UnixNano(), 10)
	return r.client.Set(ctx, key, val, expiration).Err()
}

func (r *redisStore) GetAdminTokensValidAfter(ctx context.Context, adminID string) (*time.Time, error) {
	key := fmt.Sprintf("admin_tokens_valid_after:%s", hashTokenKeyPart(adminID))
	val, err := r.client.Get(ctx, key).Result()
	if err == redis.Nil || val == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ns, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return nil, err
	}
	t := time.Unix(0, ns).UTC()
	return &t, nil
}
